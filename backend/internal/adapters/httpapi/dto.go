package httpapi

import (
	"time"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/in"
)

// Durations travel as whole seconds, times as RFC 3339.

type userDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func toUser(u *domain.User) userDTO { return userDTO{u.ID, u.Email, u.Name} }

type memberDTO struct {
	UserID string      `json:"userId"`
	Name   string      `json:"name"`
	Email  string      `json:"email"`
	Role   domain.Role `json:"role"`
}

type calendarDTO struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Role    domain.Role `json:"role"`
	Color   string      `json:"color"` // the user's own color, "" if none chosen
	Members []memberDTO `json:"members"`
}

func toCalendar(v in.CalendarView) calendarDTO {
	d := calendarDTO{ID: v.ID, Name: v.Name, Role: v.Role, Color: v.Color, Members: []memberDTO{}}
	for _, m := range v.Members {
		d.Members = append(d.Members, memberDTO{m.UserID, m.Name, m.Email, m.Role})
	}
	return d
}

type eventDTO struct {
	ID              string        `json:"id,omitempty"`
	CalendarID      string        `json:"calendarId"`
	Title           string        `json:"title"`
	Start           time.Time     `json:"start"`
	DurationSeconds int64         `json:"durationSeconds"`
	Status          domain.Status `json:"status"`
	SeriesID        string        `json:"seriesId,omitempty"`
	AllDay          bool          `json:"allDay"`
	Projected       bool          `json:"projected,omitempty"`
}

func toEvent(e domain.Event, projected bool) eventDTO {
	return eventDTO{e.ID, e.CalendarID, e.Title, e.Start, int64(e.Duration.Seconds()), e.Status, e.SeriesID, e.AllDay, projected}
}

type recurrenceDTO struct {
	Frequency domain.Frequency `json:"frequency"`
	Interval  int              `json:"interval"`
}

type seriesDTO struct {
	ID              string          `json:"id"`
	CalendarID      string          `json:"calendarId"`
	Title           string          `json:"title"`
	Start           time.Time       `json:"start"`
	DurationSeconds int64           `json:"durationSeconds"`
	AllDay          bool            `json:"allDay"`
	Recurrence      recurrenceDTO   `json:"recurrence"`
	Strategy        domain.Strategy `json:"strategy"`
	Alpha           float64         `json:"alpha"`
	PendingEventID  string          `json:"pendingEventId"`
	Confirmed       int             `json:"confirmed"`
}

func toSeries(s *domain.Series) seriesDTO {
	return seriesDTO{s.ID, s.CalendarID, s.Title, s.Start, int64(s.Duration.Seconds()), s.AllDay,
		recurrenceDTO{s.Recurrence.Frequency, s.Recurrence.Interval}, s.Strategy, s.Alpha, s.PendingEventID, len(s.History)}
}

type statsDTO struct {
	Strategy                  domain.Strategy           `json:"strategy"`
	Confirmed                 int                       `json:"confirmed"`
	MeanStartDriftSeconds     int64                     `json:"meanStartDriftSeconds"`
	MeanAbsStartDriftSeconds  int64                     `json:"meanAbsStartDriftSeconds"`
	MeanDurationErrorSeconds  int64                     `json:"meanDurationErrorSeconds"`
	MeanAbsDurationErrSeconds int64                     `json:"meanAbsDurationErrorSeconds"`
	PredictedIntervalSeconds  int64                     `json:"predictedIntervalSeconds"`
	NextStart                 time.Time                 `json:"nextStart"`
	NextDurationSeconds       int64                     `json:"nextDurationSeconds"`
	StrategyErrorSeconds      map[domain.Strategy]int64 `json:"strategyErrorSeconds"`
}

func toStats(s *domain.Stats) statsDTO {
	sec := func(d time.Duration) int64 { return int64(d.Seconds()) }
	d := statsDTO{s.Strategy, s.Confirmed, sec(s.MeanStartDrift), sec(s.MeanAbsStartDrift), sec(s.MeanDurationError),
		sec(s.MeanAbsDurationError), sec(s.PredictedInterval), s.NextStart, sec(s.NextDuration), map[domain.Strategy]int64{}}
	for k, v := range s.StrategyError {
		d.StrategyErrorSeconds[k] = sec(v)
	}
	return d
}

func seconds(s int64) time.Duration { return time.Duration(s) * time.Second }
