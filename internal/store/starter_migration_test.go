package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/backbar-dev/circuit/sqlitex"
)

// Never initialise Requests in the shared starter file.
func TestStarterNotesRemainSeparate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "CREATE TABLE notes(id INTEGER PRIMARY KEY,body TEXT,created_at TEXT)"); err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-12-13T00:00:00Z"
	if _, err := db.ExecContext(ctx, "INSERT INTO notes(id, body, created_at) VALUES(?, ?, ?)", 17, "starter fixture", stamp); err != nil {
		t.Fatal(err)
	}
	if st, err := Open(ctx, path); err == nil {
		st.Close()
		t.Fatal("opened the starter database")
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name IN ('requests','kit_migrations')").Scan(&n); err != nil || n != 0 {
		t.Fatal("starter schema changed", err)
	}
	var body, created string
	if err := db.QueryRowContext(ctx, "SELECT body, created_at FROM notes WHERE id = ?", 17).Scan(&body, &created); err != nil {
		t.Fatal(err)
	}
	if body != "starter fixture" || created != stamp {
		t.Fatal("starter row changed")
	}
}

// Exercise a campus from before the marker, including its private notes.
func TestCampusReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "campus.db")
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy := history(t, "0001_init.sql", "0001_requests.sql", "0002_request_assignee.sql", "0003_request_attempt.sql")
	if err := sqlitex.Migrate(ctx, db, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO requests(id,author_email,author_name,title,body,category,resource,created_at,updated_at)
		VALUES('request-1','member@example.org','Member','Broken latch','Preserved request','maintenance','','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO internal_notes(id,request_id,author_name,body,created_at)
		VALUES('note-1','request-1','Volunteer','Preserved note','2026-12-10T00:01:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		campus, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var body, note string
		err = campus.db.QueryRowContext(ctx, `SELECT r.body,n.body FROM requests r JOIN internal_notes n
			ON n.request_id=r.id WHERE r.id='request-1' AND n.id='note-1'`).Scan(&body, &note)
		closeErr := campus.Close()
		if err != nil || body != "Preserved request" || note != "Preserved note" {
			t.Fatalf("request %q and note %q after reopening: %v", body, note, err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}

// Even a campus marker is no reason to discard a populated starter table.
func TestCampusWithStarterRowsStaysIntact(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mixed.db")
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlitex.Migrate(ctx, db, history(t, "0000_campus.sql", "0001_init.sql")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO notes(body,created_at) VALUES('rollback fixture','2026-12-15T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if campus, err := Open(ctx, path); err == nil {
		campus.Close()
		t.Fatal("accepted a campus with starter data")
	}
	var body string
	if err := db.QueryRowContext(ctx, `SELECT body FROM notes`).Scan(&body); err != nil || body != "rollback fixture" {
		t.Fatalf("starter note changed: %q, %v", body, err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM kit_migrations`).Scan(&n); err != nil || n != 2 {
		t.Fatal("mixed history changed", n, err)
	}
}

// A starter with the shared migration alone must remain untouched.
func TestMigratedStarterStaysSeparate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "starter.db")
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlitex.Migrate(ctx, db, history(t, "0001_init.sql")); err != nil {
		t.Fatal(err)
	}
	if campus, err := Open(ctx, path); err == nil {
		campus.Close()
		t.Fatal("opened a migrated starter without a campus")
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM kit_migrations").Scan(&n); err != nil || n != 1 {
		t.Fatal("starter migrations changed", err)
	}
}

func history(t *testing.T, files ...string) fstest.MapFS {
	t.Helper()
	partial := fstest.MapFS{}
	for _, name := range files {
		data, err := fs.ReadFile(Migrations(), name)
		if err != nil {
			t.Fatal(err)
		}
		partial[name] = &fstest.MapFile{Data: data}
	}
	return partial
}

// Stop at exactly the point where Notes exists but Requests does not.
func TestInterruptedCampusResumes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "campus.db")
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.Migrate(ctx, db, history(t, "0000_campus.sql", "0001_init.sql")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	campus, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer campus.Close()
	var n int
	if err := campus.db.QueryRowContext(ctx, "SELECT count(*) FROM requests").Scan(&n); err != nil || n != 0 {
		t.Fatalf("expected an empty requests table, got %d, %v", n, err)
	}
}

func TestConcurrentCampusStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campus.db")
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			campus, err := Open(context.Background(), path)
			if err == nil {
				err = campus.Close()
			}
			results <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}
