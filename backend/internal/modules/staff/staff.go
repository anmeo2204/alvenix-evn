// Package staff owns employee directory types and business rules.
package staff

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("staff employee not found")
	ErrHRCodeExists    = errors.New("staff hr code already exists")
	ErrShortNameExists = errors.New("staff short name already exists")
)

type Employee struct {
	ID        string    `json:"id"`
	HRCode    string    `json:"hr_code"`
	FullName  string    `json:"full_name"`
	ShortName string    `json:"short_name"`
	Active    bool      `json:"active"`
	UserID    *string   `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateInput struct {
	HRCode, FullName, ShortName string
	UserID                      *string
}
type UpdateInput struct {
	HRCode, FullName, ShortName *string
	UserID                      **string
}
type ListParams struct {
	Q             string
	Active        *bool
	Page, PerPage int
}
type ListResult struct {
	Items                            []Employee
	Page, PerPage, Total, TotalPages int
}
type Repository interface {
	Create(context.Context, Employee) (Employee, error)
	ByID(context.Context, string) (Employee, error)
	Update(context.Context, string, UpdateInput) (Employee, error)
	List(context.Context, ListParams) (ListResult, error)
	Deactivate(context.Context, string) error
	ListActive(context.Context) ([]Employee, error)
	ByShortNames(context.Context, []string) ([]Employee, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }
