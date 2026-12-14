// Package in declares the use cases the application offers to its drivers (HTTP, CLI...).
// Every method takes the acting user's ID and enforces authorization.
package in

import (
	"context"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
)

type Member struct {
	UserID, Name, Email string
	Role                domain.Role
}

type CalendarView struct {
	ID      string
	Name    string
	Role    domain.Role // the actor's role
	Color   string      // the actor's own color for this calendar, "" if never chosen
	Members []Member
}

// CalendarEvent is a stored event, or a projected one (no ID yet, SeriesID set)
// that only exists as a prediction.
type CalendarEvent struct {
	domain.Event
	Projected bool
}

type SeriesInput struct {
	Title      string
	Start      time.Time
	Duration   time.Duration
	AllDay     bool // whole-day occurrences instead of a specific hour
	Recurrence domain.Recurrence
	Strategy   domain.Strategy // default EMA
	Alpha      float64         // default 0.3
}

// Patches: nil fields are left unchanged.
type EventPatch struct {
	Title    *string
	Start    *time.Time
	Duration *time.Duration
	AllDay   *bool // ignored for events of a periodic series (they follow the series)
}

type SeriesPatch struct {
	Title      *string
	Duration   *time.Duration
	AllDay     *bool
	Recurrence *domain.Recurrence
	Strategy   *domain.Strategy
	Alpha      *float64
}

type CalendarService interface {
	// Authenticate validates an access token and returns its user. The account
	// (with a personal calendar) is created the first time a new identity shows up.
	Authenticate(ctx context.Context, token string) (*domain.User, error)

	// Calendars and sharing
	CreateCalendar(actor, name string) (*CalendarView, error)
	ListCalendars(actor string) ([]CalendarView, error)
	ShareCalendar(actor, calendarID, email string, role domain.Role) (*CalendarView, error)
	UnshareCalendar(actor, calendarID, userID string) error
	// SetCalendarColor stores the actor's personal color for a calendar they can see ("" resets it).
	SetCalendarColor(actor, calendarID, color string) (*CalendarView, error)

	// Events
	CreateEvent(actor, calendarID, title string, start time.Time, d time.Duration, allDay bool) (*domain.Event, error)
	ListEvents(actor, calendarID string, from, to time.Time) ([]CalendarEvent, error)
	UpdateEvent(actor, eventID string, p EventPatch) (*domain.Event, error)
	DeleteEvent(actor, eventID string) error

	// Periodic events
	CreateSeries(actor, calendarID string, in SeriesInput) (*domain.Series, error)
	ListSeries(actor, calendarID string) ([]*domain.Series, error)
	UpdateSeries(actor, seriesID string, p SeriesPatch) (*domain.Series, error)
	DeleteSeries(actor, seriesID string) error
	// ConfirmEvent validates a "to be confirmed" occurrence; zero start/duration
	// means "as planned". It returns the confirmed event and the newly computed next one.
	ConfirmEvent(actor, eventID string, start time.Time, d time.Duration) (confirmed, next *domain.Event, err error)
	SeriesStats(actor, seriesID string) (*domain.Stats, error)
}
