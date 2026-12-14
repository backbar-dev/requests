//go:build kittest

package store

import (
	"database/sql"
	"github.com/uppertoe/vps-app-kit/teamstore"
)

// MatrixStores exposes the real stores only in Circuit's guarded test build.
// The matrix must inspect the same files as the application, not a substitute.
func (s *Store) MatrixStores() (*sql.DB, *teamstore.Store) { return s.db, s.teams }
