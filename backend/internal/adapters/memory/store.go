// Package memory provides thread-safe in-memory implementations of the repositories.
package memory

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
)

type Users struct {
	mu   sync.RWMutex
	byID map[string]domain.User
}

func NewUsers() *Users { return &Users{byID: map[string]domain.User{}} }

func (r *Users) Save(u *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[u.ID] = *u
	return nil
}

func (r *Users) FindByID(id string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &u, nil
}

func (r *Users) FindBySubject(subject string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.byID {
		if u.Subject == subject {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *Users) FindByEmail(email string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var found *domain.User
	for _, u := range r.byID {
		if strings.EqualFold(u.Email, email) && (found == nil || (u.EmailVerified && !found.EmailVerified)) {
			cp := u
			found = &cp
		}
	}
	if found == nil {
		return nil, domain.ErrNotFound
	}
	return found, nil
}

type Calendars struct {
	mu   sync.RWMutex
	byID map[string]*domain.Calendar
}

func NewCalendars() *Calendars { return &Calendars{byID: map[string]*domain.Calendar{}} }

func (r *Calendars) Save(c *domain.Calendar) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[c.ID] = c.Clone()
	return nil
}

func (r *Calendars) FindByID(id string) (*domain.Calendar, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return c.Clone(), nil
}

func (r *Calendars) ListForUser(userID string) ([]*domain.Calendar, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domain.Calendar
	for _, c := range r.byID {
		if c.CanView(userID) {
			out = append(out, c.Clone())
		}
	}
	slices.SortFunc(out, func(a, b *domain.Calendar) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return out, nil
}

type Events struct {
	mu   sync.RWMutex
	byID map[string]domain.Event
}

func NewEvents() *Events { return &Events{byID: map[string]domain.Event{}} }

func (r *Events) Save(e *domain.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[e.ID] = *e
	return nil
}

func (r *Events) FindByID(id string) (*domain.Event, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &e, nil
}

func (r *Events) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	return nil
}

func (r *Events) DeleteBySeries(seriesID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, e := range r.byID {
		if e.SeriesID == seriesID {
			delete(r.byID, id)
		}
	}
	return nil
}

func (r *Events) ListBetween(calendarID string, from, to time.Time) ([]*domain.Event, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domain.Event
	for _, e := range r.byID {
		if e.CalendarID == calendarID && e.Overlaps(from, to) {
			cp := e
			out = append(out, &cp)
		}
	}
	slices.SortFunc(out, func(a, b *domain.Event) int { return a.Start.Compare(b.Start) })
	return out, nil
}

type Series struct {
	mu   sync.RWMutex
	byID map[string]*domain.Series
}

func NewSeries() *Series { return &Series{byID: map[string]*domain.Series{}} }

func (r *Series) Save(s *domain.Series) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[s.ID] = s.Clone()
	return nil
}

func (r *Series) FindByID(id string) (*domain.Series, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return s.Clone(), nil
}

func (r *Series) ListByCalendar(calendarID string) ([]*domain.Series, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domain.Series
	for _, s := range r.byID {
		if s.CalendarID == calendarID {
			out = append(out, s.Clone())
		}
	}
	slices.SortFunc(out, func(a, b *domain.Series) int { return strings.Compare(a.Title+a.ID, b.Title+b.ID) })
	return out, nil
}

func (r *Series) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	return nil
}
