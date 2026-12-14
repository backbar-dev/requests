package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/uppertoe/vps-app-kit/testkit"
)

func open(t *testing.T) *Store {
	t.Helper()
	t.Setenv("GATEWAY_SENDS_TEAM", "true")
	testkit.SignedIdentity(t, "requests")
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
