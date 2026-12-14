package domain

import "errors"

var (
	ErrInvalidName       = errors.New("invalid name")
	ErrInvalidEmail      = errors.New("invalid email")
	ErrInvalidDate       = errors.New("invalid date")
	ErrInvalidDuration   = errors.New("duration must be positive")
	ErrInvalidRecurrence = errors.New("invalid recurrence")
	ErrInvalidStrategy   = errors.New("invalid prediction strategy")
	ErrInvalidColor      = errors.New("invalid color: expected #rrggbb")
	ErrInvalidRole       = errors.New("invalid role")
	ErrUnauthenticated   = errors.New("authentication required")
	ErrForbidden         = errors.New("forbidden")
	ErrNotFound          = errors.New("not found")
	ErrPendingEvent      = errors.New("event is waiting for confirmation: confirm it instead")
	ErrAllDayLocked      = errors.New("cannot switch between all-day and timed once occurrences are confirmed")
	ErrNotPending        = errors.New("event is not waiting for confirmation")
)
