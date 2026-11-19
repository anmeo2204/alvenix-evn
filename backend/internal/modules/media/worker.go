package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"sync"
	"time"
)

const AttemptTimeout = 120 * time.Second
const MaxClaims = 5

type ImageJob struct {
	ID, Token string
	Attempts  int
	Media     Media
}
type Variant struct {
	Name, Key, MIME, Checksum string
	Bytes                     int64
}
type VariantObject struct{ Backend, Key string }
type ImageRepository interface {
	ClaimImage(context.Context) (ImageJob, error)
	ReserveImages(context.Context, ImageJob, []Variant) error
	PublishImages(context.Context, ImageJob, []Variant) error
	FailImage(context.Context, ImageJob, string, bool) error
	ReleaseImage(context.Context, ImageJob) error
	AbandonedImages(context.Context, int) ([]VariantObject, error)
}
type ImageEncoder interface {
	Encode(context.Context, io.Reader) ([][]byte, error)
}

var ErrInvalidImage = errors.New("invalid image")

func RetryDelay(attempt int) time.Duration {
	return time.Second * time.Duration(1<<min(max(attempt-1, 0), 4)) * 5
}

type ImageWorker struct {
	repo             ImageRepository
	stores           Registry
	encoder          ImageEncoder
	stop             chan struct{}
	done             chan struct{}
	cancel           context.CancelFunc
	once             sync.Once
	mu               sync.Mutex
	active           *ImageJob
	shutdownDeadline time.Time
}

func NewImageWorker(repo ImageRepository, stores Registry, encoder ImageEncoder) *ImageWorker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &ImageWorker{repo: repo, stores: stores, encoder: encoder, stop: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
	go w.run(ctx)
	return w
}
func (w *ImageWorker) Shutdown(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		deadline, _ = ctx.Deadline()
	}
	w.mu.Lock()
	if w.shutdownDeadline.IsZero() || deadline.Before(w.shutdownDeadline) {
		w.shutdownDeadline = deadline
	}
	w.once.Do(func() { close(w.stop) })
	w.mu.Unlock()
	remaining := time.Until(deadline)
	reserve := min(3*time.Second, max(remaining/2, 0))
	timer := time.NewTimer(max(remaining-reserve, 0))
	defer timer.Stop()
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
	case <-timer.C:
	}
	// Snapshot before cancellation: even a decoder that never returns cannot
	// prevent the exact active token from being released within the budget.
	w.mu.Lock()
	var active *ImageJob
	if w.active != nil {
		copy := *w.active
		active = &copy
	}
	w.cancel()
	w.mu.Unlock()
	released := make(chan struct{})
	go func() {
		defer close(released)
		if active != nil {
			w.release(*active, deadline)
		}
	}()
	select {
	case <-released:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// release uses a fresh context because the claim/attempt context may already
// be cancelled. A late claim shares the shutdown deadline when one is set.
func (w *ImageWorker) release(j ImageJob, deadline time.Time) {
	cap := time.Now().Add(3 * time.Second)
	if deadline.IsZero() || cap.Before(deadline) {
		deadline = cap
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	_ = w.repo.ReleaseImage(ctx, j)
}

func (w *ImageWorker) run(ctx context.Context) {
	defer close(w.done)
	defer w.cancel()
	for {
		select {
		case <-w.stop:
			return
		default:
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		j, e := w.repo.ClaimImage(c)
		cancel()
		if e == nil {
			w.mu.Lock()
			stopping := ctx.Err() != nil
			select {
			case <-w.stop:
				stopping = true
			default:
			}
			if stopping {
				deadline := w.shutdownDeadline
				w.mu.Unlock()
				w.release(j, deadline)
				return
			}
			w.active = &j
			w.mu.Unlock()
			w.process(ctx, j)
			w.mu.Lock()
			w.active = nil
			w.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			w.cleanup(ctx)
			continue
		}
		w.cleanup(ctx)
		select {
		case <-w.stop:
			return
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (w *ImageWorker) cleanup(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	objects, e := w.repo.AbandonedImages(c, 30)
	if e != nil {
		return
	}
	for _, o := range objects {
		s, e := w.stores.Resolve(o.Backend)
		if e == nil {
			_ = s.Delete(c, o.Key)
			_ = s.Delete(c, o.Key+".part")
		}
	}
}
func (w *ImageWorker) process(parent context.Context, j ImageJob) {
	ctx, cancel := context.WithTimeout(parent, AttemptTimeout)
	defer cancel()
	e := w.attempt(ctx, j)
	if e == nil {
		return
	}
	if parent.Err() != nil {
		return
	}
	c, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	code := "processing_unavailable"
	terminal := errors.Is(e, ErrInvalidImage)
	if terminal {
		code = "invalid_image"
	}
	_ = w.repo.FailImage(c, j, code, terminal)
}
func (w *ImageWorker) attempt(ctx context.Context, j ImageJob) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if j.Media.Kind != "image" {
		return ErrInvalidImage
	}
	r, e := w.stores.Open(ctx, j.Media)
	if e != nil {
		return e
	}
	original, e := io.ReadAll(io.LimitReader(contextReader{ctx, r}, MaxFileBytes+1))
	_ = r.Close()
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if len(original) == 0 || int64(len(original)) > MaxFileBytes || int64(len(original)) != j.Media.Bytes {
		return ErrInvalidImage
	}
	checksum := sha256.Sum256(original)
	if hex.EncodeToString(checksum[:]) != j.Media.Checksum {
		return ErrInvalidImage
	}
	cfg, format, e := image.DecodeConfig(contextReader{ctx, bytes.NewReader(original)})
	if e != nil || !dimensions(cfg.Width, cfg.Height) || "image/"+format != j.Media.MIME {
		return ErrInvalidImage
	}
	data, e := w.encoder.Encode(ctx, bytes.NewReader(original))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		return e
	}
	if len(data) != 3 {
		return ErrInvalidImage
	}
	variants := make([]Variant, 3)
	names := []string{"thumbnail-v1", "resize-v1", "webp-v1"}
	for i, b := range data {
		if len(b) == 0 || int64(len(b)) > MaxFileBytes {
			return ErrInvalidImage
		}
		key, e := uuid()
		if e != nil {
			return e
		}
		sum := sha256.Sum256(b)
		mime := "image/png"
		if i == 2 {
			mime = "image/webp"
		}
		variants[i] = Variant{Name: names[i], Key: key, MIME: mime, Checksum: hex.EncodeToString(sum[:]), Bytes: int64(len(b))}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = w.repo.ReserveImages(ctx, j, variants); e != nil {
		return e
	}
	s, e := w.stores.Resolve(j.Media.Backend)
	if e != nil {
		return e
	}
	for i, v := range variants {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = s.PutCreate(ctx, v.Key, bytes.NewReader(data[i]), v.Bytes); e != nil {
			return e
		}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return w.repo.PublishImages(ctx, j, variants)
}
