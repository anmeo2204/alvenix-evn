package identity

import (
	"context"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang-core/backend/internal/shared/apperror"
)

// AdministrationUser deliberately excludes credentials, sessions and assignments.
type AdministrationUser struct {
	ID                  string    `json:"id"`
	Email               string    `json:"email"`
	Active              bool      `json:"active"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	ManagementProtected bool      `json:"management_protected"`
}
type UserQuery struct {
	Q             string
	Active        *bool
	Page, PerPage int64
}
type UserPagination struct {
	Page       int64 `json:"page"`
	PerPage    int64 `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int64 `json:"total_pages"`
}
type UserPage struct {
	Items      []AdministrationUser `json:"items"`
	Pagination UserPagination       `json:"pagination"`
}
type UserPatch struct {
	Email  *string
	Active *bool
}
type UserMutation struct {
	Email        *string
	Active       *bool
	PasswordHash *string
	Revoke       bool
}
type AdministrationTx interface {
	User(context.Context, string) (AdministrationUser, error)
	Insert(context.Context, string, string) (AdministrationUser, error)
	Update(context.Context, string, UserMutation) (AdministrationUser, error)
}
type AdministrationRepository interface {
	ListUsers(context.Context, UserQuery) (UserPage, error)
	AdministrationUser(context.Context, string) (AdministrationUser, error)
	InAdministrationTx(context.Context, string, []string, func(AdministrationTx) error) error
}
type AdministrationService struct {
	repo      AdministrationRepository
	hashSlots chan struct{}
}

func NewAdministrationService(repo AdministrationRepository) *AdministrationService {
	return &AdministrationService{repo: repo, hashSlots: make(chan struct{}, 4)}
}

var administrationUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func AdministrationID(id string) (string, error) {
	if !administrationUUID.MatchString(id) {
		return "", administrationInvalid("id", "uuid")
	}
	return strings.ToLower(id), nil
}
func administrationInvalid(field, code string) *apperror.Error {
	e := apperror.New(apperror.Validation, "", nil)
	e.Fields = []apperror.FieldError{{Field: field, Code: code}}
	return e
}
func ParseUserQuery(values url.Values) (UserQuery, error) {
	q := UserQuery{Q: strings.TrimSpace(values.Get("q")), Page: 1, PerPage: 20}
	for key, vs := range values {
		if len(vs) != 1 {
			return q, administrationInvalid(key, "format")
		}
		switch key {
		case "q", "active", "page", "per_page":
		default:
			return q, administrationInvalid("query", "unknown")
		}
	}
	for _, f := range []struct {
		name string
		dst  *int64
		max  int64
	}{{"page", &q.Page, math.MaxInt64}, {"per_page", &q.PerPage, 100}} {
		if raw, ok := values[f.name]; ok {
			if raw[0] == "" {
				return q, administrationInvalid(f.name, "range")
			}
			for _, c := range raw[0] {
				if c < '0' || c > '9' {
					return q, administrationInvalid(f.name, "range")
				}
			}
			n, err := strconv.ParseInt(raw[0], 10, 64)
			if err != nil || n < 1 || n > f.max {
				return q, administrationInvalid(f.name, "range")
			}
			*f.dst = n
		}
	}
	if raw, ok := values["active"]; ok {
		if raw[0] != "true" && raw[0] != "false" {
			return q, administrationInvalid("active", "boolean")
		}
		v := raw[0] == "true"
		q.Active = &v
	}
	return q, nil
}
func administrationError(err error) error {
	if err == nil {
		return nil
	}
	var app *apperror.Error
	if errors.As(err, &app) {
		return app
	}
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, "User not found", nil)
	}
	if errors.Is(err, ErrEmailExists) {
		return apperror.New(apperror.Conflict, "Email already exists", nil)
	}
	return internal(err)
}
func (s *AdministrationService) List(ctx context.Context, q UserQuery) (UserPage, error) {
	out, err := s.repo.ListUsers(ctx, q)
	return out, administrationError(err)
}
func (s *AdministrationService) Detail(ctx context.Context, id string) (AdministrationUser, error) {
	id, err := AdministrationID(id)
	if err != nil {
		return AdministrationUser{}, err
	}
	u, err := s.repo.AdministrationUser(ctx, id)
	return u, administrationError(err)
}
func (s *AdministrationService) hash(ctx context.Context, password string) (string, error) {
	if !ValidPassword(password) {
		return "", administrationInvalid("password", "length")
	}
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return "", internal(ctx.Err())
	}
	defer func() { <-s.hashSlots }()
	h, err := HashPassword(password)
	return h, administrationError(err)
}
func (s *AdministrationService) Create(ctx context.Context, email, password string) (AdministrationUser, error) {
	email = NormalizeEmail(email)
	if !validEmail(email) {
		return AdministrationUser{}, administrationInvalid("email", "email")
	}
	h, err := s.hash(ctx, password)
	if err != nil {
		return AdministrationUser{}, err
	}
	var out AdministrationUser
	err = s.repo.InAdministrationTx(ctx, "", []string{"users.manage"}, func(tx AdministrationTx) error { var e error; out, e = tx.Insert(ctx, email, h); return e })
	return out, administrationError(err)
}
func (s *AdministrationService) Patch(ctx context.Context, id string, in UserPatch) (AdministrationUser, error) {
	id, err := AdministrationID(id)
	if err != nil {
		return AdministrationUser{}, err
	}
	if in.Email == nil && in.Active == nil {
		return AdministrationUser{}, administrationInvalid("body", "required")
	}
	perms := []string{}
	if in.Email != nil {
		email := NormalizeEmail(*in.Email)
		if !validEmail(email) {
			return AdministrationUser{}, administrationInvalid("email", "email")
		}
		in.Email = &email
		perms = append(perms, "users.credentials.manage")
	}
	if in.Active != nil {
		perms = append(perms, "users.manage")
	}
	return s.mutate(ctx, id, perms, UserMutation{Email: in.Email, Active: in.Active}, false)
}
func (s *AdministrationService) Password(ctx context.Context, id, password string) error {
	id, err := AdministrationID(id)
	if err != nil {
		return err
	}
	h, err := s.hash(ctx, password)
	if err != nil {
		return err
	}
	_, err = s.mutate(ctx, id, []string{"users.credentials.manage"}, UserMutation{PasswordHash: &h}, false)
	return err
}
func (s *AdministrationService) Revoke(ctx context.Context, id string) error {
	id, err := AdministrationID(id)
	if err != nil {
		return err
	}
	_, err = s.mutate(ctx, id, []string{"users.credentials.manage"}, UserMutation{Revoke: true}, true)
	return err
}
func (s *AdministrationService) mutate(ctx context.Context, id string, permissions []string, in UserMutation, allowSelf bool) (AdministrationUser, error) {
	var out AdministrationUser
	err := s.repo.InAdministrationTx(ctx, id, permissions, func(tx AdministrationTx) error {
		p, ok := PrincipalFromContext(ctx)
		if !ok {
			return unauthorized()
		}
		if p.User.ID == id && !allowSelf {
			return apperror.New(apperror.Forbidden, "You cannot change your own account", nil)
		}
		u, err := tx.User(ctx, id)
		if err != nil {
			return err
		}
		if u.ManagementProtected {
			return apperror.New(apperror.Forbidden, "Developer accounts cannot be managed", nil)
		}
		out, err = tx.Update(ctx, id, in)
		return err
	})
	return out, administrationError(err)
}
