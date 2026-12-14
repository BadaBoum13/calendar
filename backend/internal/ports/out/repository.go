package out

import (
	"context"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
)

// Repositories return domain.ErrNotFound when nothing matches. They hand out
// copies: callers must Save to persist a change.

type UserRepository interface {
	Save(u *domain.User) error
	FindByID(id string) (*domain.User, error)
	FindBySubject(subject string) (*domain.User, error)
	// FindByEmail prefers an account whose email is verified.
	FindByEmail(email string) (*domain.User, error)
}

type CalendarRepository interface {
	Save(c *domain.Calendar) error
	FindByID(id string) (*domain.Calendar, error)
	ListForUser(userID string) ([]*domain.Calendar, error)
}

type EventRepository interface {
	Save(e *domain.Event) error
	FindByID(id string) (*domain.Event, error)
	Delete(id string) error
	DeleteBySeries(seriesID string) error
	// ListBetween returns the events of a calendar intersecting [from, to).
	ListBetween(calendarID string, from, to time.Time) ([]*domain.Event, error)
}

type SeriesRepository interface {
	Save(s *domain.Series) error
	FindByID(id string) (*domain.Series, error)
	ListByCalendar(calendarID string) ([]*domain.Series, error)
	Delete(id string) error
}

// Profile is what the identity provider knows about the signed-in user.
type Profile struct {
	Email         string
	EmailVerified bool
	Name          string
}

// TokenVerifier validates an access token and returns the identity provider subject.
// It returns domain.ErrUnauthenticated for any invalid, expired or foreign token.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (subject string, err error)
}

// IdentityProvider fetches the profile of the token's owner (used once, on first login).
type IdentityProvider interface {
	Profile(ctx context.Context, token string) (Profile, error)
}
