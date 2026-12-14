package domain

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC) // a Monday

func newWeekly(t *testing.T, strategy Strategy) *Series {
	t.Helper()
	s, err := NewSeries("cal", "Gym", t0, time.Hour, false, Recurrence{Weekly, 1}, strategy, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNextWithoutHistoryIsNominal(t *testing.T) {
	n := newWeekly(t, StrategyEMA).Next()
	if !n.Start.Equal(t0) || n.Duration != time.Hour {
		t.Fatalf("got %+v", n)
	}
}

func TestAnchorUsesLastConfirmedPlusNominal(t *testing.T) {
	s := newWeekly(t, StrategyAnchor)
	late := t0.Add(2 * time.Hour)
	_ = s.Confirm("e1", Planned{t0, time.Hour}, Planned{late, time.Hour})
	if got, want := s.Next().Start, late.AddDate(0, 0, 7); !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestEMAAdaptsToReality(t *testing.T) {
	s := newWeekly(t, StrategyEMA) // alpha 0.5
	week := 7 * 24 * time.Hour
	_ = s.Confirm("e1", Planned{t0, time.Hour}, Planned{t0, time.Hour})
	// user actually goes every 8 days
	_ = s.Confirm("e2", Planned{t0.Add(week), time.Hour}, Planned{t0.Add(8 * 24 * time.Hour), time.Hour})
	// interval ema = 0.5*8d + 0.5*7d = 7.5d
	want := t0.Add(8 * 24 * time.Hour).Add(7*24*time.Hour + 12*time.Hour)
	if got := s.Next().Start; !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSMAIsPlainMean(t *testing.T) {
	s := newWeekly(t, StrategySMA)
	d := 24 * time.Hour
	for i, off := range []time.Duration{0, 6 * d, 14 * d} { // intervals 6d, 8d -> 7d mean
		_ = s.Confirm(string(rune('a'+i)), Planned{t0, time.Hour}, Planned{t0.Add(off), time.Hour})
	}
	if got, want := s.Next().Start, t0.Add(21*d); !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestConfirmingOutOfOrderKeepsHistorySorted(t *testing.T) {
	s := newWeekly(t, StrategyAnchor)
	_ = s.Confirm("late", Planned{}, Planned{t0.AddDate(0, 0, 14), time.Hour})
	_ = s.Confirm("early", Planned{}, Planned{t0, time.Hour})
	if s.History[0].EventID != "early" {
		t.Fatal("history not sorted")
	}
}

func TestStatsDrift(t *testing.T) {
	s := newWeekly(t, StrategyEMA)
	_ = s.Confirm("e1", Planned{t0, time.Hour}, Planned{t0.Add(time.Hour), 90 * time.Minute})
	_ = s.Confirm("e2", Planned{t0.AddDate(0, 0, 7), time.Hour}, Planned{t0.Add(-time.Hour).AddDate(0, 0, 7), time.Hour})
	st := s.Stats()
	if st.Confirmed != 2 || st.MeanAbsStartDrift != time.Hour {
		t.Fatalf("%+v", st)
	}
	if st.MeanDurationError != 15*time.Minute {
		t.Fatalf("duration error %v", st.MeanDurationError)
	}
	if _, ok := st.StrategyError[StrategySMA]; !ok {
		t.Fatal("missing backtest")
	}
}

func TestUpdateAndRemoveOccurrence(t *testing.T) {
	s := newWeekly(t, StrategyAnchor)
	_ = s.Confirm("e1", Planned{t0, time.Hour}, Planned{t0, time.Hour})
	if err := s.UpdateOccurrence("e1", Planned{t0.Add(time.Hour), time.Hour}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Next().Start, t0.Add(time.Hour).AddDate(0, 0, 7); !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if err := s.RemoveOccurrence("e1"); err != nil || !s.Next().Start.Equal(t0) {
		t.Fatal("remove should reset to nominal")
	}
	if s.RemoveOccurrence("nope") != ErrNotFound {
		t.Fatal("expected not found")
	}
}

func TestProjectUntil(t *testing.T) {
	s := newWeekly(t, StrategyAnchor)
	if got := len(s.ProjectUntil(t0.AddDate(0, 0, 22), 100)); got != 4 {
		t.Fatalf("got %d", got)
	}
}

func TestMonthlyRecurrenceIsCalendarAware(t *testing.T) {
	r := Recurrence{Monthly, 1}
	jan := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if got := r.Next(jan); got.Month() != time.February || got.Day() != 15 {
		t.Fatal(got)
	}
}

func TestAllDaySeriesSnapsToWholeDays(t *testing.T) {
	start := time.Date(2026, 1, 5, 15, 30, 0, 0, time.UTC) // time of day must be dropped
	s, err := NewSeries("cal", "Birthday", start, 36*time.Hour, true, Recurrence{Weekly, 1}, StrategyEMA, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Start.Equal(t0.Add(-9*time.Hour)) || s.Duration != 48*time.Hour { // 36h rounds up to 2 days
		t.Fatalf("start %v duration %v", s.Start, s.Duration)
	}
	// reality: 8 days later than the previous occurrence, lasting 1 day
	_ = s.Confirm("a", Planned{}, Planned{s.Start, day})
	_ = s.Confirm("b", Planned{}, Planned{s.Start.AddDate(0, 0, 8).Add(5 * time.Hour), day})
	n := s.Next()
	// EMA interval = 0.5*8d + 0.5*7d = 7.5d -> snapped to whole days; the start stays at midnight
	if n.Start.Hour() != 0 || n.Start.Minute() != 0 || n.Duration%day != 0 || (n.Start.Sub(s.Start)%day) != 0 {
		t.Fatalf("not snapped: %+v", n)
	}
	for _, p := range s.ProjectUntil(s.Start.AddDate(0, 3, 0), 50) {
		if p.Start.Hour() != 0 || p.Duration%day != 0 {
			t.Fatalf("projection not snapped: %+v", p)
		}
	}
}

func TestAllDayEvent(t *testing.T) {
	e, err := NewEvent("c", "Holiday", t0.Add(7*time.Hour), time.Hour, true)
	if err != nil || e.Duration != day || e.Start.Hour() != 0 {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := NewEvent("c", "Bad", t0, 0, true); err != ErrInvalidDuration {
		t.Fatalf("zero duration must still be rejected, got %v", err)
	}
}

func TestCalendarColorIsPersonal(t *testing.T) {
	cal, _ := NewCalendar("Family", "alice")
	_ = cal.Share("bob", RoleViewer)
	if err := cal.SetColor("alice", "#FF8800"); err != nil || cal.Colors["alice"] != "#ff8800" {
		t.Fatalf("%v %v", err, cal.Colors)
	}
	if _, ok := cal.Colors["bob"]; ok {
		t.Fatal("bob's color must not follow alice's")
	}
	for _, bad := range []string{"red", "#fff", "#gggggg", "ff8800", "#ff8800;x"} {
		if err := cal.SetColor("bob", bad); err != ErrInvalidColor {
			t.Errorf("%q: expected ErrInvalidColor, got %v", bad, err)
		}
	}
	if err := cal.SetColor("stranger", "#ff8800"); err != ErrNotFound {
		t.Fatalf("non-members cannot color a calendar: %v", err)
	}
	clone := cal.Clone()
	clone.Colors["alice"] = "#000000"
	if cal.Colors["alice"] != "#ff8800" {
		t.Fatal("Clone must copy the colors")
	}
	_ = cal.SetColor("bob", "#112233")
	_ = cal.Unshare("bob")
	if _, ok := cal.Colors["bob"]; ok {
		t.Fatal("leaving a calendar drops the color")
	}
	_ = cal.SetColor("alice", "")
	if _, ok := cal.Colors["alice"]; ok {
		t.Fatal("empty string resets to the default")
	}
}
