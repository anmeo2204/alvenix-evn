// Package roster owns shift assignment rules without depending on staff or calendar.
package roster

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound          = errors.New("roster record not found")
	ErrSlotTaken         = errors.New("roster slot taken")
	ErrMonthNotEditable  = errors.New("roster month not editable")
	ErrEmployeeInactive  = errors.New("roster employee inactive")
	ErrOffDay            = errors.New("roster employee off day")
	ErrShiftNotAllowed   = errors.New("roster shift not allowed")
	ErrHCNotWorkday      = fmt.Errorf("%w: HC on a non-workday", ErrShiftNotAllowed)
	ErrSwapPendingExists = errors.New("roster swap already pending")
	ErrSwapNotPending    = errors.New("roster swap is not pending")
	ErrSwapRequester     = errors.New("roster swap requester mismatch")
	ErrSwapSelfApprove   = errors.New("roster swap requester cannot approve")
	ErrSwapViolations    = errors.New("roster swap introduces violations")
	ErrSwapStale         = errors.New("ca đã thay đổi")
	ErrEmployeeBusy      = errors.New("roster employee already assigned on date")
	ErrHasSwaps          = errors.New("roster month has swap requests")
)

type ShiftType struct {
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	StartTime     *time.Time `json:"start_time"`
	EndTime       *time.Time `json:"end_time"`
	CompHours     float64    `json:"comp_hours"`
	CountsAsShift bool       `json:"counts_as_shift"`
}
type Assignment struct {
	ID         string    `json:"id"`
	EmployeeID string    `json:"employee_id"`
	ShiftCode  string    `json:"shift_code"`
	Date       time.Time `json:"date"`
}
type OffDay struct {
	ID         string    `json:"id"`
	EmployeeID string    `json:"employee_id"`
	Kind       string    `json:"kind"`
	Note       string    `json:"note"`
	Date       time.Time `json:"date"`
}
type Swap struct {
	ID             string     `json:"id"`
	AssignmentID   string     `json:"assignment_id"`
	ToEmployeeID   string     `json:"to_employee_id"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"`
	RequestedBy    string     `json:"requested_by"`
	DecidedBy      *string    `json:"decided_by"`
	DecidedAt      *time.Time `json:"decided_at"`
	CreatedAt      time.Time  `json:"created_at"`
	FromEmployeeID string     `json:"from_employee_id"`
	WorkDate       time.Time  `json:"work_date"`
	ShiftCode      string     `json:"shift_code"`
}
type Violation struct {
	Code       string    `json:"code"`
	Date       time.Time `json:"date"`
	EmployeeID string    `json:"employee_id"`
	Message    string    `json:"message"`
}
type SwapViolationError struct{ Violations []Violation }

func (e *SwapViolationError) Error() string {
	msg := "đổi ca tạo vi phạm mới:"
	for _, v := range e.Violations {
		msg += " " + v.Code + " " + v.Date.Format("2006-01-02") + " " + v.EmployeeID + ";"
	}
	return msg
}
func (e *SwapViolationError) Unwrap() error { return ErrSwapViolations }

type Employee struct{ ID, ShortName string }
type StaffDirectory interface {
	ActiveOn(context.Context, time.Time) ([]Employee, error)
	ByID(context.Context, string, time.Time) (Employee, error)
}
type CalendarProvider interface {
	MonthStatus(context.Context, int, int) (string, error)
	IsWorkday(context.Context, time.Time) (bool, error)
	NormDays(context.Context, int, int) (int, error)
}
type Repository interface {
	Month(context.Context, int, int) ([]Assignment, []OffDay, []ShiftType, error)
	SetAssignment(context.Context, Assignment) error
	ClearAssignment(context.Context, time.Time, string) error
	AddOffDay(context.Context, OffDay) error
	RemoveOffDay(context.Context, time.Time, string) error
}
type AssignmentLister interface {
	ListAssignments(context.Context, time.Time, time.Time) ([]Assignment, error)
}
type SwapRepository interface {
	AssignmentByID(context.Context, string) (Assignment, error)
	SwapByID(context.Context, string) (Swap, error)
	CreateSwap(context.Context, Swap) (Swap, error)
	ListSwaps(context.Context, int, int, string) ([]Swap, error)
	HasPendingSwap(context.Context, string) (bool, error)
	ApplySwap(context.Context, string, string) error
	DecideSwap(context.Context, string, string, string) error
}
