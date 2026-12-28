package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/image/webp"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

type workerRepo struct {
	releaseAt, releaseDeadline time.Time
	releaseContextErr          error
	releasedJob                ImageJob
	job                        ImageJob
	claimed                    bool
	variants                   []Variant
	published                  bool
	code                       string
	terminal                   bool
	released                   chan struct{}
	reserved                   bool
}

func (r *workerRepo) ClaimImage(context.Context) (ImageJob, error) {
	if r.claimed {
		return ImageJob{}, ErrUnavailable
	}
	r.claimed = true
	return r.job, nil
}
func (r *workerRepo) ReserveImages(_ context.Context, _ ImageJob, v []Variant) error {
	r.variants = v
	r.reserved = true
	return nil
}
func (r *workerRepo) PublishImages(context.Context, ImageJob, []Variant) error {
	r.published = true
	return nil
}
func (r *workerRepo) FailImage(_ context.Context, _ ImageJob, c string, b bool) error {
	r.code = c
	r.terminal = b
	return nil
}
func (r *workerRepo) ReleaseImage(ctx context.Context, j ImageJob) error {
	r.releasedJob = j
	r.releaseAt = time.Now()
	r.releaseDeadline, _ = ctx.Deadline()
	r.releaseContextErr = ctx.Err()
	close(r.released)
	return nil
}

func (r *workerRepo) AbandonedImages(context.Context, int) ([]VariantObject, error) { return nil, nil }

type workerStore struct {
	repo     *workerRepo
	original []byte
	writes   int
	fail     int
}

func (s *workerStore) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.original)), nil
}
func (s *workerStore) PutCreate(_ context.Context, key string, r io.Reader, n int64) error {
	if !s.repo.reserved || s.repo.published {
		return errors.New("invalid publication order")
	}
	if key == "original" {
		return errors.New("original overwritten")
	}
	s.writes++
	if s.writes == s.fail {
		return errors.New("secret infrastructure diagnostic")
	}
	_, e := io.Copy(io.Discard, r)
	return e
}
func (s *workerStore) Exists(context.Context, string) (bool, error) { return true, nil }
func (s *workerStore) Delete(context.Context, string) error         { return nil }

type encoderFunc func(context.Context, io.Reader) ([][]byte, error)

func (f encoderFunc) Encode(c context.Context, r io.Reader) ([][]byte, error) { return f(c, r) }
func TestWorkerPublicationAndFailures(t *testing.T) {
	for _, failure := range []int{0, 1, 3} {
		t.Run(string(rune('0'+failure)), func(t *testing.T) {
			r := &workerRepo{}
			original, m := verifiedWorkerFixture(t)
			s := &workerStore{repo: r, original: original, fail: failure}
			w := &ImageWorker{repo: r, stores: Registry{"local": s}, encoder: encoderFunc(func(context.Context, io.Reader) ([][]byte, error) { return [][]byte{{1}, {2}, {3}}, nil })}
			w.process(context.Background(), ImageJob{Media: m})
			if r.published != (failure == 0) {
				t.Fatal("partial variants became ready")
			}
			if failure != 0 && r.code != "processing_unavailable" {
				t.Fatal("unsafe failure")
			}
			if !bytes.Equal(s.original, original) {
				t.Fatal("original changed")
			}
			seen := map[string]bool{}
			for _, v := range r.variants {
				if seen[v.Key] || len(v.Key) != 36 {
					t.Fatal("keys reused")
				}
				seen[v.Key] = true
			}
		})
	}
}
func TestWorkerTerminalAndNonimage(t *testing.T) {
	for _, kind := range []string{"pdf", "document", "image"} {
		r := &workerRepo{}
		original, m := verifiedWorkerFixture(t)
		m.Kind = kind
		s := &workerStore{repo: r, original: original}
		called := false
		w := &ImageWorker{repo: r, stores: Registry{"local": s}, encoder: encoderFunc(func(context.Context, io.Reader) ([][]byte, error) { called = true; return nil, ErrInvalidImage })}
		w.process(context.Background(), ImageJob{Media: m})
		if called != (kind == "image") || !r.terminal || r.code != "invalid_image" {
			t.Fatal("terminal classification")
		}
	}
	for i, want := range []time.Duration{5, 10, 20, 40, 80} {
		if RetryDelay(i+1) != want*time.Second {
			t.Fatal("backoff")
		}
	}
}
func TestWorkerShutdownReleases(t *testing.T) {
	entered := make(chan struct{})
	original, m := verifiedWorkerFixture(t)
	r := &workerRepo{job: ImageJob{Media: m}, released: make(chan struct{})}
	s := &workerStore{repo: r, original: original}
	w := NewImageWorker(r, Registry{"local": s}, encoderFunc(func(ctx context.Context, _ io.Reader) ([][]byte, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}))
	<-entered
	c, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if e := w.Shutdown(c); e != nil {
		t.Fatal(e)
	}
	select {
	case <-r.released:
	default:
		t.Fatal("claim not released before shutdown returned")
	}
}
func TestEncoderLimitsAndCancellation(t *testing.T) {
	e := &CWebPEncoder{executable: "unreachable"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Encode(ctx, bytes.NewReader([]byte("x"))); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, b := range [][]byte{[]byte("corrupt"), make([]byte, MaxFileBytes+1)} {
		if _, err := e.Encode(context.Background(), bytes.NewReader(b)); !errors.Is(err, ErrInvalidImage) {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 10001, 1)))
	if _, err := e.Encode(context.Background(), &b); !errors.Is(err, ErrInvalidImage) {
		t.Fatal(err)
	}
	var diagnostic boundedBuffer
	_, _ = diagnostic.Write(make([]byte, 10000))
	if diagnostic.Len() != 4096 {
		t.Fatal("diagnostics unbounded")
	}
}
func TestCWebPRecipes(t *testing.T) {
	if _, err := exec.LookPath("cwebp"); err != nil {
		t.Skip("cwebp fixture verification requires production encoder")
	}
	e, err := NewCWebPEncoder()
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []image.Point{{1600, 800}, {20, 10}} {
		img := image.NewNRGBA(image.Rect(0, 0, size.X, size.Y))
		img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 80})
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		out, err := e.Encode(context.Background(), &b)
		if err != nil {
			t.Fatal(err)
		}
		for i, data := range out {
			decoded, format, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			limit := 1280
			if i == 0 {
				limit = 320
			}
			w := min(size.X, limit)
			if decoded.Bounds().Dx() != w || decoded.Bounds().Dy() != w/2 {
				t.Fatal("recipe dimensions")
			}
			want := "png"
			if i == 2 {
				want = "webp"
				if _, err = webp.Decode(bytes.NewReader(data)); err != nil {
					t.Fatal(err)
				}
			}
			if format != want {
				t.Fatal("recipe MIME")
			}
		}
	}
}
func init() {
	if os.Getenv("MEDIA_ENCODER_HELPER") == "1" {
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
}
func TestEncoderCommandCancellation(t *testing.T) {
	t.Setenv("MEDIA_ENCODER_HELPER", "1")
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	e := &CWebPEncoder{executable: os.Args[0]}
	start := time.Now()
	if _, err := e.Encode(ctx, &b); err == nil || ctx.Err() == nil {
		t.Fatal("encoder ignored cancellation")
	}
	if time.Since(start) > time.Second {
		t.Fatal("encoder did not stop promptly")
	}
}

func TestEncoderGIFFirstFrameAndAlpha(t *testing.T) {
	if _, err := exec.LookPath("cwebp"); err != nil {
		t.Skip("cwebp fixture verification requires production encoder")
	}
	e, err := NewCWebPEncoder()
	if err != nil {
		t.Fatal(err)
	}
	palette := color.Palette{color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}, color.Transparent}
	first := image.NewPaletted(image.Rect(0, 0, 2, 1), palette)
	first.SetColorIndex(1, 0, 2)
	second := image.NewPaletted(first.Bounds(), palette)
	second.SetColorIndex(0, 0, 1)
	var b bytes.Buffer
	if err = gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	out, err := e.Encode(context.Background(), &b)
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range out {
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r, _, blue, _ := img.At(0, 0).RGBA()
		_, _, _, alpha := img.At(1, 0).RGBA()
		if r == 0 || blue != 0 || alpha != 0 {
			t.Fatal("first frame or alpha not preserved")
		}
	}
}

func verifiedWorkerFixture(t *testing.T) ([]byte, Media) {
	t.Helper()
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 2, 2))); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b.Bytes())
	return b.Bytes(), Media{Kind: "image", Backend: "local", Key: "original", MIME: "image/png", Bytes: int64(b.Len()), Checksum: hex.EncodeToString(sum[:])}
}
func TestWorkerRejectsOriginalMismatchBeforeEncoder(t *testing.T) {
	for _, field := range []string{"checksum", "mime", "bytes"} {
		t.Run(field, func(t *testing.T) {
			original, m := verifiedWorkerFixture(t)
			switch field {
			case "checksum":
				m.Checksum = "wrong"
			case "mime":
				m.MIME = "image/jpeg"
			case "bytes":
				m.Bytes++
			}
			r := &workerRepo{}
			s := &workerStore{repo: r, original: original}
			w := &ImageWorker{repo: r, stores: Registry{"local": s}, encoder: encoderFunc(func(context.Context, io.Reader) ([][]byte, error) {
				t.Error("encoder received unverified original")
				return nil, nil
			})}
			w.process(context.Background(), ImageJob{Media: m})
			if !r.terminal || r.code != "invalid_image" || r.reserved || s.writes != 0 {
				t.Fatal("mismatched original accepted")
			}
		})
	}
}
func TestShutdownStuckDecoderReturnsAndReleasesWithinBudget(t *testing.T) {
	original, m := verifiedWorkerFixture(t)
	entered, unblock := make(chan struct{}), make(chan struct{})
	r := &workerRepo{job: ImageJob{Media: m}, released: make(chan struct{})}
	s := &workerStore{repo: r, original: original}
	w := NewImageWorker(r, Registry{"local": s}, encoderFunc(func(context.Context, io.Reader) ([][]byte, error) {
		close(entered)
		<-unblock
		return [][]byte{{1}, {2}, {3}}, nil
	}))
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := w.Shutdown(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 200*time.Millisecond {
		t.Fatal("shutdown exceeded budget", err)
	}
	select {
	case <-r.released:
	default:
		t.Fatal("stuck decoder prevented release")
	}
	deadline, _ := ctx.Deadline()
	if r.releaseContextErr != nil || !r.releaseAt.Before(deadline) || r.releaseDeadline.After(deadline) {
		t.Error("release was not inside shared budget")
	}
	close(unblock)
	select {
	case <-w.done:
	case <-time.After(time.Second):
		t.Fatal("worker did not finish after decoder returned")
	}
	if r.reserved || r.published || s.writes != 0 {
		t.Fatal("cancelled decoder performed I/O after shutdown")
	}
}

type claimHookRepo struct {
	workerRepo
	claim func(context.Context) (ImageJob, error)
}

func (r *claimHookRepo) ClaimImage(ctx context.Context) (ImageJob, error) { return r.claim(ctx) }
func TestShutdownOverlappingClaim(t *testing.T) {
	for _, afterSnapshot := range []bool{false, true} {
		name := "before cancellation"
		if afterSnapshot {
			name = "after cancellation snapshot"
		}
		t.Run(name, func(t *testing.T) {
			entered, returnClaim := make(chan struct{}), make(chan struct{})
			job := ImageJob{ID: "job", Token: "exact-token"}
			repo := &claimHookRepo{workerRepo: workerRepo{released: make(chan struct{})}}
			repo.claim = func(ctx context.Context) (ImageJob, error) {
				close(entered)
				if afterSnapshot {
					<-ctx.Done()
				} else {
					<-returnClaim
				}
				return job, nil
			}
			w := NewImageWorker(repo, nil, encoderFunc(func(context.Context, io.Reader) ([][]byte, error) {
				t.Error("claim returned during shutdown was processed")
				return nil, nil
			}))
			<-entered
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			result := make(chan error, 1)
			go func() { result <- w.Shutdown(ctx) }()
			<-w.stop
			if !afterSnapshot {
				close(returnClaim)
			}
			select {
			case e := <-result:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(time.Second):
				t.Fatal("shutdown hung on claim")
			}
			select {
			case <-repo.released:
			default:
				t.Fatal("late claim was not released")
			}
			deadline, _ := ctx.Deadline()
			if repo.releasedJob.Token != job.Token || repo.releasedJob.ID != job.ID || repo.releaseContextErr != nil || repo.releaseDeadline.After(deadline) {
				t.Fatal("claim release was not fresh, bounded and token exact")
			}
			if repo.reserved || repo.published || repo.code != "" {
				t.Fatal("late claim performed processing")
			}
		})
	}
}
func TestWorkerPollsAfterEmptyQueue(t *testing.T) {
	polled := make(chan struct{})
	repo := &claimHookRepo{}
	calls := 0
	repo.claim = func(context.Context) (ImageJob, error) {
		calls++
		if calls == 2 {
			close(polled)
		}
		return ImageJob{}, ErrUnavailable
	}
	w := NewImageWorker(repo, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	defer w.Shutdown(ctx)
	select {
	case <-polled:
	case <-ctx.Done():
		t.Fatal("worker stopped polling an empty queue")
	}
}
