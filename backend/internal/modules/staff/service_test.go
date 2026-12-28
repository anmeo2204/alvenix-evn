package staff

import (
	"context"
	"errors"
	"testing"
)

type memoryRepository struct {
	rows []Employee
	fail error
}

func (r *memoryRepository) Create(_ context.Context, e Employee) (Employee, error) {
	if r.fail != nil {
		return Employee{}, r.fail
	}
	for _, v := range r.rows {
		if v.HRCode == e.HRCode {
			return Employee{}, ErrHRCodeExists
		}
		if v.ShortName == e.ShortName {
			return Employee{}, ErrShortNameExists
		}
	}
	e.ID = "id"
	r.rows = append(r.rows, e)
	return e, nil
}
func (r *memoryRepository) ByID(_ context.Context, id string) (Employee, error) {
	for _, e := range r.rows {
		if e.ID == id {
			return e, nil
		}
	}
	return Employee{}, ErrNotFound
}
func (r *memoryRepository) Update(_ context.Context, id string, p UpdateInput) (Employee, error) {
	for i, e := range r.rows {
		if e.ID == id {
			if p.HRCode != nil {
				e.HRCode = *p.HRCode
			}
			if p.FullName != nil {
				e.FullName = *p.FullName
			}
			if p.ShortName != nil {
				e.ShortName = *p.ShortName
			}
			r.rows[i] = e
			return e, nil
		}
	}
	return Employee{}, ErrNotFound
}
func (r *memoryRepository) List(context.Context, ListParams) (ListResult, error) {
	return ListResult{Items: r.rows, Total: len(r.rows)}, nil
}
func (r *memoryRepository) Deactivate(_ context.Context, id string) error {
	for i := range r.rows {
		if r.rows[i].ID == id {
			r.rows[i].Active = false
			return nil
		}
	}
	return ErrNotFound
}
func (r *memoryRepository) ListActive(context.Context) ([]Employee, error) {
	return r.rows, nil
}
func (r *memoryRepository) ByShortNames(context.Context, []string) ([]Employee, error) {
	return r.rows, nil
}
func TestCreateValidatesAndTrims(t *testing.T) {
	repo := &memoryRepository{}
	s := NewService(repo)
	e, err := s.Create(context.Background(), CreateInput{HRCode: " H1 ", FullName: " A ", ShortName: " aa "})
	if err != nil || e.HRCode != "H1" || e.FullName != "A" || e.ShortName != "aa" {
		t.Fatalf("employee=%+v err=%v", e, err)
	}
}
func TestCreateRejectsInvalidAndTranslatesDuplicates(t *testing.T) {
	s := NewService(&memoryRepository{})
	if _, err := s.Create(context.Background(), CreateInput{}); err == nil {
		t.Fatal("expected validation")
	}
	repo := &memoryRepository{fail: ErrHRCodeExists}
	if _, err := NewService(repo).Create(context.Background(), CreateInput{HRCode: "1", FullName: "A", ShortName: "a"}); !errors.Is(err, ErrHRCodeExists) {
		t.Fatalf("got %v", err)
	}
}
func TestDeactivateSetsInactive(t *testing.T) {
	repo := &memoryRepository{rows: []Employee{{ID: "x", Active: true}}}
	if err := NewService(repo).Deactivate(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	if repo.rows[0].Active {
		t.Fatalf("row=%+v", repo.rows[0])
	}
}
