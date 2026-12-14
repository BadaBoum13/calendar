// Package app implements the use cases (ports/in) on top of the repositories (ports/out).
package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

const maxProjectedItems = 500

type Service struct {
	users     out.UserRepository
	calendars out.CalendarRepository
	events    out.EventRepository
	series    out.SeriesRepository
	verifier  out.TokenVerifier
	identity  out.IdentityProvider

	mu          sync.Mutex // serializes writes: use cases are read-modify-write on several aggregates
	provisionMu sync.Mutex // serializes writes: use cases are read-modify-write on several aggregates
}

var _ in.CalendarService = (*Service)(nil)

func NewService(u out.UserRepository, c out.CalendarRepository, e out.EventRepository,
	s out.SeriesRepository, v out.TokenVerifier, idp out.IdentityProvider) *Service {
	return &Service{users: u, calendars: c, events: e, series: s, verifier: v, identity: idp}
}

// ---- accounts ----

func (s *Service) Authenticate(ctx context.Context, token string) (*domain.User, error) {
	subject, err := s.verifier.Verify(ctx, token)
	if err != nil {
		return nil, domain.ErrUnauthenticated
	}
	u, err := s.users.FindBySubject(subject)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	return s.provision(ctx, subject, token)
}

// provision creates the local account of a new identity, with a personal calendar.
func (s *Service) provision(ctx context.Context, subject, token string) (*domain.User, error) {
	s.provisionMu.Lock() // one at a time, so concurrent first requests don't create duplicates
	defer s.provisionMu.Unlock()
	if u, err := s.users.FindBySubject(subject); err == nil {
		return u, nil
	}
	p, err := s.identity.Profile(ctx, token)
	if err != nil {
		return nil, err
	}
	u, err := domain.NewUser(subject, p.Email, p.EmailVerified, p.Name)
	if err != nil {
		return nil, err
	}
	if err := s.users.Save(u); err != nil {
		return nil, err
	}
	cal, err := domain.NewCalendar(u.Name+"'s calendar", u.ID)
	if err != nil {
		return nil, err
	}
	return u, s.calendars.Save(cal)
}

// ---- calendars ----

// calendar loads a calendar the actor may access. Calendars the actor cannot see
// are reported as not found so their existence is not leaked.
func (s *Service) calendar(actor, id string, write bool) (*domain.Calendar, error) {
	c, err := s.calendars.FindByID(id)
	if err != nil {
		return nil, err
	}
	if !c.CanView(actor) {
		return nil, domain.ErrNotFound
	}
	if write && !c.CanEdit(actor) {
		return nil, domain.ErrForbidden
	}
	return c, nil
}

func (s *Service) view(actor string, c *domain.Calendar) (*in.CalendarView, error) {
	v := &in.CalendarView{ID: c.ID, Name: c.Name, Role: c.Members[actor], Color: c.Colors[actor]}
	for uid, role := range c.Members {
		u, err := s.users.FindByID(uid)
		if err != nil {
			return nil, err
		}
		v.Members = append(v.Members, in.Member{UserID: uid, Name: u.Name, Email: u.Email, Role: role})
	}
	// owner first, then by name, for a stable display
	sortMembers(v.Members)
	return v, nil
}

func (s *Service) CreateCalendar(actor, name string) (*in.CalendarView, error) {
	c, err := domain.NewCalendar(name, actor)
	if err != nil {
		return nil, err
	}
	if err := s.calendars.Save(c); err != nil {
		return nil, err
	}
	return s.view(actor, c)
}

func (s *Service) ListCalendars(actor string) ([]in.CalendarView, error) {
	cals, err := s.calendars.ListForUser(actor)
	if err != nil {
		return nil, err
	}
	out := make([]in.CalendarView, 0, len(cals))
	for _, c := range cals {
		v, err := s.view(actor, c)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

func (s *Service) ShareCalendar(actor, calendarID, email string, role domain.Role) (*in.CalendarView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.calendar(actor, calendarID, false)
	if err != nil {
		return nil, err
	}
	if !c.IsOwner(actor) {
		return nil, domain.ErrForbidden
	}
	target, err := s.users.FindByEmail(strings.TrimSpace(email))
	if err != nil {
		return nil, err
	}
	if !target.EmailVerified {
		return nil, domain.ErrNotFound // never hand a calendar to an unverified address
	}
	if err := c.Share(target.ID, role); err != nil {
		return nil, err
	}
	if err := s.calendars.Save(c); err != nil {
		return nil, err
	}
	return s.view(actor, c)
}

func (s *Service) SetCalendarColor(actor, calendarID, color string) (*in.CalendarView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.calendar(actor, calendarID, false) // any member may color a calendar for themselves
	if err != nil {
		return nil, err
	}
	if err := c.SetColor(actor, color); err != nil {
		return nil, err
	}
	if err := s.calendars.Save(c); err != nil {
		return nil, err
	}
	return s.view(actor, c)
}

func (s *Service) UnshareCalendar(actor, calendarID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.calendar(actor, calendarID, false)
	if err != nil {
		return err
	}
	// the owner can remove anyone; a member can leave
	if !c.IsOwner(actor) && actor != userID {
		return domain.ErrForbidden
	}
	if err := c.Unshare(userID); err != nil {
		return err
	}
	return s.calendars.Save(c)
}

// ---- simple events ----

func (s *Service) CreateEvent(actor, calendarID, title string, start time.Time, d time.Duration, allDay bool) (*domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.calendar(actor, calendarID, true); err != nil {
		return nil, err
	}
	e, err := domain.NewEvent(calendarID, title, start, d, allDay)
	if err != nil {
		return nil, err
	}
	return e, s.events.Save(e)
}

func (s *Service) ListEvents(actor, calendarID string, from, to time.Time) ([]in.CalendarEvent, error) {
	if _, err := s.calendar(actor, calendarID, false); err != nil {
		return nil, err
	}
	if !to.After(from) {
		return nil, domain.ErrInvalidDate
	}
	stored, err := s.events.ListBetween(calendarID, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]in.CalendarEvent, 0, len(stored))
	for _, e := range stored {
		out = append(out, in.CalendarEvent{Event: *e})
	}
	all, err := s.series.ListByCalendar(calendarID)
	if err != nil {
		return nil, err
	}
	for _, sr := range all {
		// the first prediction is the stored pending event; the rest only exist as projections
		for i, p := range sr.ProjectUntil(to, maxProjectedItems) {
			if i == 0 {
				continue
			}
			ev := domain.Event{CalendarID: calendarID, Title: sr.Title, Start: p.Start, Duration: p.Duration,
				Status: domain.StatusToBeConfirmed, SeriesID: sr.ID, AllDay: sr.AllDay}
			if ev.Overlaps(from, to) {
				out = append(out, in.CalendarEvent{Event: ev, Projected: true})
			}
		}
	}
	sortEvents(out)
	return out, nil
}

// eventForWrite loads an event and the calendar it belongs to, checking edit rights.
func (s *Service) eventForWrite(actor, id string) (*domain.Event, error) {
	e, err := s.events.FindByID(id)
	if err != nil {
		return nil, err
	}
	if _, err := s.calendar(actor, e.CalendarID, true); err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Service) UpdateEvent(actor, eventID string, p in.EventPatch) (*domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.eventForWrite(actor, eventID)
	if err != nil {
		return nil, err
	}
	if e.Status == domain.StatusToBeConfirmed {
		return nil, domain.ErrPendingEvent
	}
	if p.Title != nil {
		e.Title = strings.TrimSpace(*p.Title)
	}
	if p.Start != nil {
		e.Start = *p.Start
	}
	if p.Duration != nil {
		e.Duration = *p.Duration
	}
	if p.AllDay != nil && e.SeriesID == "" {
		e.AllDay = *p.AllDay
	}
	e.Normalize()
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if e.SeriesID != "" {
		// reality changed: the series is recalculated from its corrected history
		sr, err := s.series.FindByID(e.SeriesID)
		if err != nil {
			return nil, err
		}
		e.AllDay = sr.AllDay
		e.Normalize()
		if err := sr.UpdateOccurrence(e.ID, domain.Planned{Start: e.Start, Duration: e.Duration}); err != nil {
			return nil, err
		}
		if err := s.saveSeriesAndRefreshPending(sr); err != nil {
			return nil, err
		}
	}
	return e, s.events.Save(e)
}

func (s *Service) DeleteEvent(actor, eventID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.eventForWrite(actor, eventID)
	if err != nil {
		return err
	}
	if e.Status == domain.StatusToBeConfirmed {
		return domain.ErrPendingEvent
	}
	if e.SeriesID != "" {
		sr, err := s.series.FindByID(e.SeriesID)
		if err != nil {
			return err
		}
		if err := sr.RemoveOccurrence(e.ID); err != nil {
			return err
		}
		if err := s.saveSeriesAndRefreshPending(sr); err != nil {
			return err
		}
	}
	return s.events.Delete(e.ID)
}
