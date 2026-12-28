package staff

import (
	"context"
	"errors"
	"testing"
)

func TestTesterServiceEdgeCases(t *testing.T) {
	t.Run("rejects whitespace-only fields after trim", func(t *testing.T) {
		_, err := NewService(&memoryRepository{}).Create(context.Background(), CreateInput{
			HRCode: " \t", FullName: "\n", ShortName: "  ",
		})
		if err == nil {
			t.Fatal("expected validation error")
		}
	})

	t.Run("trims update values and rejects empty short name", func(t *testing.T) {
		repo := &memoryRepository{rows: []Employee{{ID: "x"}}}
		s := NewService(repo)
		name := "  New Name  "
		if _, err := s.Update(context.Background(), " x ", UpdateInput{FullName: &name}); err != nil {
			t.Fatal(err)
		}
		if got := repo.rows[0].FullName; got != "New Name" {
			t.Fatalf("full_name=%q", got)
		}
		short := " \t "
		if _, err := s.Update(context.Background(), "x", UpdateInput{ShortName: &short}); err == nil {
			t.Fatal("expected validation error for blank short_name")
		}
	})

	t.Run("rejects update and deactivate for missing employee", func(t *testing.T) {
		s := NewService(&memoryRepository{})
		name := "Name"
		_, err := s.Update(context.Background(), "missing", UpdateInput{FullName: &name})
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("Update error=%v, want ErrNotFound", err)
		}
		if err := s.Deactivate(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Deactivate error=%v, want ErrNotFound", err)
		}
	})

	t.Run("accepts last allowed page and rejects page beyond limit", func(t *testing.T) {
		s := NewService(&memoryRepository{})
		if _, err := s.List(context.Background(), ListParams{Page: MaxPage, PerPage: MaxPerPage}); err != nil {
			t.Fatalf("last allowed page: %v", err)
		}
		if _, err := s.List(context.Background(), ListParams{Page: MaxPage + 1, PerPage: MaxPerPage}); err == nil {
			t.Fatal("expected validation error beyond max page")
		}
	})

	t.Run("deactivate twice stays successful", func(t *testing.T) {
		repo := &memoryRepository{rows: []Employee{{ID: "x", Active: true}}}
		s := NewService(repo)
		if err := s.Deactivate(context.Background(), "x"); err != nil {
			t.Fatal(err)
		}
		if err := s.Deactivate(context.Background(), "x"); err != nil {
			t.Fatalf("second Deactivate: %v", err)
		}
		if repo.rows[0].Active {
			t.Fatal("employee remained active")
		}
	})
}
