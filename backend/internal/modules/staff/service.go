package staff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang-core/backend/internal/shared/apperror"
)

const (
	MaxPage        = 10_000_000
	DefaultPerPage = 20
	MaxPerPage     = 100
)

func (s *Service) Create(ctx context.Context, in CreateInput) (Employee, error) {
	in.HRCode, in.FullName, in.ShortName = strings.TrimSpace(in.HRCode), strings.TrimSpace(in.FullName), strings.TrimSpace(in.ShortName)
	if err := validate(in.HRCode, in.FullName, in.ShortName); err != nil {
		return Employee{}, err
	}
	e, err := s.repo.Create(ctx, Employee{HRCode: in.HRCode, FullName: in.FullName, ShortName: in.ShortName, Active: true, UserID: in.UserID})
	return e, translate("create staff employee", err)
}
func (s *Service) Get(ctx context.Context, id string) (Employee, error) {
	e, err := s.repo.ByID(ctx, strings.ToLower(strings.TrimSpace(id)))
	return e, translate("get staff employee", err)
}
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Employee, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if in.HRCode == nil && in.FullName == nil && in.ShortName == nil && in.UserID == nil {
		return Employee{}, invalid([]apperror.FieldError{{Field: "employee", Code: "required"}})
	}
	var fields []apperror.FieldError
	if in.HRCode != nil {
		*in.HRCode = strings.TrimSpace(*in.HRCode)
		if *in.HRCode == "" {
			fields = append(fields, apperror.FieldError{Field: "hr_code", Code: "required"})
		}
	}
	if in.FullName != nil {
		*in.FullName = strings.TrimSpace(*in.FullName)
		if *in.FullName == "" {
			fields = append(fields, apperror.FieldError{Field: "full_name", Code: "required"})
		}
	}
	if in.ShortName != nil {
		*in.ShortName = strings.TrimSpace(*in.ShortName)
		if *in.ShortName == "" {
			fields = append(fields, apperror.FieldError{Field: "short_name", Code: "required"})
		}
	}
	if len(fields) > 0 {
		return Employee{}, invalid(fields)
	}
	e, err := s.repo.Update(ctx, id, in)
	return e, translate("update staff employee", err)
}

func (s *Service) List(ctx context.Context, p ListParams) (ListResult, error) {
	if p.Page == 0 {
		p.Page = 1
	}
	if p.PerPage == 0 {
		p.PerPage = DefaultPerPage
	}
	var fields []apperror.FieldError
	if p.Page < 1 {
		fields = append(fields, apperror.FieldError{Field: "page", Code: "min"})
	} else if p.Page > MaxPage {
		fields = append(fields, apperror.FieldError{Field: "page", Code: "max"})
	}
	if p.PerPage < 1 {
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "min"})
	} else if p.PerPage > MaxPerPage {
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "max"})
	}
	if len(fields) > 0 {
		return ListResult{}, invalid(fields)
	}
	p.Q = strings.TrimSpace(p.Q)
	r, err := s.repo.List(ctx, p)
	if err != nil {
		return ListResult{}, translate("list staff employees", err)
	}
	if r.Items == nil {
		r.Items = []Employee{}
	}
	r.Page = p.Page
	r.PerPage = p.PerPage
	r.TotalPages = (r.Total + p.PerPage - 1) / p.PerPage
	return r, nil
}
func (s *Service) Deactivate(ctx context.Context, id string) error {
	return translate("deactivate staff employee", s.repo.Deactivate(ctx, strings.ToLower(strings.TrimSpace(id))))
}
func (s *Service) ListActive(ctx context.Context) ([]Employee, error) {
	e, err := s.repo.ListActive(ctx)
	return e, translate("list active staff employees", err)
}

// All lists every employee, active or not, for reports on past months.
func (s *Service) All(ctx context.Context) ([]Employee, error) {
	var out []Employee
	for page := 1; ; page++ {
		r, err := s.List(ctx, ListParams{Page: page, PerPage: MaxPerPage})
		if err != nil {
			return nil, err
		}
		out = append(out, r.Items...)
		if page >= r.TotalPages {
			return out, nil
		}
	}
}
func (s *Service) ByShortNames(ctx context.Context, names []string) ([]Employee, error) {
	e, err := s.repo.ByShortNames(ctx, names)
	return e, translate("find staff employees by short names", err)
}
func validate(hr, full, short string) error {
	var f []apperror.FieldError
	for _, v := range []struct{ name, value string }{{"hr_code", hr}, {"full_name", full}, {"short_name", short}} {
		if strings.TrimSpace(v.value) == "" {
			f = append(f, apperror.FieldError{Field: v.name, Code: "required"})
		} else if !utf8.ValidString(v.value) {
			f = append(f, apperror.FieldError{Field: v.name, Code: "format"})
		}
	}
	if len(f) > 0 {
		return invalid(f)
	}
	return nil
}
func invalid(f []apperror.FieldError) *apperror.Error {
	e := apperror.New(apperror.Validation, "", nil)
	e.Fields = f
	return e
}
func translate(op string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrNotFound):
		return apperror.New(apperror.NotFound, "Staff employee not found", err)
	case errors.Is(err, ErrHRCodeExists), errors.Is(err, ErrShortNameExists):
		return apperror.New(apperror.Conflict, "Staff employee identifier already exists", err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", op, err))
	}
}
