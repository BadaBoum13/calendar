package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
	"github.com/BadaBoum13/golang-exercises/calendar/internal/ports/out"
)

var (
	_ out.UserRepository     = (*Users)(nil)
	_ out.CalendarRepository = (*Calendars)(nil)
	_ out.EventRepository    = (*Events)(nil)
	_ out.SeriesRepository   = (*Series)(nil)
)

// ---------------------------------------------------------------- users

type Users struct{ db *pgxpool.Pool }

const userCols = `id, auth_subject, email, email_verified, name`

func scanUser(row pgx.Row) (*domain.User, error) {
	var u domain.User
	if err := row.Scan(&u.ID, &u.Subject, &u.Email, &u.EmailVerified, &u.Name); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

func (r *Users) Save(u *domain.User) error {
	ctx, cancel := timeout()
	defer cancel()
	_, err := r.db.Exec(ctx, `INSERT INTO users (`+userCols+`) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, email_verified = EXCLUDED.email_verified, name = EXCLUDED.name`,
		u.ID, u.Subject, u.Email, u.EmailVerified, u.Name)
	return err
}

func (r *Users) one(where string, arg any) (*domain.User, error) {
	ctx, cancel := timeout()
	defer cancel()
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE `+where+` ORDER BY email_verified DESC LIMIT 1`, arg))
}

func (r *Users) FindByID(id string) (*domain.User, error)     { return r.one(`id = $1`, id) }
func (r *Users) FindBySubject(s string) (*domain.User, error) { return r.one(`auth_subject = $1`, s) }
func (r *Users) FindByEmail(email string) (*domain.User, error) {
	return r.one(`lower(email) = lower($1)`, email)
}

// ---------------------------------------------------------------- calendars

type Calendars struct{ db *pgxpool.Pool }

func (r *Calendars) Save(c *domain.Calendar) error {
	ctx, cancel := timeout()
	defer cancel()
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO calendars (id, name) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, c.ID, c.Name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM calendar_members WHERE calendar_id = $1`, c.ID); err != nil {
			return err
		}
		for uid, role := range c.Members {
			if _, err := tx.Exec(ctx, `INSERT INTO calendar_members (calendar_id, user_id, role, color) VALUES ($1, $2, $3, $4)`, c.ID, uid, string(role), c.Colors[uid]); err != nil {
				return err
			}
		}
		return nil
	})
}

// load builds calendars (with members) for the given rows of the calendars table.
func (r *Calendars) load(ctx context.Context, where string, args ...any) ([]*domain.Calendar, error) {
	rows, err := r.db.Query(ctx, `SELECT c.id, c.name FROM calendars c WHERE `+where+` ORDER BY c.name, c.id`, args...)
	if err != nil {
		return nil, err
	}
	byID := map[string]*domain.Calendar{}
	var out []*domain.Calendar
	var ids []string
	for rows.Next() {
		c := &domain.Calendar{Members: map[string]domain.Role{}, Colors: map[string]string{}}
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			rows.Close()
			return nil, err
		}
		byID[c.ID] = c
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	mrows, err := r.db.Query(ctx, `SELECT calendar_id, user_id, role, color FROM calendar_members WHERE calendar_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var cid, uid, role, color string
		if err := mrows.Scan(&cid, &uid, &role, &color); err != nil {
			return nil, err
		}
		byID[cid].Members[uid] = domain.Role(role)
		if color != "" {
			byID[cid].Colors[uid] = color
		}
	}
	return out, mrows.Err()
}

func (r *Calendars) FindByID(id string) (*domain.Calendar, error) {
	ctx, cancel := timeout()
	defer cancel()
	cals, err := r.load(ctx, `c.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(cals) == 0 {
		return nil, domain.ErrNotFound
	}
	return cals[0], nil
}

func (r *Calendars) ListForUser(userID string) ([]*domain.Calendar, error) {
	ctx, cancel := timeout()
	defer cancel()
	return r.load(ctx, `c.id IN (SELECT calendar_id FROM calendar_members WHERE user_id = $1)`, userID)
}

// ---------------------------------------------------------------- events

type Events struct{ db *pgxpool.Pool }

const eventCols = `id, calendar_id, title, start_at, duration_ns, status, series_id, all_day`

func scanEvent(row pgx.Row) (*domain.Event, error) {
	var e domain.Event
	var start time.Time
	var dur int64
	var status string
	if err := row.Scan(&e.ID, &e.CalendarID, &e.Title, &start, &dur, &status, &e.SeriesID, &e.AllDay); err != nil {
		return nil, notFound(err)
	}
	e.Start, e.Duration, e.Status = utc(start), duration(dur), domain.Status(status)
	return &e, nil
}

func (r *Events) Save(e *domain.Event) error {
	ctx, cancel := timeout()
	defer cancel()
	_, err := r.db.Exec(ctx, `INSERT INTO events (`+eventCols+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, start_at = EXCLUDED.start_at, duration_ns = EXCLUDED.duration_ns,
			status = EXCLUDED.status, series_id = EXCLUDED.series_id, all_day = EXCLUDED.all_day`,
		e.ID, e.CalendarID, e.Title, e.Start, nanos(e.Duration), string(e.Status), e.SeriesID, e.AllDay)
	return err
}

func (r *Events) FindByID(id string) (*domain.Event, error) {
	ctx, cancel := timeout()
	defer cancel()
	return scanEvent(r.db.QueryRow(ctx, `SELECT `+eventCols+` FROM events WHERE id = $1`, id))
}

func (r *Events) Delete(id string) error {
	ctx, cancel := timeout()
	defer cancel()
	tag, err := r.db.Exec(ctx, `DELETE FROM events WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (r *Events) DeleteBySeries(seriesID string) error {
	ctx, cancel := timeout()
	defer cancel()
	_, err := r.db.Exec(ctx, `DELETE FROM events WHERE series_id = $1`, seriesID)
	return err
}

func (r *Events) ListBetween(calendarID string, from, to time.Time) ([]*domain.Event, error) {
	ctx, cancel := timeout()
	defer cancel()
	rows, err := r.db.Query(ctx, `SELECT `+eventCols+` FROM events
		WHERE calendar_id = $1 AND start_at < $3 AND start_at + (duration_ns / 1000) * interval '1 microsecond' > $2
		ORDER BY start_at, id`, calendarID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- series

type Series struct{ db *pgxpool.Pool }

const seriesCols = `id, calendar_id, title, start_at, duration_ns, all_day, rec_frequency, rec_interval, strategy, alpha, pending_event_id`

func (r *Series) Save(s *domain.Series) error {
	ctx, cancel := timeout()
	defer cancel()
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO series (`+seriesCols+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, start_at = EXCLUDED.start_at, duration_ns = EXCLUDED.duration_ns,
				all_day = EXCLUDED.all_day, rec_frequency = EXCLUDED.rec_frequency, rec_interval = EXCLUDED.rec_interval,
				strategy = EXCLUDED.strategy, alpha = EXCLUDED.alpha, pending_event_id = EXCLUDED.pending_event_id`,
			s.ID, s.CalendarID, s.Title, s.Start, nanos(s.Duration), s.AllDay, string(s.Recurrence.Frequency), s.Recurrence.Interval,
			string(s.Strategy), s.Alpha, s.PendingEventID); err != nil {
			return err
		}
		// the history is small and always edited as a whole: replace it
		if _, err := tx.Exec(ctx, `DELETE FROM series_occurrences WHERE series_id = $1`, s.ID); err != nil {
			return err
		}
		for _, o := range s.History {
			if _, err := tx.Exec(ctx, `INSERT INTO series_occurrences (series_id, event_id, planned_start, planned_duration_ns, actual_start, actual_duration_ns)
				VALUES ($1, $2, $3, $4, $5, $6)`, s.ID, o.EventID, o.Planned.Start, nanos(o.Planned.Duration), o.Actual.Start, nanos(o.Actual.Duration)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Series) load(ctx context.Context, where string, args ...any) ([]*domain.Series, error) {
	rows, err := r.db.Query(ctx, `SELECT `+seriesCols+` FROM series WHERE `+where+` ORDER BY title, id`, args...)
	if err != nil {
		return nil, err
	}
	byID := map[string]*domain.Series{}
	var out []*domain.Series
	var ids []string
	for rows.Next() {
		var s domain.Series
		var start time.Time
		var dur int64
		var freq, strategy string
		if err := rows.Scan(&s.ID, &s.CalendarID, &s.Title, &start, &dur, &s.AllDay, &freq, &s.Recurrence.Interval, &strategy, &s.Alpha, &s.PendingEventID); err != nil {
			rows.Close()
			return nil, err
		}
		s.Start, s.Duration, s.Recurrence.Frequency, s.Strategy = utc(start), duration(dur), domain.Frequency(freq), domain.Strategy(strategy)
		byID[s.ID] = &s
		out = append(out, &s)
		ids = append(ids, s.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	orows, err := r.db.Query(ctx, `SELECT series_id, event_id, planned_start, planned_duration_ns, actual_start, actual_duration_ns
		FROM series_occurrences WHERE series_id = ANY($1) ORDER BY actual_start, event_id`, ids)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	for orows.Next() {
		var sid string
		var o domain.Occurrence
		var ps, as time.Time
		var pd, ad int64
		if err := orows.Scan(&sid, &o.EventID, &ps, &pd, &as, &ad); err != nil {
			return nil, err
		}
		o.Planned = domain.Planned{Start: utc(ps), Duration: duration(pd)}
		o.Actual = domain.Planned{Start: utc(as), Duration: duration(ad)}
		byID[sid].History = append(byID[sid].History, o)
	}
	return out, orows.Err()
}

func (r *Series) FindByID(id string) (*domain.Series, error) {
	ctx, cancel := timeout()
	defer cancel()
	list, err := r.load(ctx, `id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.ErrNotFound
	}
	return list[0], nil
}

func (r *Series) ListByCalendar(calendarID string) ([]*domain.Series, error) {
	ctx, cancel := timeout()
	defer cancel()
	return r.load(ctx, `calendar_id = $1`, calendarID)
}

func (r *Series) Delete(id string) error {
	ctx, cancel := timeout()
	defer cancel()
	tag, err := r.db.Exec(ctx, `DELETE FROM series WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}
