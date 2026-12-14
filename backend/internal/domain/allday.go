package domain

import "time"

const day = 24 * time.Hour

// SnapAllDay moves a start to 00:00 UTC of its date and rounds the duration to a
// whole number of days (at least one). A zero duration stays zero so that
// validation still reports it.
func SnapAllDay(p Planned) Planned {
	if !p.Start.IsZero() {
		y, m, d := p.Start.UTC().Date()
		p.Start = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	if p.Duration > 0 {
		days := (p.Duration + day/2) / day
		if days < 1 {
			days = 1
		}
		p.Duration = days * day
	}
	return p
}
