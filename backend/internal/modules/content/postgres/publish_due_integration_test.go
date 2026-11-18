package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/content"
)

// PublishDue tests. They need the dedicated local golang_core_test (see
// newSchemaPool), work in a random schema, run only Up and skip without
// IDENTITY_TEST_DATABASE_URL.

// dueInsert inserts a live scheduled row whose scheduled_at is the given time
// (past times are due) and returns its id. created_at and updated_at are
// backdated so a later now() is strictly newer.
func dueInsert(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string, at time.Time) string {
	t.Helper()
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO contents (title, slug, body, status, scheduled_at, created_at, updated_at)
		VALUES ($1, $2, '', 'scheduled', $3, $4, $5) RETURNING id::text`,
		"Title "+slug, slug, at, lcPast, lcPast.Add(time.Hour)).Scan(&id)
	if err != nil {
		t.Fatalf("seed due row %s: %v", slug, err)
	}
	return id
}

// dueInsertMany inserts n due scheduled rows with slugs prefix-0 .. prefix-(n-1),
// scheduled_at one second apart (row 0 is the oldest).
func dueInsertMany(t *testing.T, ctx context.Context, pool *pgxpool.Pool, prefix string, n int) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO contents (title, slug, body, status, scheduled_at, created_at, updated_at)
		SELECT 'Title ' || $1::text || '-' || i, $1::text || '-' || i, '', 'scheduled',
		       now() - make_interval(secs => $2::int - i), $3, $4
		FROM generate_series(0, $2::int - 1) AS i`, prefix, n, lcPast, lcPast.Add(time.Hour))
	if err != nil {
		t.Fatalf("seed %d due rows %s: %v", n, prefix, err)
	}
}

func countWhere(t *testing.T, ctx context.Context, pool *pgxpool.Pool, prefix string, status content.Status) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE slug LIKE $1 AND status = $2`, prefix+"-%", string(status)).Scan(&n); err != nil {
		t.Fatalf("count %s %s: %v", prefix, status, err)
	}
	return n
}

// assertPublished checks one row was published by a worker batch: status,
// published_at set, scheduled_at cleared, updated_at newer than the seed, and
// the lifecycle fields consistent.
func assertPublished(t *testing.T, ctx context.Context, repo *Repository, id string) {
	t.Helper()
	c := lcLoad(t, ctx, repo, id)
	lcConsistent(t, c)
	if c.Status != content.StatusPublished || c.PublishedAt == nil || c.ScheduledAt != nil {
		t.Fatalf("row %s: status %s published_at %s scheduled_at %s", id, c.Status, lcTimeStr(c.PublishedAt), lcTimeStr(c.ScheduledAt))
	}
	if !c.UpdatedAt.After(lcPast.Add(time.Hour)) || !c.PublishedAt.After(lcPast) {
		t.Fatalf("row %s: updated_at %s published_at %s not refreshed", id, c.UpdatedAt, lcTimeStr(c.PublishedAt))
	}
}

// TestIntegrationPublishDueMatrix: one batch publishes exactly the due, live,
// scheduled rows and leaves every other row byte for byte unchanged.
func TestIntegrationPublishDueMatrix(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	now := time.Now().UTC()
	dueNew := dueInsert(t, ctx, pool, "due-newer", now.Add(-time.Hour))
	dueOld := dueInsert(t, ctx, pool, "due-older", now.Add(-48*time.Hour))
	future := dueInsert(t, ctx, pool, "future-scheduled", now.Add(48*time.Hour))
	draft := lcInsert(t, ctx, pool, "draft-row", content.StatusDraft)
	archived := lcInsert(t, ctx, pool, "archived-row", content.StatusArchived)
	published := lcInsert(t, ctx, pool, "published-row", content.StatusPublished)
	deleted := dueInsert(t, ctx, pool, "deleted-due", now.Add(-time.Hour))
	if err := repo.Delete(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	untouched := []string{future, draft, archived, published, deleted}
	before := map[string]string{}
	for _, id := range untouched {
		before[id] = lcSnapshot(t, ctx, pool, id)
	}

	n, err := repo.PublishDue(ctx, 50)
	if err != nil || n != 2 {
		t.Fatalf("PublishDue = %d, %v; want 2 rows", n, err)
	}
	assertPublished(t, ctx, repo, dueNew)
	assertPublished(t, ctx, repo, dueOld)
	for _, id := range untouched {
		if got := lcSnapshot(t, ctx, pool, id); got != before[id] {
			t.Fatalf("row %s changed:\n before %s\n after  %s", id, before[id], got)
		}
	}
	// Nothing is due any more, and a second batch changes nothing.
	again, err := repo.PublishDue(ctx, 50)
	if err != nil || again != 0 {
		t.Fatalf("second PublishDue = %d, %v; want 0", again, err)
	}
	for _, id := range untouched {
		if got := lcSnapshot(t, ctx, pool, id); got != before[id] {
			t.Fatalf("row %s changed by the second batch", id)
		}
	}
}

// TestIntegrationPublishDueLimitAndOrder: a batch takes at most limit rows, the
// oldest scheduled_at first.
func TestIntegrationPublishDueLimitAndOrder(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	dueInsertMany(t, ctx, pool, "ord", 7) // ord-0 is the oldest
	n, err := repo.PublishDue(ctx, 3)
	if err != nil || n != 3 {
		t.Fatalf("PublishDue(3) = %d, %v", n, err)
	}
	rows, err := pool.Query(ctx, `SELECT slug FROM contents WHERE status = 'published' ORDER BY slug`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if fmt.Sprint(got) != "[ord-0 ord-1 ord-2]" {
		t.Fatalf("published %v, want the three oldest", got)
	}
}

// TestIntegrationPublishDueBacklogThroughWorker: 120 due rows are published by
// one worker pass of batches 50, 50 and 20 on the real repository.
func TestIntegrationPublishDueBacklogThroughWorker(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	dueInsertMany(t, ctx, pool, "backlog", 120)
	worker := content.NewScheduledPublisher(repo, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	worker.Start()
	deadline := time.Now().Add(20 * time.Second)
	for countWhere(t, ctx, pool, "backlog", content.StatusPublished) < 120 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := worker.Shutdown(stopCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := countWhere(t, ctx, pool, "backlog", content.StatusPublished); got != 120 {
		t.Fatalf("%d rows published, want 120", got)
	}
	if got := countWhere(t, ctx, pool, "backlog", content.StatusScheduled); got != 0 {
		t.Fatalf("%d rows still scheduled", got)
	}
}

// TestIntegrationPublishDueConcurrentWorkers: four workers drain the same due
// set at once. SKIP LOCKED gives every row to exactly one batch, so the rows the
// workers report add up to the due count, and no worker fails. Repeated 25 times
// on fresh due rows.
func TestIntegrationPublishDueConcurrentWorkers(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	const workers, due, iterations = 4, 130, 25
	for iter := 0; iter < iterations; iter++ {
		prefix := fmt.Sprintf("conc%d", iter)
		dueInsertMany(t, ctx, pool, prefix, due)
		var wg sync.WaitGroup
		start := make(chan struct{})
		reported := make([]int, workers)
		errs := make([]error, workers)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for {
					n, err := repo.PublishDue(ctx, 50)
					if err != nil {
						errs[w] = err
						return
					}
					if n == 0 {
						return
					}
					reported[w] += n
				}
			}()
		}
		close(start)
		wg.Wait()
		total := 0
		for w := 0; w < workers; w++ {
			if errs[w] != nil {
				t.Fatalf("iteration %d worker %d: %v", iter, w, errs[w])
			}
			total += reported[w]
		}
		if total != due {
			t.Fatalf("iteration %d: workers reported %d rows %v, want %d", iter, total, reported, due)
		}
		if got := countWhere(t, ctx, pool, prefix, content.StatusPublished); got != due {
			t.Fatalf("iteration %d: %d rows published, want %d", iter, got, due)
		}
		if got := countWhere(t, ctx, pool, prefix, content.StatusScheduled); got != 0 {
			t.Fatalf("iteration %d: %d rows still scheduled", iter, got)
		}
	}
}

// TestIntegrationPublishDueRacesWithTransitions: cancel-schedule and archive run
// against a worker batch on the same due row. Valid outcomes:
//   - cancel-schedule: the batch wins (published, and the transition gets
//     ErrInvalidState) or the transition wins (draft, nothing published).
//   - archive: published is a valid source for archive, so the transition
//     always succeeds and the final state is archived, whether the batch ran
//     before it (published, then archived) or the transition won first.
//
// The CHECK is never violated: no call may fail with anything else. Repeated 25
// times per transition.
func TestIntegrationPublishDueRacesWithTransitions(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	const iterations = 25
	cases := []struct {
		name        string
		tr          content.Transition
		want        content.Status
		publishWins bool // the batch's win leaves the row published
	}{
		{"cancel-schedule", content.TransitionCancelSchedule, content.StatusDraft, true},
		{"archive", content.TransitionArchive, content.StatusArchived, false},
	}
	for _, tc := range cases {
		workerWins, transitionWins := 0, 0
		for iter := 0; iter < iterations; iter++ {
			id := dueInsert(t, ctx, pool, fmt.Sprintf("race-%s-%d", tc.name, iter), time.Now().UTC().Add(-time.Hour))
			var n int
			var batchErr, transErr error
			var wg sync.WaitGroup
			start := make(chan struct{})
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				n, batchErr = repo.PublishDue(ctx, 50)
			}()
			go func() {
				defer wg.Done()
				<-start
				_, transErr = lcApply(ctx, repo, tc.tr, id, time.Time{})
			}()
			close(start)
			wg.Wait()

			if batchErr != nil {
				t.Fatalf("%s #%d: batch failed: %v", tc.name, iter, batchErr)
			}
			final := lcLoad(t, ctx, repo, id)
			lcConsistent(t, final)
			switch {
			case tc.publishWins && n == 1 && final.Status == content.StatusPublished && errors.Is(transErr, content.ErrInvalidState):
				workerWins++
			case !tc.publishWins && n == 1 && transErr == nil && final.Status == tc.want && final.PublishedAt == nil && final.ScheduledAt == nil:
				workerWins++ // published first, then archived
			case n == 0 && transErr == nil && final.Status == tc.want && final.PublishedAt == nil && final.ScheduledAt == nil:
				transitionWins++
			default:
				t.Fatalf("%s #%d: batch rows %d, transition error %v, final status %s", tc.name, iter, n, transErr, final.Status)
			}
		}
		t.Logf("%s: worker won %d, transition won %d of %d", tc.name, workerWins, transitionWins, iterations)
	}
}

// TestIntegrationPublishDueCancelledBatchRollsBack: a batch that holds its row
// locks is cancelled through its context. The transaction rolls back, the rows
// stay scheduled, and a later batch publishes them. A test-only trigger in the
// random schema keeps the batch inside its UPDATE after the rows are locked.
func TestIntegrationPublishDueCancelledBatchRollsBack(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	const rows = 5
	dueInsertMany(t, ctx, pool, "cancel", rows)
	for _, stmt := range []string{
		`CREATE FUNCTION hold_publish() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(8); RETURN NEW; END $$`,
		`CREATE TRIGGER hold_publish BEFORE UPDATE ON contents FOR EACH ROW WHEN (NEW.status = 'published') EXECUTE FUNCTION hold_publish()`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("test trigger setup: %v", err)
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := repo.PublishDue(batchCtx, 50)
		done <- result{n, err}
	}()

	// The batch is inside its UPDATE (sleeping in the test trigger) after it has
	// locked its rows. Watching pg_stat_activity does not lock anything, so it
	// cannot make the batch skip a row.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var sleeping int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND pid <> pg_backend_pid() AND wait_event = 'PgSleep' AND query LIKE 'UPDATE contents SET status = ''published''%'`).Scan(&sleeping)
		if err != nil {
			t.Fatalf("activity probe: %v", err)
		}
		if sleeping > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the batch never reached its UPDATE")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// With the batch in its UPDATE, SKIP LOCKED finds none of its rows free.
	lockable := func() int {
		var free int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT id FROM contents WHERE status = 'scheduled'
			FOR UPDATE SKIP LOCKED) AS free`).Scan(&free)
		if err != nil {
			t.Fatalf("lock probe: %v", err)
		}
		return free
	}
	if free := lockable(); free != 0 {
		t.Fatalf("%d rows were free while the batch was running, want 0", free)
	}
	cancel()
	select {
	case r := <-done:
		if r.n != 0 || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("cancelled batch = %d, %v; want 0 rows and context.Canceled", r.n, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the cancelled batch did not return")
	}

	if _, err := pool.Exec(ctx, `DROP TRIGGER hold_publish ON contents`); err != nil {
		t.Fatal(err)
	}
	// The server releases the locks once it has rolled the batch back.
	var published int
	deadline = time.Now().Add(20 * time.Second)
	for published < rows && time.Now().Before(deadline) {
		n, err := repo.PublishDue(ctx, 50)
		if err != nil {
			t.Fatalf("later batch: %v", err)
		}
		published += n
		if published < rows {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if published != rows {
		t.Fatalf("later batches published %d rows, want %d", published, rows)
	}
	if got := countWhere(t, ctx, pool, "cancel", content.StatusPublished); got != rows {
		t.Fatalf("%d rows published, want %d", got, rows)
	}
}
