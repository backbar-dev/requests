package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/backbar-dev/circuit/jobs"
	"github.com/backbar-dev/circuit/lease"
	"github.com/backbar-dev/circuit/sqlitex"

	app "github.com/backbar-dev/requests"
)

// ErrDemoExists lets a serving process reuse a database. The offline
// command must instead refuse it, without even opening SQLite.
var ErrDemoExists = errors.New("the demonstration database already exists")

// PrepareDemoData builds a closed database next to its final path. Only the
// app's reserved .demo-new files may be replaced after an interrupted build.
func PrepareDemoData(ctx context.Context, path string) (err error) {
	// Circuit puts the path in a file: URI. Keep it a literal file name.
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "?#%") {
		return errors.New("SQLITE_PATH must be a clean absolute path without ?, # or %")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()

	// Two first starts can overlap. Lock the directory itself so a crash
	// releases the lock and leaves no lock file to clear on the next start.
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("SQLITE_PATH must point to a regular file")
		}
		return ErrDemoExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := checkSideFiles(path); err != nil {
		return err
	}

	stage := path + ".demo-new"
	if err := clearDemoStage(stage); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, clearDemoStage(stage)) }()
	if err := buildDemoData(ctx, stage); err != nil {
		return err
	}
	if err := checkSideFiles(stage); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Publish atomically without replacing even a concurrent creator's file.
	return os.Link(stage, path)
}

func checkSideFiles(path string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			return errors.New("unexpected SQLite side file for " + path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func clearDemoStage(stage string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		name := stage + suffix
		info, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("unexpected demonstration staging file " + name)
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func buildDemoData(ctx context.Context, path string) (err error) {
	s, err := Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	if _, err := s.Lease(ctx, "snapshot", lease.Options{}); err != nil {
		return err
	}
	if _, err := s.Jobs(ctx, jobs.Options{}); err != nil {
		return err
	}
	// The embedded fixture owns its transaction. Only this brand-new
	// temporary database can reach it. No caller can supply SQL or records.
	if _, err := s.db.ExecContext(ctx, app.DemoRequests()); err != nil {
		return err
	}
	var seed [16]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE demo_generation (
		id INTEGER PRIMARY KEY CHECK (id = 1), value TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO demo_generation (id,value) VALUES (1,?)`, hex.EncodeToString(seed[:])); err != nil {
		return err
	}
	if _, err := s.ForDemo(ctx); err != nil {
		return err
	}
	var complete bool
	if err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM requests) = 6 AND
		(SELECT count(*) FROM requests WHERE author_email = 'member@example.com') = 5 AND
		(SELECT count(*) FROM comments) = 4 AND
		(SELECT count(*) FROM internal_notes) = 1 AND
		(SELECT count(*) FROM status_changes) = 6 AND
		NOT EXISTS (SELECT 1 FROM assignments) AND
		NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check)`).Scan(&complete); err != nil {
		return err
	}
	if !complete {
		return errors.New("unexpected records in the new demonstration database")
	}
	return sqlitex.Check(ctx, s.db)
}
