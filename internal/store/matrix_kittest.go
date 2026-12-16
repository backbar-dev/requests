//go:build kittest

package store

import (
	"context"
	"database/sql"
	"database/sql/driver"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/sqlitex"

	app "github.com/backbar-dev/requests"
)

// MatrixDB exposes the installation's one database only in Circuit's guarded
// test build. The matrix must inspect the same file as the application, not
// a substitute.
func (s *Store) MatrixDB() *sql.DB { return s.db }

// NewIDForTest returns a record key in the same form the store writes, so a
// matrix fixture seeds records the app could have written itself.
func NewIDForTest() string { return newID() }

// ObserveForTest reopens the store's database, which Open has already
// checked and migrated, with the SQLite driver passed through wrap, so a test
// can count or record every statement the app runs (testkit.Queries,
// testkit.Plans). The ownership policy is rebuilt on the new handle. Call it
// before the router is built.
func (s *Store) ObserveForTest(ctx context.Context, wrap func(driver.Driver) driver.Driver) error {
	db, err := sqlitex.OpenWith(s.path, wrap)
	if err != nil {
		return err
	}
	m, err := app.Manifest()
	if err != nil {
		db.Close()
		return err
	}
	own, err := ownership.New(ctx, db, m)
	if err != nil {
		db.Close()
		return err
	}
	s.db.Close()
	s.db, s.own = db, own
	return nil
}
