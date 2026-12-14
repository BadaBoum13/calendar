package domain

import (
	"strings"
	"time"
)

type Status string

const (
	StatusConfirmed     Status = "confirmed"
	StatusToBeConfirmed Status = "to_be_confirmed"
)

type Event struct {
	ID         string
	CalendarID string
	Title      string
	Start      time.Time
	Duration   time.Duration
	Status     Status
	SeriesID   string // empty for a simple event
	// AllDay events are anchored on a date (00:00 UTC) and last a whole number of days.
	AllDay bool
}

func NewEvent(calendarID, title string, start time.Time, duration time.Duration, allDay bool) (*Event, error) {
	e := &Event{ID: NewID(), CalendarID: calendarID, Title: strings.TrimSpace(title), Start: start, Duration: duration, Status: StatusConfirmed, AllDay: allDay}
	e.Normalize()
	return e, e.Validate()
}

// Normalize snaps an all-day event to whole days.
func (e *Event) Normalize() {
	if e.AllDay {
		p := SnapAllDay(Planned{e.Start, e.Duration})
		e.Start, e.Duration = p.Start, p.Duration
	}
}

func (e *Event) Validate() error {
	if e.Title == "" {
		return ErrInvalidName
	}
	if e.Start.IsZero() {
		return ErrInvalidDate
	}
	if e.Duration <= 0 {
		return ErrInvalidDuration
	}
	return nil
}

func (e *Event) End() time.Time { return e.Start.Add(e.Duration) }

// Overlaps reports whether the event intersects [from, to).
func (e *Event) Overlaps(from, to time.Time) bool {
	return e.Start.Before(to) && e.End().After(from)
}
