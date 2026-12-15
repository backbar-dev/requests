//go:build kittest

package store

import (
	"context"
	"database/sql"
)

type ObservedProgress = progressChange

// ObserveProgressForTest installs an instance-local probe before the fixture
// handles requests. No writer, queue, configuration or delivery is enabled.
func (s *Store) ObserveProgressForTest(f func(context.Context, *sql.Tx, ObservedProgress) error) {
	s.observeProgress = f
}
