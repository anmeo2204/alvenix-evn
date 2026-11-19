package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
	mediapg "golang-core/backend/internal/modules/media/postgres"
	"golang-core/backend/internal/shared/apperror"
)

func visibilityMedia(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO media(storage_backend,original_key,name,verified_mime,bytes,checksum,kind,visibility,status) VALUES('local',gen_random_uuid()::text,'fixture','image/png',1,'checksum','image','public','ready') RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
func visibilityLink(t *testing.T, ctx context.Context, pool *pgxpool.Pool, cid, mid, role string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role,position) VALUES($1,$2,$3,0)`, cid, mid, role); err != nil {
		t.Fatal(err)
	}
}
func assertNoInvalidPublication(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents c JOIN content_media cm ON cm.content_id=c.id JOIN media m ON m.id=cm.media_id WHERE c.deleted_at IS NULL AND c.status='published' AND (m.deleted_at IS NOT NULL OR m.visibility<>'public' OR m.status<>'ready')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("invalid published joins=%d: %v", n, err)
	}
}

func TestPublicationEligibilityAllRoles(t *testing.T) {
	for _, role := range []string{"featured", "gallery", "attachment", "embedded"} {
		for _, condition := range []string{"private", "processing", "deleted"} {
			t.Run(role+"/"+condition, func(t *testing.T) {
				ctx, pool, repo := newRepo(t)
				mid := visibilityMedia(t, ctx, pool)
				c, err := repo.Create(ctx, content.Content{Title: "fixture", Slug: "fixture", Status: content.StatusDraft})
				if err != nil {
					t.Fatal(err)
				}
				visibilityLink(t, ctx, pool, c.ID, mid, role)
				switch condition {
				case "private":
					_, err = pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid)
				case "processing":
					_, err = pool.Exec(ctx, `UPDATE media SET status='processing' WHERE id=$1`, mid)
				case "deleted":
					_, err = pool.Exec(ctx, `UPDATE media SET deleted_at=now() WHERE id=$1`, mid)
				}
				if err != nil {
					t.Fatal(err)
				}
				var before string
				snapshot := `SELECT row_to_json(m)::text FROM media m WHERE id=$1`
				if err = pool.QueryRow(ctx, snapshot, mid).Scan(&before); err != nil {
					t.Fatal(err)
				}
				for _, op := range []func() (content.Content, error){func() (content.Content, error) { return repo.Publish(ctx, c.ID) }, func() (content.Content, error) { return repo.Schedule(ctx, c.ID, time.Now().Add(time.Hour)) }} {
					if _, err = op(); !errors.Is(err, content.ErrMediaUnavailable) {
						t.Fatalf("eligibility: %v", err)
					}
					after, err := repo.ByID(ctx, c.ID)
					if err != nil || after.Status != c.Status || !after.UpdatedAt.Equal(c.UpdatedAt) {
						t.Fatalf("content changed: %+v %v", after, err)
					}
					var mediaAfter string
					if err = pool.QueryRow(ctx, snapshot, mid).Scan(&mediaAfter); err != nil || mediaAfter != before {
						t.Fatal("media changed", err)
					}
				}
			})
		}
	}
}

func TestDueMediaRetryRecoveryAndCap(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	mid := visibilityMedia(t, ctx, pool)
	blocked := dueInsert(t, ctx, pool, "blocked", lcPast)
	visibilityLink(t, ctx, pool, blocked, mid, "embedded")
	healthy := dueInsert(t, ctx, pool, "healthy", lcPast.Add(time.Second))
	if _, err := pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid); err != nil {
		t.Fatal(err)
	}
	claimed, published, err := repo.PublishDueBatch(ctx, 50)
	if err != nil || claimed != 2 || published != 1 {
		t.Fatalf("batch=%d,%d %v", claimed, published, err)
	}
	assertPublished(t, ctx, repo, healthy)
	var attempts int
	var retry time.Time
	var code string
	if err = pool.QueryRow(ctx, `SELECT publish_attempts,publish_retry_at,publish_error FROM contents WHERE id=$1`, blocked).Scan(&attempts, &retry, &code); err != nil || attempts != 1 || code != "media_unavailable" {
		t.Fatalf("retry=%d %s %v", attempts, code, err)
	}
	c, err := repo.ByID(ctx, blocked)
	if err != nil || c.ScheduledAt == nil || !c.ScheduledAt.Equal(lcPast) {
		t.Fatal("schedule changed", err)
	}
	if n, err := repo.PublishDue(ctx, 50); err != nil || n != 0 {
		t.Fatalf("future retry=%d %v", n, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE contents SET publish_attempts=31,publish_retry_at=now()-interval '1 second' WHERE id=$1`, blocked); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.PublishDue(ctx, 50); err != nil {
		t.Fatal(err)
	}
	var seconds float64
	if err = pool.QueryRow(ctx, `SELECT publish_attempts,extract(epoch FROM publish_retry_at-now())::float8 FROM contents WHERE id=$1`, blocked).Scan(&attempts, &seconds); err != nil || attempts != 31 || seconds < 3590 || seconds > 3600 {
		t.Fatalf("cap=%d %f %v", attempts, seconds, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE media SET visibility='public' WHERE id=$1`, mid); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE contents SET publish_retry_at=now()-interval '1 second' WHERE id=$1`, blocked); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.PublishDue(ctx, 50); err != nil || n != 1 {
		t.Fatalf("recovery=%d %v", n, err)
	}
	assertPublished(t, ctx, repo, blocked)
	var reset bool
	if err = pool.QueryRow(ctx, `SELECT publish_attempts=0 AND publish_retry_at IS NULL AND publish_error IS NULL FROM contents WHERE id=$1`, blocked).Scan(&reset); err != nil || !reset {
		t.Fatal("retry not reset", err)
	}
	assertNoInvalidPublication(t, ctx, pool)
}

// waitVisibilityQueue observes actual row-lock waits rather than relying on
// sleeps for ordering. Every operation uses a deadline to detect deadlocks.
func waitVisibilityQueue(t *testing.T, ctx context.Context, pool *pgxpool.Pool, pid, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		err := pool.QueryRow(ctx, `WITH RECURSIVE waiting(pid) AS (SELECT $1::int UNION SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid=ANY(pg_blocking_pids(a.pid))) SELECT count(*)-1 FROM waiting`, pid).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		if count >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("row-lock barrier was not reached")
}

func TestPublicationMediaMutationConcurrency(t *testing.T) {
	for _, operation := range []string{"publish", "due", "links", "body"} {
		for _, mutation := range []string{"unpublish", "delete"} {
			for _, first := range []string{"content", "media"} {
				t.Run(operation+"/"+mutation+"/"+first, func(t *testing.T) {
					base, pool, repo := newRepo(t)
					ctx, cancel := context.WithTimeout(base, 15*time.Second)
					defer cancel()
					mid := visibilityMedia(t, ctx, pool)
					mr := mediapg.New(pool)
					var cid string
					if operation == "due" {
						cid = dueInsert(t, ctx, pool, "race", lcPast)
					} else {
						status := content.StatusDraft
						if operation == "links" || operation == "body" {
							status = content.StatusPublished
						}
						c, err := repo.Create(ctx, content.Content{Title: "race", Slug: "race", Status: status})
						if err != nil {
							t.Fatal(err)
						}
						cid = c.ID
					}
					if operation == "publish" || operation == "due" {
						visibilityLink(t, ctx, pool, cid, mid, "gallery")
					}
					gate, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
					if err != nil {
						t.Fatal(err)
					}
					defer gate.Rollback(context.WithoutCancel(ctx))
					var pid int
					if err = gate.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
						t.Fatal(err)
					}
					if _, err = gate.Exec(ctx, `SELECT id FROM media WHERE id=$1 FOR UPDATE`, mid); err != nil {
						t.Fatal(err)
					}
					contentDone := make(chan error, 1)
					mediaDone := make(chan error, 1)
					contentOp := func() {
						var err error
						switch operation {
						case "publish":
							_, err = repo.Publish(ctx, cid)
						case "due":
							_, err = repo.PublishDue(ctx, 50)
						case "links":
							_, err = repo.ReplaceMedia(ctx, cid, []content.MediaReference{{MediaID: mid, Role: "featured"}})
						case "body":
							body := "media://" + mid
							_, err = repo.Update(ctx, cid, content.UpdateParams{Body: &body})
						}
						contentDone <- err
					}
					mediaOp := func() {
						if mutation == "delete" {
							mediaDone <- mr.DeleteMedia(ctx, mid)
						} else {
							_, err := mr.SetVisibility(ctx, mid, false)
							mediaDone <- err
						}
					}
					if first == "content" {
						go contentOp()
					} else {
						go mediaOp()
					}
					waitVisibilityQueue(t, ctx, pool, pid, 1)
					if first == "content" {
						go mediaOp()
					} else {
						go contentOp()
					}
					waitVisibilityQueue(t, ctx, pool, pid, 2)
					if err = gate.Commit(ctx); err != nil {
						t.Fatal(err)
					}
					ce, me := <-contentDone, <-mediaDone
					if ce != nil && !errors.Is(ce, content.ErrMediaUnavailable) {
						t.Fatalf("content error: %v", ce)
					}
					if me != nil {
						var ae *apperror.Error
						if !errors.As(me, &ae) || ae.Kind != apperror.Conflict {
							t.Fatalf("media error: %v", me)
						}
					}
					if first == "content" && (ce != nil || me == nil) {
						t.Fatalf("content winner: %v / %v", ce, me)
					}
					// Deletion is blocked even by a draft/scheduled reference.
					if first == "media" && mutation == "delete" && (operation == "publish" || operation == "due") {
						if me == nil || ce != nil {
							t.Fatalf("live delete blocker: %v / %v", ce, me)
						}
					}
					assertNoInvalidPublication(t, ctx, pool)
				})
			}
		}
	}
}

func TestDueWorkerSkipsBlockedBacklog(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	mid := visibilityMedia(t, ctx, pool)
	dueInsertMany(t, ctx, pool, "blocked", 105)
	if _, err := pool.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role,position) SELECT id,$1,'attachment',0 FROM contents WHERE slug LIKE 'blocked-%'`, mid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid); err != nil {
		t.Fatal(err)
	}
	healthy := dueInsert(t, ctx, pool, "healthy", time.Now().Add(-time.Second))
	worker := content.NewScheduledPublisher(repo, time.Hour, nil)
	worker.Start()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := worker.Shutdown(shutdown); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c, err := repo.ByID(ctx, healthy)
		if err != nil {
			t.Fatal(err)
		}
		if c.Status == content.StatusPublished {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(fmt.Sprintf("healthy backlog was not drained: %s", healthy))
}

func TestMediaSharedReferenceProtection(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	mid := visibilityMedia(t, ctx, pool)
	mr := mediapg.New(pool)
	var ids []string
	for i, status := range []content.Status{content.StatusDraft, content.StatusScheduled, content.StatusPublished} {
		id := dueInsert(t, ctx, pool, fmt.Sprintf("shared-%d", i), lcPast)
		if status != content.StatusScheduled {
			if _, err := pool.Exec(ctx, `UPDATE contents SET status=$2,scheduled_at=NULL,published_at=CASE WHEN $2='published' THEN now() ELSE NULL END WHERE id=$1`, id, string(status)); err != nil {
				t.Fatal(err)
			}
		}
		visibilityLink(t, ctx, pool, id, mid, "attachment")
		ids = append(ids, id)
	}
	snapshot := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT row_to_json(m)::text FROM media m WHERE id=$1`, mid).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snapshot()
	conflict := func(err error) {
		t.Helper()
		var a *apperror.Error
		if !errors.As(err, &a) || a.Kind != apperror.Conflict {
			t.Fatalf("expected conflict: %v", err)
		}
		if snapshot() != before {
			t.Fatal("rejected operation changed media")
		}
	}
	_, err := mr.SetVisibility(ctx, mid, false)
	conflict(err)
	conflict(mr.DeleteMedia(ctx, mid))
	if err = repo.Delete(ctx, ids[2]); err != nil {
		t.Fatal(err)
	}
	if _, err = mr.SetVisibility(ctx, mid, false); err != nil {
		t.Fatal(err)
	}
	before = snapshot()
	// Both remaining live references independently block deletion.
	conflict(mr.DeleteMedia(ctx, mid))
	if err = repo.Delete(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	conflict(mr.DeleteMedia(ctx, mid))
	if err = repo.Delete(ctx, ids[1]); err != nil {
		t.Fatal(err)
	}
	if err = mr.DeleteMedia(ctx, mid); err != nil {
		t.Fatal(err)
	}
	var links int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM content_media WHERE media_id=$1`, mid).Scan(&links); err != nil || links != 3 {
		t.Fatal("delete removed links", err)
	}
	if err = mr.DeleteMedia(ctx, mid); err == nil {
		t.Fatal("second delete should return not found")
	}
}

func TestRetryResetTransitions(t *testing.T) {
	for _, op := range []string{"schedule", "cancel", "archive", "publish", "delete", "update"} {
		t.Run(op, func(t *testing.T) {
			ctx, pool, repo := newRepo(t)
			id := dueInsert(t, ctx, pool, "retry", lcPast)
			if _, err := pool.Exec(ctx, `UPDATE contents SET publish_attempts=7,publish_retry_at=now()+interval '1 hour',publish_error='media_unavailable' WHERE id=$1`, id); err != nil {
				t.Fatal(err)
			}
			var err error
			switch op {
			case "schedule":
				_, err = repo.Schedule(ctx, id, time.Now().Add(time.Hour))
			case "cancel":
				_, err = repo.CancelSchedule(ctx, id)
			case "archive":
				_, err = repo.Archive(ctx, id)
			case "publish":
				_, err = repo.Publish(ctx, id)
			case "delete":
				err = repo.Delete(ctx, id)
			case "update":
				status := string(content.StatusDraft)
				_, err = repo.Update(ctx, id, content.UpdateParams{Status: &status})
			}
			if err != nil {
				t.Fatal(err)
			}
			var reset bool
			if err = pool.QueryRow(ctx, `SELECT publish_attempts=0 AND publish_retry_at IS NULL AND publish_error IS NULL FROM contents WHERE id=$1`, id).Scan(&reset); err != nil || !reset {
				t.Fatal("retry fields not reset", err)
			}
		})
	}
}

func TestRetryBatchCancellationRollsBack(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	mid := visibilityMedia(t, ctx, pool)
	blocked := dueInsert(t, ctx, pool, "blocked", lcPast)
	visibilityLink(t, ctx, pool, blocked, mid, "featured")
	if _, err := pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid); err != nil {
		t.Fatal(err)
	}
	healthy := dueInsert(t, ctx, pool, "healthy", lcPast.Add(time.Second))
	waitingMedia := visibilityMedia(t, ctx, pool)
	visibilityLink(t, ctx, pool, healthy, waitingMedia, "attachment")
	gate, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(context.WithoutCancel(ctx))
	var pid int
	if err = gate.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err = gate.Exec(ctx, `SELECT id FROM media WHERE id=$1 FOR UPDATE`, waitingMedia); err != nil {
		t.Fatal(err)
	}
	batch, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := repo.PublishDue(batch, 50); done <- err }()
	waitVisibilityQueue(t, ctx, pool, pid, 1)
	cancel()
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	var attempts int
	if err = pool.QueryRow(ctx, `SELECT publish_attempts FROM contents WHERE id=$1`, blocked).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("retry mutation survived cancellation", err)
	}
	c, err := repo.ByID(ctx, healthy)
	if err != nil || c.Status != content.StatusScheduled {
		t.Fatal("healthy publication survived cancellation", err)
	}
}

func TestPublicationSerializesReferenceEdits(t *testing.T) {
	for _, publication := range []string{"publish", "due"} {
		for _, edit := range []string{"links", "body"} {
			t.Run(publication+"/"+edit, func(t *testing.T) {
				base, pool, repo := newRepo(t)
				ctx, cancel := context.WithTimeout(base, 15*time.Second)
				defer cancel()
				mid := visibilityMedia(t, ctx, pool)
				if _, err := pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid); err != nil {
					t.Fatal(err)
				}
				id := dueInsert(t, ctx, pool, "race", lcPast)
				if publication == "publish" {
					if _, err := repo.CancelSchedule(ctx, id); err != nil {
						t.Fatal(err)
					}
				}
				gate, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer gate.Rollback(context.WithoutCancel(ctx))
				var pid int
				if err = gate.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
					t.Fatal(err)
				}
				if _, err = gate.Exec(ctx, `SELECT id FROM contents WHERE id=$1 FOR UPDATE`, id); err != nil {
					t.Fatal(err)
				}
				edited := make(chan error, 1)
				go func() {
					var err error
					if edit == "links" {
						_, err = repo.ReplaceMedia(ctx, id, []content.MediaReference{{MediaID: mid, Role: "featured"}})
					} else {
						body := "media://" + mid
						_, err = repo.Update(ctx, id, content.UpdateParams{Body: &body})
					}
					edited <- err
				}()
				waitVisibilityQueue(t, ctx, pool, pid, 1)
				// A due claim skips locked rows, whereas a manual publish queues behind
				// the edit. Either must revalidate the resulting reference set.
				published := make(chan error, 1)
				go func() {
					var err error
					if publication == "publish" {
						_, err = repo.Publish(ctx, id)
					} else {
						_, err = repo.PublishDue(ctx, 50)
					}
					published <- err
				}()
				if publication == "publish" {
					waitVisibilityQueue(t, ctx, pool, pid, 2)
				} else {
					if err = <-published; err != nil {
						t.Fatal(err)
					}
				}
				if err = gate.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				if err = <-edited; err != nil {
					t.Fatal(err)
				}
				if publication == "publish" {
					if err = <-published; !errors.Is(err, content.ErrMediaUnavailable) {
						t.Fatalf("publish after edit=%v", err)
					}
				} else {
					if n, err := repo.PublishDue(ctx, 50); err != nil || n != 0 {
						t.Fatalf("due after edit=%d %v", n, err)
					}
				}
				assertNoInvalidPublication(t, ctx, pool)
			})
		}
	}
}

func TestRetrySQLFailureRollsBackBatch(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	mid := visibilityMedia(t, ctx, pool)
	blocked := dueInsert(t, ctx, pool, "blocked", lcPast)
	visibilityLink(t, ctx, pool, blocked, mid, "featured")
	if _, err := pool.Exec(ctx, `UPDATE media SET visibility='private' WHERE id=$1`, mid); err != nil {
		t.Fatal(err)
	}
	healthy := dueInsert(t, ctx, pool, "healthy", lcPast.Add(time.Second))
	for _, sql := range []string{
		`CREATE FUNCTION reject_publication() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'private driver detail'; END $$`,
		`CREATE TRIGGER reject_publication BEFORE UPDATE ON contents FOR EACH ROW WHEN (NEW.status='published') EXECUTE FUNCTION reject_publication()`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := repo.PublishDue(ctx, 50); n != 0 || err == nil || err.Error() != "publish due content failed" {
		t.Fatalf("batch=%d %v", n, err)
	}
	var attempts int
	if err := pool.QueryRow(ctx, `SELECT publish_attempts FROM contents WHERE id=$1`, blocked).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("retry survived SQL failure", err)
	}
	c, err := repo.ByID(ctx, healthy)
	if err != nil || c.Status != content.StatusScheduled {
		t.Fatal("healthy mutation survived SQL failure", err)
	}
}
