package domain

import "time"

type Frequency string

const (
	Daily   Frequency = "daily"
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
	Yearly  Frequency = "yearly"
)

// Recurrence is the nominal schedule ("every 2 weeks"). The real schedule
// is predicted from what the user actually confirmed.
type Recurrence struct {
	Frequency Frequency
	Interval  int
}

func (r Recurrence) Validate() error {
	switch r.Frequency {
	case Daily, Weekly, Monthly, Yearly:
	default:
		return ErrInvalidRecurrence
	}
	if r.Interval <= 0 {
		return ErrInvalidRecurrence
	}
	return nil
}

// Next returns the nominal occurrence following t (calendar-aware).
func (r Recurrence) Next(t time.Time) time.Time {
	switch r.Frequency {
	case Daily:
		return t.AddDate(0, 0, r.Interval)
	case Weekly:
		return t.AddDate(0, 0, 7*r.Interval)
	case Monthly:
		return t.AddDate(0, r.Interval, 0)
	default:
		return t.AddDate(r.Interval, 0, 0)
	}
}
