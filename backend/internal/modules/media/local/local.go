// Package local implements private, root-confined create-only originals.
package local

import (
	"context"
	"errors"
	"io"
	"os"
	"regexp"
)

var keyPattern = regexp.MustCompile(`^[a-f0-9-]{36}(\.part)?$`)

type Store struct{ root *os.Root }

func New(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	if e := os.Chmod(dir, 0700); e != nil {
		return nil, e
	}
	r, e := os.OpenRoot(dir)
	if e != nil {
		return nil, e
	}
	return &Store{r}, nil
}
func (s *Store) Close() error { return s.root.Close() }
func valid(key string) error {
	if !keyPattern.MatchString(key) {
		return errors.New("invalid storage key")
	}
	return nil
}

type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func (s *Store) PutCreate(ctx context.Context, key string, r io.Reader, size int64) error {
	if e := valid(key); e != nil {
		return e
	}
	if size < 1 {
		return errors.New("invalid size")
	}
	f, e := s.root.OpenFile(key+".part", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	defer s.root.Remove(key + ".part")
	n, e := io.Copy(f, io.LimitReader(reader{ctx, r}, size+1))
	if e != nil {
		return e
	}
	if n != size {
		return errors.New("size mismatch")
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	// Hard-link publication is atomic and fails if the original already exists.
	if e = s.root.Link(key+".part", key); e != nil {
		return e
	}
	if e = s.root.Remove(key + ".part"); e != nil {
		return e
	}
	dir, e := s.root.Open(".")
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func (s *Store) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := valid(key); e != nil {
		return nil, e
	}
	return s.root.Open(key)
}
func (s *Store) Exists(ctx context.Context, key string) (bool, error) {
	if e := ctx.Err(); e != nil {
		return false, e
	}
	if e := valid(key); e != nil {
		return false, e
	}
	_, e := s.root.Stat(key)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	return e == nil, e
}
func (s *Store) Delete(ctx context.Context, key string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := valid(key); e != nil {
		return e
	}
	e := s.root.Remove(key)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
