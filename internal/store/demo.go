package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/backbar-dev/circuit/ownership"
)

// Only demo preparation creates this singleton in a new demonstration
// database. It is not part of the schema of a normal installation.
const readGeneration = `SELECT value FROM demo_generation
	WHERE id = 1 AND typeof(value) = 'text'
	AND (SELECT count(*) FROM demo_generation) = 1`

var ErrVisitEnded = errors.New("the demonstration has been reset")

// ForDemo binds this serving copy to the prepared dataset. Starting a
// second container or restarting the first must not change the value.
func (s *Store) ForDemo(ctx context.Context) (*Store, error) {
	var value string
	if s == nil || s.db.QueryRowContext(ctx, readGeneration).Scan(&value) != nil ||
		len(value) != 32 || strings.Trim(value, "0123456789abcdef") != "" {
		return nil, errors.New("prepare a fresh demo generation in the demonstration database before starting Requests")
	}
	demo := *s
	demo.demoGeneration = value
	return &demo, nil
}

// DemoGeneration is empty for ordinary installations and route generation.
func (s *Store) DemoGeneration() string {
	if s == nil {
		return ""
	}
	return s.demoGeneration
}

// DemoGenerationCurrent verifies that a cached demo answer still belongs
// to the dataset in this database.
func (s *Store) DemoGenerationCurrent(ctx context.Context) bool {
	var current string
	return s.demoGeneration != "" && s.db.QueryRowContext(ctx, readGeneration).Scan(&current) == nil && current == s.demoGeneration
}

// Budget 24 KiB per request (including its assignment), 14 KiB per
// comment or note, and 4 KiB per status change. These estimates allow for
// four-byte UTF-8 text, overflow pages, and indexes on a fresh demo SQLite
// database. Together the row budgets use about 16 MiB, leaving room for
// other tables and SQLite overhead.
var (
	demoRequests = demoQuota{`SELECT count(*) FROM requests`, 250}
	demoComments = demoQuota{`SELECT count(*) FROM comments`, 400}
	demoNotes    = demoQuota{`SELECT count(*) FROM internal_notes`, 200}
	demoChanges  = demoQuota{`SELECT count(*) FROM status_changes`, 500}
)

const (
	demoNameBytes    = 1024
	demoAddressBytes = 254
	demoAttemptBytes = 64
)

var (
	ErrDemoFull     = Sentence("The shared demonstration has reached its storage limit. Try again after it resets.")
	ErrDemoMetadata = Sentence("These details are too long for the shared demonstration.")
)

type demoQuota struct {
	count string
	limit int
}

func (s *Store) checkDemoRoom(ctx context.Context, tx *sql.Tx, quota demoQuota, name string) error {
	if s.demoGeneration == "" {
		return nil
	}
	if len(name) > demoNameBytes {
		return ErrDemoMetadata
	}
	var count int
	if err := tx.QueryRowContext(ctx, quota.count).Scan(&count); err != nil {
		return err
	}
	if count >= quota.limit {
		return ErrDemoFull
	}
	return nil
}

// Preserve the result for a missing parent when a refused write would
// otherwise have changed no rows under the caller's ownership predicate.
func demoParentRefusal(ctx context.Context, tx *sql.Tx, where string, args []any, refusal error) error {
	var sentence Sentence
	if !errors.As(refusal, &sentence) {
		return refusal
	}
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM requests WHERE `+where, args...).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ownership.ErrNotFound
	}
	if err != nil {
		return err
	}
	return refusal
}
