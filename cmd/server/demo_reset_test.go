package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/jobs"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/requests/internal/store"
)

func TestNextDemoResetIsTheNextUTCBoundary(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for now, want := range map[string]string{
		"2026-12-17T09:30:00Z": "2026-12-17T12:00:00Z",
		"2026-12-17T12:00:00Z": "2026-12-18T00:00:00Z",
		"2026-12-17T23:59:59Z": "2026-12-18T00:00:00Z",
		// Melbourne's 9.30 pm is 10.30 am UTC.
		"2026-12-17T21:30:00+11:00": "2026-12-17T12:00:00Z",
	} {
		if got := nextDemoReset(at(now), 12*time.Hour); !got.Equal(at(want)) {
			t.Errorf("after %s: %s, want %s", now, got.Format(time.RFC3339), want)
		}
	}
}

// Two containers that share a database during a deploy schedule each reset
// once, and a new database is reset at once.
func TestScheduleDemoResetQueuesEachResetOnce(t *testing.T) {
	ctx := context.Background()
	testkit.SignedIdentity(t, "requests")
	path := filepath.Join(t.TempDir(), "app.db")
	now := func() time.Time { return time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC) }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		st, err := store.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		q, err := st.Jobs(ctx, jobs.Options{Log: log})
		if err != nil {
			t.Fatal(err)
		}
		if err := scheduleDemoReset(ctx, st, q, 12*time.Hour, now, log); err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT idem_key FROM kit_jobs WHERE kind = ? ORDER BY idem_key`, demoResetKind)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for rows.Next() {
		var k string
		rows.Scan(&k)
		keys = append(keys, k)
	}
	want := []string{
		demoResetKey(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)),  // at once: the database is new
		demoResetKey(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)), // the next boundary
	}
	if len(keys) != 2 || keys[0] != want[0] || keys[1] != want[1] {
		t.Fatalf("queued %q, want %q", keys, want)
	}
}
