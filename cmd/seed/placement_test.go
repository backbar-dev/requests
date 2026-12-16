//go:build perf && (kitseed || kittest)

package main

import (
	"bytes"

	"os"
	"path/filepath"
	"testing"

	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"
)

func TestDatabasePlacement(t *testing.T) {

	t.Setenv("GATEWAY_ASSERTION", "enforce")
	ctx := t.Context()
	root := t.TempDir()
	dest := filepath.Join(root, "run")
	cache := filepath.Join(root, "3-1.db")
	plan := seed.DefaultPlan(3)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(run(ctx, "3", 1, root, "", dest))
	read := func(path string) []byte { t.Helper(); b, err := os.ReadFile(path); must(err); return b }
	before := read(cache)
	path := filepath.Join(dest, "app.db")
	db, err := sqlitex.Open(path)
	must(err)
	var n int
	must(db.QueryRow("SELECT count(*) FROM requests").Scan(&n))
	if n != 3 {
		t.Fatalf("database rows: %d", n)
	}
	must(db.Close())

	must(verify(ctx, dest, plan))
	db, err = sqlitex.Open(path)
	must(err)
	_, err = db.Exec("DELETE FROM requests")
	must(err)
	must(db.Close())
	if err := run(ctx, "3", 1, root, "", dest); err == nil {
		t.Fatal("overwrote a run")
	}
	must(run(ctx, "3", 1, root, "", filepath.Join(root, "second")))
	if !bytes.Equal(before, read(cache)) {
		t.Fatal("run modified the cache")
	}
	db, err = sqlitex.Open(path)
	must(err)
	must(db.QueryRow("SELECT count(*) FROM requests").Scan(&n))
	must(db.Close())
	if n != 0 {
		t.Fatal("existing database replaced")
	}

	// Exercise the bulk writer on the tiny empty database without running a load.
	must(bulk(ctx, path, plan))
	must(verify(ctx, dest, plan))
	a, err := checksum(ctx, path)
	must(err)
	b, err := checksum(ctx, cache)
	must(err)
	if a != b {
		t.Fatal("bulk and store differ")
	}
}
