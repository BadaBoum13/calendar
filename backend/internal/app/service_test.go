package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/memory"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/app"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

var t0 = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

// fakeAuth stands in for Auth0: a token is just the name of a known identity.
type fakeAuth struct{ profiles map[string]out.Profile }

func (f fakeAuth) Verify(_ context.Context, token string) (string, error) {
	if _, ok := f.profiles[token]; !ok {
		return "", domain.ErrUnauthenticated
	}
	return "auth0|" + token, nil
}

func (f fakeAuth) Profile(_ context.Context, token string) (out.Profile, error) {
	return f.profiles[token], nil
}

type fixture struct {
	svc        *app.Service
	alice, bob *domain.User
	calID      string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	auth := fakeAuth{map[string]out.Profile{
		"alice":   {Email: "alice@example.com", EmailVerified: true, Name: "Alice"},
		"bob":     {Email: "bob@example.com", EmailVerified: true, Name: "Bob"},
		"mallory": {Email: "mallory@example.com", EmailVerified: false, Name: "Mallory"},
	}}
	svc := app.NewService(memory.NewUsers(), memory.NewCalendars(), memory.NewEvents(), memory.NewSeries(), auth, auth)
	login := func(token string) *domain.User {
		u, err := svc.Authenticate(context.Background(), token)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	alice, bob := login("alice"), login("bob")
	cals, _ := svc.ListCalendars(alice.ID)
	return fixture{svc, alice, bob, cals[0].ID}
}

func TestSharingAndRoles(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.ListEvents(f.bob.ID, f.calID, t0, t0.Add(time.Hour)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unshared calendar must look absent, got %v", err)
	}
	if _, err := f.svc.ShareCalendar(f.alice.ID, f.calID, "bob@example.com", domain.RoleViewer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateEvent(f.bob.ID, f.calID, "x", t0, time.Hour, false); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("viewer must not write, got %v", err)
	}
	if _, err := f.svc.ShareCalendar(f.alice.ID, f.calID, "bob@example.com", domain.RoleEditor); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateEvent(f.bob.ID, f.calID, "x", t0, time.Hour, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ShareCalendar(f.bob.ID, f.calID, "alice@example.com", domain.RoleViewer); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("only owner shares, got %v", err)
	}
}

func TestAuthenticateProvisionsOnFirstLogin(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Authenticate(ctx, "forged-token"); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("expected unauthenticated, got %v", err)
	}
	again, err := f.svc.Authenticate(ctx, "alice")
	if err != nil || again.ID != f.alice.ID {
		t.Fatalf("same identity must map to the same account: %v", err)
	}
	if cals, _ := f.svc.ListCalendars(f.alice.ID); len(cals) != 1 || cals[0].Role != domain.RoleOwner {
		t.Fatalf("expected one personal calendar, got %+v", cals)
	}
}

func TestCannotShareWithUnverifiedEmail(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Authenticate(context.Background(), "mallory"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ShareCalendar(f.alice.ID, f.calID, "mallory@example.com", domain.RoleViewer); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unverified addresses must not receive shares, got %v", err)
	}
}

func TestPeriodicEventLifecycle(t *testing.T) {
	f := newFixture(t)
	sr, err := f.svc.CreateSeries(f.alice.ID, f.calID, in.SeriesInput{
		Title: "Gym", Start: t0, Duration: time.Hour, Recurrence: domain.Recurrence{Frequency: domain.Weekly, Interval: 1},
		Strategy: domain.StrategyAnchor,
	})
	if err != nil {
		t.Fatal(err)
	}
	list := func() []in.CalendarEvent {
		evs, err := f.svc.ListEvents(f.alice.ID, f.calID, t0.Add(-time.Hour), t0.AddDate(0, 0, 22))
		if err != nil {
			t.Fatal(err)
		}
		return evs
	}
	evs := list()
	if len(evs) != 4 || evs[0].Status != domain.StatusToBeConfirmed || evs[0].Projected || !evs[1].Projected {
		t.Fatalf("expected 1 pending + 3 projected, got %+v", evs)
	}

	// reality: the first session happened 2h late and lasted 90 minutes
	actual := t0.Add(2 * time.Hour)
	confirmed, next, err := f.svc.ConfirmEvent(f.alice.ID, evs[0].ID, actual, 90*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Status != domain.StatusConfirmed || !confirmed.Start.Equal(actual) {
		t.Fatalf("%+v", confirmed)
	}
	if want := actual.AddDate(0, 0, 7); !next.Start.Equal(want) || next.Status != domain.StatusToBeConfirmed {
		t.Fatalf("next recalculated from reality: got %v want %v", next.Start, want)
	}
	if _, _, err := f.svc.ConfirmEvent(f.alice.ID, confirmed.ID, time.Time{}, 0); !errors.Is(err, domain.ErrNotPending) {
		t.Fatal(err)
	}

	st, _ := f.svc.SeriesStats(f.alice.ID, sr.ID)
	if st.Confirmed != 1 || st.MeanStartDrift != 2*time.Hour || st.MeanDurationError != 30*time.Minute {
		t.Fatalf("%+v", st)
	}

	// the user corrects the confirmed event: the pending one follows
	newStart := t0.Add(5 * time.Hour)
	if _, err := f.svc.UpdateEvent(f.alice.ID, confirmed.ID, in.EventPatch{Start: &newStart}); err != nil {
		t.Fatal(err)
	}
	var pending in.CalendarEvent
	for _, e := range list() {
		if e.Status == domain.StatusToBeConfirmed && !e.Projected {
			pending = e
		}
	}
	if want := newStart.AddDate(0, 0, 7); !pending.Start.Equal(want) {
		t.Fatalf("pending not refreshed: %v want %v", pending.Start, want)
	}
	if _, err := f.svc.UpdateEvent(f.alice.ID, pending.ID, in.EventPatch{Start: &newStart}); !errors.Is(err, domain.ErrPendingEvent) {
		t.Fatalf("pending events are changed by confirming, got %v", err)
	}

	// removing the only confirmed occurrence goes back to the nominal schedule
	if err := f.svc.DeleteEvent(f.alice.ID, confirmed.ID); err != nil {
		t.Fatal(err)
	}
	if evs := list(); !evs[0].Start.Equal(t0) {
		t.Fatalf("expected nominal start, got %v", evs[0].Start)
	}

	if err := f.svc.DeleteSeries(f.alice.ID, sr.ID); err != nil {
		t.Fatal(err)
	}
	if evs := list(); len(evs) != 0 {
		t.Fatalf("series events must be gone, got %d", len(evs))
	}
}

func TestSwitchingStrategyRecomputesPending(t *testing.T) {
	f := newFixture(t)
	sr, _ := f.svc.CreateSeries(f.alice.ID, f.calID, in.SeriesInput{
		Title: "Run", Start: t0, Duration: time.Hour, Recurrence: domain.Recurrence{Frequency: domain.Daily, Interval: 7}})
	if sr.Strategy != domain.StrategyEMA || sr.Alpha != domain.DefaultAlpha {
		t.Fatalf("EMA must be the default: %+v", sr)
	}
	evs, _ := f.svc.ListEvents(f.alice.ID, f.calID, t0.Add(-time.Hour), t0.AddDate(0, 0, 1))
	_, _, _ = f.svc.ConfirmEvent(f.alice.ID, evs[0].ID, t0, 0)
	bad := domain.Strategy("magic")
	if _, err := f.svc.UpdateSeries(f.alice.ID, sr.ID, in.SeriesPatch{Strategy: &bad}); !errors.Is(err, domain.ErrInvalidStrategy) {
		t.Fatal(err)
	}
}

func TestAllDayPeriodicEvent(t *testing.T) {
	f := newFixture(t)
	sr, err := f.svc.CreateSeries(f.alice.ID, f.calID, in.SeriesInput{
		Title: "Trash day", Start: t0.Add(10 * time.Hour), Duration: time.Hour, AllDay: true,
		Recurrence: domain.Recurrence{Frequency: domain.Weekly, Interval: 1}, Strategy: domain.StrategyAnchor})
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := f.svc.ListEvents(f.alice.ID, f.calID, t0.AddDate(0, 0, -1), t0.AddDate(0, 0, 15))
	if len(evs) != 3 || !evs[0].AllDay || !evs[0].Start.Equal(t0.Add(-9*time.Hour)) || !evs[1].AllDay || evs[0].Duration != 24*time.Hour {
		t.Fatalf("%+v", evs)
	}
	// it actually happened a day later, at some random hour: stored as that date
	conf, next, err := f.svc.ConfirmEvent(f.alice.ID, evs[0].ID, evs[0].Start.AddDate(0, 0, 1).Add(14*time.Hour), 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := evs[0].Start.AddDate(0, 0, 1); !conf.Start.Equal(want) || !next.Start.Equal(want.AddDate(0, 0, 7)) || !next.AllDay {
		t.Fatalf("confirmed %v next %v", conf.Start, next.Start)
	}
	locked := false
	if _, err := f.svc.UpdateSeries(f.alice.ID, sr.ID, in.SeriesPatch{AllDay: &locked}); !errors.Is(err, domain.ErrAllDayLocked) {
		t.Fatalf("expected locked, got %v", err)
	}
}

func TestCalendarColorPerUser(t *testing.T) {
	f := newFixture(t)
	_, _ = f.svc.ShareCalendar(f.alice.ID, f.calID, "bob@example.com", domain.RoleViewer)
	if v, err := f.svc.SetCalendarColor(f.bob.ID, f.calID, "#ff0000"); err != nil || v.Color != "#ff0000" {
		t.Fatalf("a viewer may color the calendar for themself: %+v %v", v, err)
	}
	if v, err := f.svc.SetCalendarColor(f.alice.ID, f.calID, "#00ff00"); err != nil || v.Color != "#00ff00" {
		t.Fatal(v, err)
	}
	bobs, _ := f.svc.ListCalendars(f.bob.ID)
	alices, _ := f.svc.ListCalendars(f.alice.ID)
	if bobs[len(bobs)-1].Color == alices[0].Color {
		t.Fatalf("colors are personal: %q vs %q", bobs, alices)
	}
	if _, err := f.svc.SetCalendarColor(f.alice.ID, f.calID, "blue"); !errors.Is(err, domain.ErrInvalidColor) {
		t.Fatal(err)
	}
	cal := alices[0]
	other, _ := f.svc.CreateCalendar(f.bob.ID, "Bob only")
	if _, err := f.svc.SetCalendarColor(f.alice.ID, other.ID, "#123456"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cannot touch a calendar you cannot see, got %v (%s)", err, cal.Name)
	}
}
