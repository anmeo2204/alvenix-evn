package calendar

import (
	"context"
	"errors"
	"time"
)

var (
	ErrHolidayExists     = errors.New("calendar holiday exists")
	ErrNotFound          = errors.New("calendar entry not found")
	ErrInvalidTransition = errors.New("invalid calendar month transition")
)

type MonthStatus string

const (
	Draft     MonthStatus = "draft"
	Published MonthStatus = "published"
	Locked    MonthStatus = "locked"
)

type Holiday struct {
	ID         string    `json:"id"`
	Day        time.Time `json:"day"`
	Label      string    `json:"label"`
	LunarLabel *string   `json:"lunar_label"`
	Kind       string    `json:"kind"`
}

// Holiday kinds: a day off (holiday or substitute day), a weekend that is worked instead, or a note only.
const (
	KindOff    = "off"
	KindMakeup = "makeup"
	KindNote   = "note"
)

func validKind(k string) bool { return k == KindOff || k == KindMakeup || k == KindNote }

// Workday reports whether d is worked, given the kind of calendar entry on that day ("" when none).
func Workday(d time.Time, kind string) bool {
	switch kind {
	case KindOff:
		return false
	case KindMakeup:
		return true
	}
	return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
}

type Month struct {
	Year        int         `json:"year"`
	Month       int         `json:"month"`
	NormDays    int         `json:"norm_days"`
	Status      MonthStatus `json:"status"`
	PublishedBy *string     `json:"published_by"`
	PublishedAt *time.Time  `json:"published_at"`
}
type Repository interface {
	CreateHoliday(context.Context, Holiday) (Holiday, error)
	UpdateHoliday(context.Context, Holiday) (Holiday, error)
	DeleteHoliday(context.Context, string) error
	ListHolidays(context.Context, time.Time, time.Time) ([]Holiday, error)
	GetMonth(context.Context, int, int) (Month, error)
	CreateMonth(context.Context, Month) (Month, error)
	SetMonth(context.Context, Month) error
	Transition(context.Context, int, int, Month) error
	DayKind(context.Context, time.Time) (string, error)
	Holidays(context.Context, int, int) ([]Holiday, error)
}
