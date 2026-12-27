package store

import (
	"context"
	"errors"
	"strings"
)

// Only the reset operator creates this singleton in the prepared demo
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
