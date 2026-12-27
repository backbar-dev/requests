// Package store holds the app's data in SQLite. Keep one file per concern
// (requests.go, and so on). Every query takes its values as parameters: never
// build SQL from strings.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/jobs"
	"github.com/backbar-dev/circuit/lease"
	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/webhook"

	app "github.com/backbar-dev/requests"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations returns the app's migrations, the files sqlitex.Migrate runs,
// for the test that checks each one keeps existing rows.
func Migrations() fs.FS {
	sub, _ := fs.Sub(migrations, "migrations")
	return sub
}

// Store wraps one installation’s database.
type Store struct {
	db   *sql.DB
	path string
	own  *ownership.Policy

	clock          func() time.Time
	demoGeneration string
	// No production writer. Only kittest can install a local transaction probe.
	observeProgress func(context.Context, *sql.Tx, progressChange) error
}

// Open opens the database at path, checks it, runs the migrations and
// builds the ownership policy from records in app.yaml, which refuses a
// declared table or column that the database lacks.
func Open(ctx context.Context, path string) (*Store, error) {
	// Two first starts can contend while SQLite enables WAL on the new file.
	var db *sql.DB
	err := sqlitex.RetryBusy(ctx, func() error {
		var openErr error
		db, openErr = sqlitex.Open(path)
		return openErr
	})
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Check(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	// Requests has never written starter notes. Stop before applying any
	// migrations if someone has put starter data in a campus file.
	const starter = "found the starter notes database, use the campus request database or a new empty database"
	var unused int
	err = db.QueryRowContext(ctx, "SELECT 1 FROM notes LIMIT 1").Scan(&unused)
	switch {
	case err == nil:
		err = errors.New(starter)
	case errors.Is(err, sql.ErrNoRows):
		// An interrupted setup has the campus marker, and older campus
		// files have the Requests migration. An empty starter has neither.
		var campus bool
		err = db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM kit_migrations WHERE name IN (?, ?))", "0000_campus.sql", "0001_requests.sql").Scan(&campus)
		if (err == nil && !campus) || (err != nil && strings.Contains(err.Error(), "no such table: kit_migrations")) {
			err = errors.New(starter)
		}
	case strings.Contains(err.Error(), "no such table: notes"):
		err = nil
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	if err := sqlitex.Migrate(ctx, db, Migrations()); err != nil {
		db.Close()
		return nil, err
	}
	m, err := app.Manifest()
	if err != nil {
		db.Close()
		return nil, err
	}
	own, err := ownership.New(ctx, db, m)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path, own: own}, nil
}

// Records is the ownership policy for the tables under records in
// app.yaml. Handlers check with it before they call a store function that
// takes an ownership.Grant or ownership.Scope.
func (s *Store) Records() *ownership.Policy { return s.own }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) write(ctx context.Context, apply func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A reset must drain writers. Recheck in the write transaction in case
	// this process outlived a reset of its database.
	if s.demoGeneration != "" {
		var current string
		if err := tx.QueryRowContext(ctx, readGeneration).Scan(&current); err != nil || current != s.demoGeneration {
			return ErrVisitEnded
		}
	}
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Path is the live database's path, for the snapshot.
func (s *Store) Path() string { return s.path }

// Sentence is an error whose text is a complete sentence for the person,
// shown exactly as written, full stop included, such as the empty-draft
// error in docs/RECIPES.md.
type Sentence string

func (s Sentence) Error() string { return string(s) }

// now is the time the store stamps on a record: the clock WithClock set,
// or the real time.
func (s *Store) now() string {
	t := time.Now()
	if s.clock != nil {
		t = s.clock()
	}
	return stampTime(t)
}

// WithClock makes the store stamp records with now's time instead of the
// real time. Only cmd/seed uses it, so that a seeded dataset is the same on
// every run.
func (s *Store) WithClock(now func() time.Time) { s.clock = now }

// Counters reports what the database has been doing (sqlitex.Counters).
// Reading it resets the longest transaction.
func (s *Store) Counters() sqlitex.CounterSnapshot { return sqlitex.Counters(s.db) }

// LogCounters logs the database's waits, retries, slow transactions and a
// large WAL every interval until ctx is done (sqlitex.LogEvery).
func (s *Store) LogCounters(ctx context.Context, every time.Duration, log *slog.Logger) {
	sqlitex.LogEvery(ctx, s.db, every, log)
}

// Ready reports whether the database answers and every migration this
// release embeds has run, for the app's readiness check (/readyz).
func (s *Store) Ready(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return err
	}
	sub, _ := fs.Sub(migrations, "migrations")
	return sqlitex.Applied(ctx, s.db, sub)
}

// Jobs returns the job queue kept in the app's database, for work done
// outside a request (see docs/RECIPES.md).
func (s *Store) Jobs(ctx context.Context, o jobs.Options) (*jobs.Queue, error) {
	return jobs.New(ctx, s.db, o)
}

// Lease returns the named lease kept in the app's database, for work that
// must run in one container at a time, such as a scheduled job.
func (s *Store) Lease(ctx context.Context, name string, o lease.Options) (*lease.Lease, error) {
	return lease.New(ctx, s.db, name, o)
}

// WebhookReplay keeps webhook delivery IDs in the app's database, so a
// replayed delivery is refused (see docs/RECIPES.md).
func (s *Store) WebhookReplay(ctx context.Context) (*webhook.SQLiteReplay, error) {
	return webhook.NewSQLiteReplay(ctx, s.db)
}
