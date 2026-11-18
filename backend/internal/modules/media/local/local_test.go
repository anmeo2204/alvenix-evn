package local

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "00000000-0000-4000-8000-000000000001"

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("reader failed") }
func TestPrivateCreateOnlyAndFailure(t *testing.T) {
	dir := t.TempDir()
	s, e := New(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	if e = s.PutCreate(ctx, testKey, strings.NewReader("original"), 8); e != nil {
		t.Fatal(e)
	}
	if e = s.PutCreate(ctx, testKey, strings.NewReader("replace"), 7); e == nil {
		t.Fatal("overwrote existing object")
	}
	f, e := s.Open(ctx, testKey)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "original" {
		t.Fatal("changed original")
	}
	stat, e := os.Stat(filepath.Join(dir, testKey))
	if e != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("nonprivate original")
	}
	other := "00000000-0000-4000-8000-000000000002"
	for _, r := range []io.Reader{failing{}, strings.NewReader("short"), strings.NewReader(strings.Repeat("x", 100))} {
		if e = s.PutCreate(ctx, other, r, 8); e == nil {
			t.Fatal("accepted partial or oversized source")
		}
		exists, _ := s.Exists(ctx, other)
		stage, _ := s.Exists(ctx, other+".part")
		if exists || stage {
			t.Fatal("failed write published")
		}
	}
	if _, e = s.Open(ctx, "../escape"); e == nil {
		t.Fatal("path escape")
	}
	if e = s.Delete(ctx, "../escape"); e == nil {
		t.Fatal("delete escape")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	_ = os.WriteFile(outside, []byte("secret"), 0600)
	_ = os.Symlink(outside, filepath.Join(dir, other))
	if _, e = s.Open(ctx, other); e == nil {
		t.Fatal("symlink escaped root")
	}
	if e = s.Delete(ctx, testKey); e != nil {
		t.Fatal(e)
	}
	if e = s.Delete(ctx, testKey); e != nil {
		t.Fatal(e)
	}
}
func TestCancelledPut(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = s.PutCreate(ctx, testKey, strings.NewReader("hello"), 5); e == nil {
		t.Fatal("ignored cancellation")
	}
}
