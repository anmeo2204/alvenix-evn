// Package apperror defines application failures without transport dependencies.
package apperror

type Kind string

const (
	Validation   Kind = "validation"
	Unauthorized Kind = "unauthorized"
	Forbidden    Kind = "forbidden"
	NotFound     Kind = "not_found"
	Conflict     Kind = "conflict"
	Internal     Kind = "internal"
	RateLimited  Kind = "rate_limited"
)

type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

type Error struct {
	Kind Kind
	// PublicMessage must be safe for clients. Internal errors always ignore it.
	PublicMessage string
	Fields        []FieldError
	Cause         error
}

func New(kind Kind, publicMessage string, cause error) *Error {
	return &Error{Kind: kind, PublicMessage: publicMessage, Cause: cause}
}

// Error deliberately excludes the cause and public message to avoid accidental leaks.
func (e *Error) Error() string { return string(e.Kind) }
func (e *Error) Unwrap() error { return e.Cause }
