package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
)

func sortMembers(m []in.Member) {
	rank := func(r domain.Role) int {
		switch r {
		case domain.RoleOwner:
			return 0
		case domain.RoleEditor:
			return 1
		}
		return 2
	}
	slices.SortFunc(m, func(a, b in.Member) int {
		return cmp.Or(cmp.Compare(rank(a.Role), rank(b.Role)), strings.Compare(a.Name, b.Name), strings.Compare(a.UserID, b.UserID))
	})
}

func sortEvents(e []in.CalendarEvent) {
	slices.SortStableFunc(e, func(a, b in.CalendarEvent) int { return a.Start.Compare(b.Start) })
}

// pendingEventFor builds the "to be confirmed" event for the series' next prediction.
func pendingEventFor(sr *domain.Series) *domain.Event {
	p := sr.Next()
	return &domain.Event{ID: domain.NewID(), CalendarID: sr.CalendarID, Title: sr.Title, Start: p.Start,
		Duration: p.Duration, Status: domain.StatusToBeConfirmed, SeriesID: sr.ID, AllDay: sr.AllDay}
}

// saveSeriesAndRefreshPending persists the series and moves its pending event to the
// freshly predicted slot (history, recurrence or strategy may have changed).
func (s *Service) saveSeriesAndRefreshPending(sr *domain.Series) error {
	pending, err := s.events.FindByID(sr.PendingEventID)
	if err != nil {
		return err
	}
	p := sr.Next()
	pending.Title, pending.Start, pending.Duration, pending.AllDay = sr.Title, p.Start, p.Duration, sr.AllDay
	if err := s.events.Save(pending); err != nil {
		return err
	}
	return s.series.Save(sr)
}

// seriesFor loads a series the actor may access.
func (s *Service) seriesFor(actor, id string, write bool) (*domain.Series, error) {
	sr, err := s.series.FindByID(id)
	if err != nil {
		return nil, err
	}
	if _, err := s.calendar(actor, sr.CalendarID, write); err != nil {
		return nil, err
	}
	return sr, nil
}

func (s *Service) CreateSeries(actor, calendarID string, input in.SeriesInput) (*domain.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.calendar(actor, calendarID, true); err != nil {
		return nil, err
	}
	sr, err := domain.NewSeries(calendarID, input.Title, input.Start, input.Duration, input.AllDay, input.Recurrence, input.Strategy, input.Alpha)
	if err != nil {
		return nil, err
	}
	pending := pendingEventFor(sr)
	sr.PendingEventID = pending.ID
	if err := s.events.Save(pending); err != nil {
		return nil, err
	}
	return sr, s.series.Save(sr)
}

func (s *Service) ListSeries(actor, calendarID string) ([]*domain.Series, error) {
	if _, err := s.calendar(actor, calendarID, false); err != nil {
		return nil, err
	}
	return s.series.ListByCalendar(calendarID)
}

func (s *Service) UpdateSeries(actor, seriesID string, p in.SeriesPatch) (*domain.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sr, err := s.seriesFor(actor, seriesID, true)
	if err != nil {
		return nil, err
	}
	if p.Title != nil {
		sr.Title = strings.TrimSpace(*p.Title)
	}
	if p.Duration != nil {
		sr.Duration = *p.Duration
	}
	if p.AllDay != nil && *p.AllDay != sr.AllDay {
		if len(sr.History) > 0 {
			return nil, domain.ErrAllDayLocked
		}
		sr.AllDay = *p.AllDay
	}
	if p.Recurrence != nil {
		sr.Recurrence = *p.Recurrence
	}
	if p.Strategy != nil {
		sr.Strategy = *p.Strategy
	}
	if p.Alpha != nil {
		sr.Alpha = *p.Alpha
	}
	sr.Normalize()
	if err := sr.Validate(); err != nil {
		return nil, err
	}
	return sr, s.saveSeriesAndRefreshPending(sr)
}

func (s *Service) DeleteSeries(actor, seriesID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sr, err := s.seriesFor(actor, seriesID, true)
	if err != nil {
		return err
	}
	if err := s.events.DeleteBySeries(sr.ID); err != nil {
		return err
	}
	return s.series.Delete(sr.ID)
}

func (s *Service) ConfirmEvent(actor, eventID string, start time.Time, d time.Duration) (*domain.Event, *domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.eventForWrite(actor, eventID)
	if err != nil {
		return nil, nil, err
	}
	if e.Status != domain.StatusToBeConfirmed {
		return nil, nil, domain.ErrNotPending
	}
	sr, err := s.series.FindByID(e.SeriesID)
	if err != nil {
		return nil, nil, err
	}
	planned := domain.Planned{Start: e.Start, Duration: e.Duration}
	actual := planned
	if !start.IsZero() {
		actual.Start = start
	}
	if d != 0 {
		actual.Duration = d
	}
	if err := sr.Confirm(e.ID, planned, actual); err != nil {
		return nil, nil, err
	}
	actual = sr.Snap(actual)
	e.Start, e.Duration, e.Status = actual.Start, actual.Duration, domain.StatusConfirmed
	next := pendingEventFor(sr) // computed from what was really confirmed
	sr.PendingEventID = next.ID
	for _, ev := range []*domain.Event{e, next} {
		if err := s.events.Save(ev); err != nil {
			return nil, nil, err
		}
	}
	return e, next, s.series.Save(sr)
}

func (s *Service) SeriesStats(actor, seriesID string) (*domain.Stats, error) {
	sr, err := s.seriesFor(actor, seriesID, false)
	if err != nil {
		return nil, err
	}
	st := sr.Stats()
	return &st, nil
}
