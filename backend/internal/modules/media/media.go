// Package media owns verified private originals and their durable upload lifecycle.
package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang-core/backend/internal/shared/apperror"
)

const MaxFileBytes int64 = 16 << 20
const MaxRequestBytes int64 = MaxFileBytes + (64 << 10)
const UploadLifetime = 15 * time.Minute
const OperationTimeout = 30 * time.Second

var ErrUnavailable = errors.New("media intent unavailable")

type Media struct {
	FolderID   *string   `json:"folder_id"`
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	MIME       string    `json:"verified_mime"`
	Bytes      int64     `json:"bytes"`
	Checksum   string    `json:"checksum"`
	Kind       string    `json:"kind"`
	Visibility string    `json:"visibility"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	Backend    string    `json:"-"`
	Key        string    `json:"-"`
}
type Intent struct {
	ID, Backend, Key, Name, State string
	Deadline                      time.Time
}

// Claim holds the same exclusive durable lock for upload and recovery. Complete
// inserts verified Media and completes the intent in one acknowledged commit.
type Claim interface {
	Intent() Intent
	Ready(context.Context) (bool, error)
	Complete(context.Context, Media) error
	Retry(context.Context, time.Time) error
	Close(context.Context) error
}
type Repository interface {
	Create(context.Context, Intent) error
	Claim(context.Context, string) (Claim, error)
	Expired(context.Context, time.Time, int) ([]string, error)
}
type Storage interface {
	PutCreate(context.Context, string, io.Reader, int64) error
	Open(context.Context, string) (io.ReadCloser, error)
	Exists(context.Context, string) (bool, error)
	Delete(context.Context, string) error
}
type Registry map[string]Storage

func (r Registry) Resolve(backend string) (Storage, error) {
	s, ok := r[backend]
	if !ok || s == nil {
		return nil, errors.New("storage backend unavailable")
	}
	return s, nil
}
func (r Registry) Open(ctx context.Context, m Media) (io.ReadCloser, error) {
	s, e := r.Resolve(m.Backend)
	if e != nil {
		return nil, e
	}
	return s.Open(ctx, m.Key)
}
func (r Registry) Exists(ctx context.Context, m Media) (bool, error) {
	s, e := r.Resolve(m.Backend)
	if e != nil {
		return false, e
	}
	return s.Exists(ctx, m.Key)
}
func (r Registry) Delete(ctx context.Context, m Media) error {
	s, e := r.Resolve(m.Backend)
	if e != nil {
		return e
	}
	return s.Delete(ctx, m.Key)
}

type Service struct {
	repo    Repository
	stores  Registry
	backend string
	spool   *os.Root
}

func NewService(repo Repository, stores Registry, backend, spoolPath string) (*Service, error) {
	if _, err := stores.Resolve(backend); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(spoolPath, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(spoolPath, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(spoolPath)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, stores: stores, backend: backend, spool: root}, nil
}
func (s *Service) Close() error { return s.spool.Close() }
func Validation() error         { return apperror.New(apperror.Validation, "Invalid upload", nil) }
func internal(e error) error    { return apperror.New(apperror.Internal, "", e) }
func uuid() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
func safeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if len(name) > 255 || name == "." || name == "/" {
		return ""
	}
	return name
}

// Upload calls finishInput before publication, so additional multipart parts and
// truncated closing boundaries cannot produce a ready object.
func (s *Service) Upload(ctx context.Context, name, declared string, input io.Reader, finishInput func() error) (Media, error) {
	name = safeName(name)
	if name == "" {
		return Media{}, Validation()
	}
	id, e := uuid()
	if e != nil {
		return Media{}, internal(e)
	}
	keyID, e := uuid()
	if e != nil {
		return Media{}, internal(e)
	}
	in := Intent{ID: id, Backend: s.backend, Key: keyID, Name: name, State: "pending", Deadline: time.Now().Add(UploadLifetime)}
	if e = s.repo.Create(ctx, in); e != nil {
		return Media{}, internal(e)
	}
	claim, e := s.repo.Claim(ctx, id)
	if e != nil {
		return Media{}, internal(e)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = claim.Close(c)
	}()
	in = claim.Intent()
	if in.State != "pending" || !in.Deadline.After(time.Now()) {
		return Media{}, internal(ErrUnavailable)
	}
	f, e := s.spool.OpenFile(id, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return Media{}, internal(e)
	}
	defer f.Close()
	defer s.spool.Remove(id)
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(input, MaxFileBytes+1))
	if e != nil || n == 0 || n > MaxFileBytes {
		return Media{}, Validation()
	}
	if finishInput != nil {
		if e = finishInput(); e != nil {
			return Media{}, Validation()
		}
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return Media{}, internal(e)
	}
	mime, kind, e := verify(f, n, name, declared)
	if e != nil {
		return Media{}, Validation()
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return Media{}, internal(e)
	}
	m := Media{ID: id, Backend: in.Backend, Key: in.Key, Name: in.Name, MIME: mime, Kind: kind, Bytes: n, Checksum: hex.EncodeToString(hash.Sum(nil)), Visibility: "private", Status: "ready", CreatedAt: time.Now().UTC()}
	if kind == "image" {
		m.Status = "processing"
	}
	store, e := s.stores.Resolve(in.Backend)
	if e != nil {
		return Media{}, internal(e)
	}
	putCtx, cancel := context.WithTimeout(ctx, OperationTimeout)
	e = store.PutCreate(putCtx, in.Key, f, n)
	cancel()
	if e != nil {
		return Media{}, internal(e)
	}
	// Remove staging before committing ready; a crash after the final commit
	// therefore cannot strand a completed intent's private spool.
	if e = f.Close(); e != nil {
		return Media{}, internal(e)
	}
	if e = s.spool.Remove(id); e != nil {
		return Media{}, internal(e)
	}
	// A failed/ambiguous commit never yields 201 and never triggers eager deletion.
	// Recovery acquires a fresh claim and checks durable Media before cleanup.
	if e = claim.Complete(ctx, m); e != nil {
		return Media{}, internal(e)
	}
	return m, nil
}

// Recover is bounded by batch size and per-intent operation timeout. Tombstones
// are retained and revisited indefinitely: delayed remote writes may settle
// after a lost connection, and a single missing-object check is not final proof.
func (s *Service) Recover(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, Validation()
	}
	ids, e := s.repo.Expired(ctx, time.Now(), limit)
	if e != nil {
		return 0, e
	}
	done := 0
	var failures []error
	for _, id := range ids {
		c, cancel := context.WithTimeout(ctx, OperationTimeout)
		claim, err := s.repo.Claim(c, id)
		if errors.Is(err, ErrUnavailable) {
			cancel()
			continue
		}
		if err != nil {
			failures = append(failures, err)
			cancel()
			continue
		}
		in := claim.Intent()
		if !in.Deadline.After(time.Now()) && in.State != "complete" {
			ready, checkErr := claim.Ready(c)
			checked := checkErr == nil
			if checkErr == nil && !ready {
				store, resolveErr := s.stores.Resolve(in.Backend)
				checkErr = resolveErr
				if checkErr == nil {
					checkErr = store.Delete(c, in.Key)
				}
				if checkErr == nil {
					checkErr = store.Delete(c, in.Key+".part")
				}
				if checkErr == nil {
					err = s.spool.Remove(in.ID)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						checkErr = err
					}
				}
			}
			// Record retry bookkeeping even when storage cleanup fails. If the
			// durable Media check itself failed, leave the claim unchanged.
			if checkErr == nil {
				checkErr = claim.Retry(c, time.Now().Add(time.Hour))
				if checkErr == nil {
					done++
				}
			} else if checked {
				checkErr = errors.Join(checkErr, claim.Retry(c, time.Now().Add(time.Hour)))
			}
			if checkErr != nil {
				failures = append(failures, checkErr)
			}
		}
		_ = claim.Close(c)
		cancel()
	}
	return done, errors.Join(failures...)
}
