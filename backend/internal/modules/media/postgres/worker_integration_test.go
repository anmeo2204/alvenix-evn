package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/media"
	"sync"
	"testing"
	"time"
)

// Runs inside the existing isolated, opt-in dedicated PostgreSQL fixture.
func imageWorkerIntegration(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	repo := New(pool)
	newImage := func(n string) string {
		id := "10000000-0000-4000-8000-" + n
		in := media.Intent{ID: id, Key: id, Backend: "local", Name: "image.png", Deadline: time.Now().Add(time.Hour)}
		if e := repo.Create(ctx, in); e != nil {
			t.Fatal(e)
		}
		c, e := repo.Claim(ctx, id)
		if e != nil {
			t.Fatal(e)
		}
		defer c.Close(ctx)
		if e = c.Complete(ctx, media.Media{ID: id, Key: id, Backend: "local", Name: in.Name, MIME: "image/png", Kind: "image", Bytes: 10, Checksum: "immutable", CreatedAt: time.Now()}); e != nil {
			t.Fatal(e)
		}
		var status string
		var count int
		if e = pool.QueryRow(ctx, `SELECT m.status,count(j.id) FROM media m JOIN media_jobs j ON j.media_id=m.id WHERE m.id=$1 GROUP BY m.status`, id).Scan(&status, &count); e != nil || status != "processing" || count != 1 {
			t.Fatal("atomic enqueue", e)
		}
		return id
	}
	id := newImage("000000000001")
	var wg sync.WaitGroup
	results := make(chan media.ImageJob, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, e := repo.ClaimImage(ctx)
			if e != nil {
				errs <- e
			} else {
				results <- j
			}
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	if len(results) != 1 || len(errs) != 1 {
		t.Fatal("claims not exclusive")
	}
	for e := range errs {
		if !errors.Is(e, media.ErrUnavailable) {
			t.Fatal(e)
		}
	}
	j := <-results
	variants := func(prefix string) []media.Variant {
		v := make([]media.Variant, 3)
		for i, n := range []string{"thumbnail-v1", "resize-v1", "webp-v1"} {
			v[i] = media.Variant{Name: n, Key: prefix + []string{"000000000001", "000000000002", "000000000003"}[i], MIME: "image/png", Bytes: 10, Checksum: "variant"}
		}
		return v
	}
	first := variants("20000000-0000-4000-8000-")
	if e := repo.ReserveImages(ctx, j, first); e != nil {
		t.Fatal(e)
	}
	if v, e := repo.ReadyVariants(ctx, id); e != nil || len(v) != 0 {
		t.Fatal("unwritten variant ready")
	}
	// Simulate a crash after reserved object writes, before publication.
	if _, e := pool.Exec(ctx, `UPDATE media_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1`, j.ID); e != nil {
		t.Fatal(e)
	}
	next, e := repo.ClaimImage(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if next.Token == j.Token || next.Attempts != 2 {
		t.Fatal("lease not renewed")
	}
	if e = repo.PublishImages(ctx, j, first); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("stale completion accepted", e)
	}
	if e = repo.ReserveImages(ctx, j, first); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("stale reservation accepted", e)
	}
	if e = repo.ReleaseImage(ctx, j); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("stale release accepted", e)
	}
	if e = repo.FailImage(ctx, j, "unsafe", true); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("stale failure accepted", e)
	}
	abandoned, e := repo.AbandonedImages(ctx, 30)
	if e != nil || len(abandoned) != 3 {
		t.Fatal("crash keys not recoverable", e)
	}
	second := variants("30000000-0000-4000-8000-")
	if e = repo.ReserveImages(ctx, next, second); e != nil {
		t.Fatal(e)
	}
	if e = repo.PublishImages(ctx, next, second); e != nil {
		t.Fatal(e)
	}
	if e = repo.PublishImages(ctx, next, second); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("duplicate publication accepted")
	}
	v, e := repo.ReadyVariants(ctx, id)
	if e != nil || len(v) != 3 {
		t.Fatal("variants missing", e)
	}
	var checksum, status string
	if e = pool.QueryRow(ctx, `SELECT checksum,status FROM media WHERE id=$1`, id).Scan(&checksum, &status); e != nil || checksum != "immutable" || status != "ready" {
		t.Fatal("original modified")
	}
	if _, e = pool.Exec(ctx, `UPDATE media SET deleted_at=now() WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if v, e = repo.ReadyVariants(ctx, id); e != nil || len(v) != 0 {
		t.Fatal("deleted Media readable")
	}
	newImage("000000000002")
	for attempt := 1; attempt <= 5; attempt++ {
		j, e = repo.ClaimImage(ctx)
		if e != nil || j.Attempts != attempt {
			t.Fatal("retry claim", e)
		}
		if e = repo.FailImage(ctx, j, "password=private", false); e != nil {
			t.Fatal(e)
		}
		var code, message string
		var delay float64
		if e = pool.QueryRow(ctx, `SELECT status,safe_error_code,safe_error_message,extract(epoch from run_after-clock_timestamp())::double precision FROM media_jobs WHERE id=$1`, j.ID).Scan(&status, &code, &message, &delay); e != nil {
			t.Fatal(e)
		}
		if code != "processing_unavailable" || message != "Image processing failed" || delay < media.RetryDelay(attempt).Seconds()-1 || delay > media.RetryDelay(attempt).Seconds() {
			t.Fatal("unsafe reason or missing backoff")
		}
		if attempt == 5 {
			if status != "failed" {
				t.Fatal("fifth attempt not final")
			}
		} else {
			if status != "queued" {
				t.Fatal("missing retry")
			}
			if _, e = pool.Exec(ctx, `UPDATE media_jobs SET run_after=clock_timestamp() WHERE id=$1`, j.ID); e != nil {
				t.Fatal(e)
			}
		}
	}
	newImage("000000000003")
	j, e = repo.ClaimImage(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = repo.ReleaseImage(ctx, j); e != nil {
		t.Fatal(e)
	}
	next, e = repo.ClaimImage(ctx)
	if e != nil || next.Token == j.Token {
		t.Fatal("shutdown release not reclaimable", e)
	}
	if _, e = pool.Exec(ctx, `UPDATE media_jobs SET attempts=5,lease_until=clock_timestamp()-interval '1 second' WHERE id=$1`, next.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = repo.ClaimImage(ctx); !errors.Is(e, media.ErrUnavailable) {
		t.Fatal("expired fifth claim rerun")
	}
	var attempts int
	if e = pool.QueryRow(ctx, `SELECT j.status,j.attempts,m.status FROM media_jobs j JOIN media m ON m.id=j.media_id WHERE j.id=$1`, next.ID).Scan(&status, &attempts, &checksum); e != nil || status != "failed" || checksum != "failed" || attempts != 5 {
		t.Fatal("expired final claim not failed atomically", e)
	}
	for i, kind := range []string{"pdf", "document"} {
		id := []string{"40000000-0000-4000-8000-000000000001", "40000000-0000-4000-8000-000000000002"}[i]
		if e = repo.Create(ctx, media.Intent{ID: id, Key: id, Backend: "local", Name: "file", Deadline: time.Now().Add(time.Hour)}); e != nil {
			t.Fatal(e)
		}
		c, e := repo.Claim(ctx, id)
		if e != nil {
			t.Fatal(e)
		}
		if e = c.Complete(ctx, media.Media{ID: id, Key: id, Backend: "local", Name: "file", Kind: kind, MIME: "application/pdf", Checksum: "original", Bytes: 1, CreatedAt: time.Now()}); e != nil {
			t.Fatal(e)
		}
		_ = c.Close(ctx)
		var count int
		if e = pool.QueryRow(ctx, `SELECT m.status,(SELECT count(*) FROM media_jobs WHERE media_id=m.id) FROM media m WHERE id=$1`, id).Scan(&status, &count); e != nil || status != "ready" || count != 0 {
			t.Fatal("nonimage entered image queue", e)
		}
	}

}
