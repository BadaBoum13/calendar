package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/adapters/postgres"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/app"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

var t0 = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

// openStore connects to TEST_DATABASE_URL inside a throwaway schema, so tests never collide.
func openStore(t *testing.T) *postgres.Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set (run `task test:integration`)")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("t_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close(ctx) })

	sep := "?"
	if u, _ := pgx.ParseConfig(url); u != nil && len(url) > 0 && contains(url, "?") {
		sep = "&"
	}
	st, err := postgres.Open(ctx, url+sep+"search_path="+schema, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func mustUser(t *testing.T, st *postgres.Store, sub, email string, verified bool) *domain.User {
	t.Helper()
	u, err := domain.NewUser(sub, email, verified, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Users.Save(u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestUsers(t *testing.T) {
	st := openStore(t)
	a := mustUser(t, st, "auth0|1", "Ann@Example.com", false)
	b := mustUser(t, st, "google|2", "ann@example.com", true)

	if got, err := st.Users.FindBySubject("auth0|1"); err != nil || got.ID != a.ID || got.Email != "ann@example.com" || got.Name != "ann" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := st.Users.FindByEmail("ANN@example.com"); err != nil || got.ID != b.ID {
		t.Fatalf("a verified account must win over an unverified one: %+v %v", got, err)
	}
	if _, err := st.Users.FindByID("nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestCalendarsAndMembers(t *testing.T) {
	st := openStore(t)
	owner, guest := mustUser(t, st, "s|1", "o@x.io", true), mustUser(t, st, "s|2", "g@x.io", true)
	cal, _ := domain.NewCalendar("Family", owner.ID)
	if err := st.Calendars.Save(cal); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Calendars.ListForUser(guest.ID); len(got) != 0 {
		t.Fatal("not shared yet")
	}
	_ = cal.Share(guest.ID, domain.RoleEditor)
	_ = st.Calendars.Save(cal)
	got, err := st.Calendars.FindByID(cal.ID)
	if err != nil || got.Members[guest.ID] != domain.RoleEditor || got.Members[owner.ID] != domain.RoleOwner {
		t.Fatalf("%+v %v", got, err)
	}
	_ = cal.SetColor(guest.ID, "#ff8800")
	_ = cal.SetColor(owner.ID, "#0044cc")
	_ = st.Calendars.Save(cal)
	got, _ = st.Calendars.FindByID(cal.ID)
	if got.Colors[guest.ID] != "#ff8800" || got.Colors[owner.ID] != "#0044cc" {
		t.Fatalf("colors not persisted per member: %+v", got.Colors)
	}
	_ = cal.Unshare(guest.ID)
	_ = st.Calendars.Save(cal)
	if got, _ := st.Calendars.ListForUser(guest.ID); len(got) != 0 {
		t.Fatal("unshare not persisted")
	}
}

func TestEventsRangeAndUTC(t *testing.T) {
	st := openStore(t)
	owner := mustUser(t, st, "s|1", "o@x.io", true)
	cal, _ := domain.NewCalendar("C", owner.ID)
	_ = st.Calendars.Save(cal)

	timed, _ := domain.NewEvent(cal.ID, "Timed", t0.Add(10*time.Hour), 2*time.Hour, false)
	allDay, _ := domain.NewEvent(cal.ID, "Holiday", t0, 3*24*time.Hour, true)
	for _, e := range []*domain.Event{timed, allDay} {
		if err := st.Events.Save(e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Events.ListBetween(cal.ID, t0.Add(11*time.Hour), t0.Add(12*time.Hour)) // inside Timed
	if err != nil || len(got) != 2 {
		t.Fatalf("holiday and timed overlap this window: %d %v", len(got), err)
	}
	if got, _ := st.Events.ListBetween(cal.ID, t0.AddDate(0, 0, 3), t0.AddDate(0, 0, 4)); len(got) != 0 {
		t.Fatal("range end is exclusive: the 3-day holiday ends at day 3 00:00")
	}
	back, _ := st.Events.FindByID(allDay.ID)
	if back.Start.Location() != time.UTC || !back.Start.Equal(allDay.Start) || allDay.Start.Hour() != 0 || !back.AllDay || back.Duration != 72*time.Hour {
		t.Fatalf("round trip lost data: %+v", back)
	}
	if err := st.Events.Delete(allDay.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Events.Delete(allDay.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestSeriesRoundTripAndCascade(t *testing.T) {
	st := openStore(t)
	owner := mustUser(t, st, "s|1", "o@x.io", true)
	cal, _ := domain.NewCalendar("C", owner.ID)
	_ = st.Calendars.Save(cal)

	sr, _ := domain.NewSeries(cal.ID, "Gym", t0, time.Hour, false, domain.Recurrence{Frequency: domain.Weekly, Interval: 2}, domain.StrategySMA, 0.4)
	_ = sr.Confirm("e2", domain.Planned{Start: t0.AddDate(0, 0, 14), Duration: time.Hour}, domain.Planned{Start: t0.AddDate(0, 0, 15), Duration: 95*time.Minute + 123*time.Microsecond})
	_ = sr.Confirm("e1", domain.Planned{Start: t0, Duration: time.Hour}, domain.Planned{Start: t0, Duration: time.Hour})
	sr.PendingEventID = "pending"
	if err := st.Series.Save(sr); err != nil {
		t.Fatal(err)
	}
	got, err := st.Series.FindByID(sr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Strategy != domain.StrategySMA || got.Alpha != 0.4 || got.Recurrence.Interval != 2 || got.PendingEventID != "pending" {
		t.Fatalf("%+v", got)
	}
	if len(got.History) != 2 || got.History[0].EventID != "e1" || got.History[1].Actual.Duration != 95*time.Minute+123*time.Microsecond {
		t.Fatalf("history (must come back sorted, precise): %+v", got.History)
	}
	if !got.Next().Start.Equal(sr.Next().Start) {
		t.Fatal("predictions must be identical after a round trip")
	}

	// editing the history replaces it
	_ = sr.RemoveOccurrence("e1")
	_ = st.Series.Save(sr)
	if got, _ := st.Series.FindByID(sr.ID); len(got.History) != 1 {
		t.Fatalf("history not replaced: %d", len(got.History))
	}
	list, _ := st.Series.ListByCalendar(cal.ID)
	if len(list) != 1 || len(list[0].History) != 1 {
		t.Fatalf("%+v", list)
	}
	if err := st.Series.Delete(sr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Series.FindByID(sr.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	st := openStore(t)
	st.Close() // openStore's cleanup closes again: pool.Close is idempotent
	url := os.Getenv("TEST_DATABASE_URL")
	for i := 0; i < 2; i++ { // second Open must find everything applied
		s, err := postgres.Open(context.Background(), url, 2)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}

// the whole application on top of Postgres
type auth struct{}

func (auth) Verify(_ context.Context, tok string) (string, error) { return "auth0|" + tok, nil }
func (auth) Profile(_ context.Context, tok string) (out.Profile, error) {
	return out.Profile{Email: tok + "@example.com", EmailVerified: true, Name: tok}, nil
}

func TestServiceOnPostgres(t *testing.T) {
	st := openStore(t)
	svc := app.NewService(st.Users, st.Calendars, st.Events, st.Series, auth{}, auth{})
	ctx := context.Background()
	ann, err := svc.Authenticate(ctx, "ann")
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := svc.Authenticate(ctx, "bob")
	if again, _ := svc.Authenticate(ctx, "ann"); again.ID != ann.ID {
		t.Fatal("second login must reuse the account")
	}
	cals, _ := svc.ListCalendars(ann.ID)
	if len(cals) != 1 {
		t.Fatalf("%+v", cals)
	}
	if _, err := svc.ShareCalendar(ann.ID, cals[0].ID, "bob@example.com", domain.RoleEditor); err != nil {
		t.Fatal(err)
	}

	sr, err := svc.CreateSeries(bob.ID, cals[0].ID, in.SeriesInput{Title: "Gym", Start: t0, Duration: time.Hour,
		Recurrence: domain.Recurrence{Frequency: domain.Weekly, Interval: 1}})
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := svc.ListEvents(ann.ID, cals[0].ID, t0.Add(-time.Hour), t0.AddDate(0, 0, 22))
	if len(evs) != 4 || evs[0].Status != domain.StatusToBeConfirmed {
		t.Fatalf("%+v", evs)
	}
	conf, next, err := svc.ConfirmEvent(ann.ID, evs[0].ID, t0.Add(24*time.Hour), 90*time.Minute)
	if err != nil || conf.Status != domain.StatusConfirmed || next.Status != domain.StatusToBeConfirmed {
		t.Fatal(conf, next, err)
	}
	stats, _ := svc.SeriesStats(ann.ID, sr.ID)
	if stats.Confirmed != 1 || stats.MeanStartDrift != 24*time.Hour {
		t.Fatalf("%+v", stats)
	}
	if err := svc.DeleteSeries(ann.ID, sr.ID); err != nil {
		t.Fatal(err)
	}
	if evs, _ := svc.ListEvents(ann.ID, cals[0].ID, t0.Add(-time.Hour), t0.AddDate(0, 0, 30)); len(evs) != 0 {
		t.Fatalf("series events must be gone: %d", len(evs))
	}
}
