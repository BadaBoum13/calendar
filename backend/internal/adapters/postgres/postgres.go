// Package postgres implements the repositories on PostgreSQL (pgx).
package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BadaBoum13/golang-exercises/calendar/internal/domain"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const queryTimeout = 5 * time.Second

// Store groups the repositories sharing one connection pool.
type Store struct {
	pool      *pgxpool.Pool
	Users     *Users
	Calendars *Calendars
	Events    *Events
	Series    *Series
}

// Open connects, applies pending migrations and returns the repositories.
// maxConns keeps memory low on small hosts.
func Open(ctx context.Context, url string, maxConns int32) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("cannot reach the database: %w", err)
	}
	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrations: %w", err)
	}
	return &Store{pool: pool, Users: &Users{pool}, Calendars: &Calendars{pool}, Events: &Events{pool}, Series: &Series{pool}}, nil
}

func (s *Store) Close() { s.pool.Close() }

// migrate applies the embedded SQL files in order, once each. An advisory lock makes
// concurrent starts safe.
func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727274)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		for _, f := range files {
			var done bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, f).Scan(&done); err != nil {
				return err
			}
			if done {
				continue
			}
			sql, err := migrationFiles.ReadFile(f)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, f); err != nil {
				return err
			}
		}
		return nil
	})
}

// The repository ports carry no context, so every call gets its own deadline.
func timeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), queryTimeout)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

// Timestamps come back in UTC so that all-day events (anchored on UTC midnight) keep their date.
func utc(t time.Time) time.Time { return t.UTC() }

func nanos(d time.Duration) int64    { return int64(d) }
func duration(n int64) time.Duration { return time.Duration(n) }
