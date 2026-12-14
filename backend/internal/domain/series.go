package domain

import (
	"slices"
	"strings"
	"time"
)

// Planned is a predicted (or actual) start and duration.
type Planned struct {
	Start    time.Time
	Duration time.Duration
}

// Occurrence is a confirmed occurrence: what had been planned vs what happened.
type Occurrence struct {
	EventID string
	Planned Planned
	Actual  Planned
}

// Series is a periodic event. Confirmed occurrences form its history; the
// next occurrence, the statistics and the strategy comparison are all derived
// from that history, so editing or removing an occurrence stays consistent.
type Series struct {
	ID             string
	CalendarID     string
	Title          string
	Start          time.Time     // nominal first occurrence
	Duration       time.Duration // nominal duration
	Recurrence     Recurrence
	Strategy       Strategy
	Alpha          float64 // EMA smoothing factor, in (0, 1]
	AllDay         bool    // occurrences are whole days instead of a specific hour
	PendingEventID string  // the "to be confirmed" event currently in the calendar
	History        []Occurrence
}

func NewSeries(calendarID, title string, start time.Time, duration time.Duration, allDay bool, rec Recurrence, strategy Strategy, alpha float64) (*Series, error) {
	s := &Series{ID: NewID(), CalendarID: calendarID, Title: strings.TrimSpace(title), Start: start,
		Duration: duration, AllDay: allDay, Recurrence: rec, Strategy: strategy, Alpha: alpha}
	if s.Strategy == "" {
		s.Strategy = StrategyEMA
	}
	if s.Alpha == 0 {
		s.Alpha = DefaultAlpha
	}
	s.Normalize()
	return s, s.Validate()
}

// Normalize snaps the nominal start and duration of an all-day series to whole days.
func (s *Series) Normalize() {
	if s.AllDay {
		p := SnapAllDay(Planned{s.Start, s.Duration})
		s.Start, s.Duration = p.Start, p.Duration
	}
}

// Snap adjusts a start/duration to the series granularity (whole days if all-day).
func (s *Series) Snap(p Planned) Planned {
	if s.AllDay {
		return SnapAllDay(p)
	}
	return p
}

func (s *Series) Validate() error {
	if s.Title == "" {
		return ErrInvalidName
	}
	if s.Start.IsZero() {
		return ErrInvalidDate
	}
	if s.Duration <= 0 {
		return ErrInvalidDuration
	}
	if err := s.Recurrence.Validate(); err != nil {
		return err
	}
	if !s.Strategy.Valid() || s.Alpha <= 0 || s.Alpha > 1 {
		return ErrInvalidStrategy
	}
	return nil
}

func (s *Series) Clone() *Series {
	cp := *s
	cp.History = slices.Clone(s.History)
	return &cp
}

// intervals returns the real gaps between consecutive confirmed starts.
func (s *Series) intervals() []time.Duration {
	var out []time.Duration
	for i := 1; i < len(s.History); i++ {
		out = append(out, s.History[i].Actual.Start.Sub(s.History[i-1].Actual.Start))
	}
	return out
}

func (s *Series) durations() []time.Duration {
	out := make([]time.Duration, len(s.History))
	for i, o := range s.History {
		out[i] = o.Actual.Duration
	}
	return out
}

func (s *Series) intervalAfter(from time.Time) time.Duration {
	nominal := s.Recurrence.Next(from).Sub(from)
	d := Predict(s.Strategy, s.Alpha, nominal, s.intervals())
	if s.AllDay {
		d = SnapAllDay(Planned{Duration: d}).Duration
	}
	return d
}

// Next predicts the next occurrence from what was confirmed so far.
func (s *Series) Next() Planned {
	if len(s.History) == 0 {
		return Planned{s.Start, s.Duration}
	}
	last := s.History[len(s.History)-1].Actual.Start
	return s.Snap(Planned{last.Add(s.intervalAfter(last)), Predict(s.Strategy, s.Alpha, s.Duration, s.durations())})
}

// ProjectUntil lists predicted occurrences starting at Next(), while they start
// before `until` (at most max). Used to display tentative future events.
func (s *Series) ProjectUntil(until time.Time, max int) []Planned {
	var out []Planned
	p := s.Next()
	for len(out) < max && p.Start.Before(until) {
		out = append(out, p)
		p = s.Snap(Planned{p.Start.Add(s.intervalAfter(p.Start)), p.Duration})
	}
	return out
}

func (s *Series) index(eventID string) int {
	return slices.IndexFunc(s.History, func(o Occurrence) bool { return o.EventID == eventID })
}

func (s *Series) sortHistory() {
	slices.SortStableFunc(s.History, func(a, b Occurrence) int { return a.Actual.Start.Compare(b.Actual.Start) })
}

// Confirm records an occurrence: planned is what had been proposed, actual is reality.
func (s *Series) Confirm(eventID string, planned, actual Planned) error {
	if actual.Start.IsZero() {
		return ErrInvalidDate
	}
	if actual.Duration <= 0 {
		return ErrInvalidDuration
	}
	s.History = append(s.History, Occurrence{eventID, planned, s.Snap(actual)})
	s.sortHistory()
	return nil
}

// UpdateOccurrence corrects a confirmed occurrence; planned values are kept.
func (s *Series) UpdateOccurrence(eventID string, actual Planned) error {
	i := s.index(eventID)
	if i < 0 {
		return ErrNotFound
	}
	if actual.Start.IsZero() {
		return ErrInvalidDate
	}
	if actual.Duration <= 0 {
		return ErrInvalidDuration
	}
	s.History[i].Actual = s.Snap(actual)
	s.sortHistory()
	return nil
}

func (s *Series) RemoveOccurrence(eventID string) error {
	i := s.index(eventID)
	if i < 0 {
		return ErrNotFound
	}
	s.History = slices.Delete(s.History, i, i+1)
	return nil
}

// Stats compares what was predicted with what happened.
type Stats struct {
	Strategy             Strategy
	Confirmed            int
	MeanStartDrift       time.Duration // signed: positive = happens later than planned
	MeanAbsStartDrift    time.Duration
	MeanDurationError    time.Duration // signed: positive = lasts longer than planned
	MeanAbsDurationError time.Duration
	PredictedInterval    time.Duration
	NextStart            time.Time
	NextDuration         time.Duration
	// StrategyError replays the history with each strategy and reports the mean
	// absolute error on the start date: it shows which strategy fits best.
	StrategyError map[Strategy]time.Duration
}

func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func (s *Series) Stats() Stats {
	st := Stats{Strategy: s.Strategy, Confirmed: len(s.History), StrategyError: map[Strategy]time.Duration{}}
	next := s.Next()
	st.NextStart, st.NextDuration = next.Start, next.Duration
	if n := len(s.History); n > 0 {
		st.PredictedInterval = s.intervalAfter(s.History[n-1].Actual.Start)
		var drift, absDrift, dur, absDur time.Duration
		for _, o := range s.History {
			d := o.Actual.Start.Sub(o.Planned.Start)
			e := o.Actual.Duration - o.Planned.Duration
			drift, absDrift, dur, absDur = drift+d, absDrift+abs(d), dur+e, absDur+abs(e)
		}
		c := time.Duration(n)
		st.MeanStartDrift, st.MeanAbsStartDrift, st.MeanDurationError, st.MeanAbsDurationError = drift/c, absDrift/c, dur/c, absDur/c
	}
	for _, strat := range []Strategy{StrategyEMA, StrategySMA, StrategyAnchor} {
		if e, ok := s.backtest(strat); ok {
			st.StrategyError[strat] = e
		}
	}
	return st
}

// backtest predicts each occurrence (from the second) using only earlier ones.
func (s *Series) backtest(strategy Strategy) (time.Duration, bool) {
	if len(s.History) < 2 {
		return 0, false
	}
	c := *s
	c.Strategy = strategy
	var sum time.Duration
	for k := 1; k < len(s.History); k++ {
		c.History = s.History[:k]
		sum += abs(c.Next().Start.Sub(s.History[k].Actual.Start))
	}
	return sum / time.Duration(len(s.History)-1), true
}
