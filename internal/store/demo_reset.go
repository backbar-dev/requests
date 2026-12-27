package store

import (
	"context"
	"database/sql"
	_ "embed"
)

// demoRecords is the shared demonstration's fictional club records
// (docs/DEMO.md). Its room enquiries are dated from the moment it runs, so
// they stay in the future.
//
//go:embed demo_reset.sql
var demoRecords string

// demoTables are emptied before the records are loaded, children first.
// They are every table a visitor writes to.
var demoTables = []string{"status_changes", "internal_notes", "comments", "assignments", "requests"}

// ResetDemo replaces every request, comment, internal note, status change
// and assignment with the demonstration's fictional records, in one
// transaction. then runs inside the same transaction, so that the next reset
// is scheduled only if this one commits. Only a copy with DEMO_RESET_EVERY
// set calls it.
func (s *Store) ResetDemo(ctx context.Context, then func(*sql.Tx) error) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		for _, table := range demoTables {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, demoRecords); err != nil {
			return err
		}
		if then != nil {
			return then(tx)
		}
		return nil
	})
}

// HasRequests reports whether the database holds any request.
func (s *Store) HasRequests(ctx context.Context) (bool, error) {
	var any bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM requests)").Scan(&any)
	return any, err
}
