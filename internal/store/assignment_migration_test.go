package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/uppertoe/vps-app-kit/sqlitex"
)

func TestAssignmentMigrationPreservesExistingPilotRows(t *testing.T) {
	ctx := context.Background()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "team.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first, err := fs.ReadFile(TeamMigrations(), "0001_requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.Migrate(ctx, db, fstest.MapFS{"0001_requests.sql": {Data: first}}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"assigned", "unassigned"} {
		if _, err := db.Exec(`INSERT INTO requests(id,author_email,author_name,title,body,category,resource,created_at,updated_at) VALUES(?,'member@example.org','Member','A request','Preserved body','maintenance','','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z')`, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("INSERT INTO assignments(request_id,assignee_email) VALUES('assigned','worker@example.org')"); err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.Migrate(ctx, db, TeamMigrations()); err != nil {
		t.Fatal(err)
	}
	var assigned, body string
	var unset bool
	if err := db.QueryRow("SELECT assignee_email,body FROM requests WHERE id='assigned'").Scan(&assigned, &body); err != nil {
		t.Fatal(err)
	}
	if assigned != "worker@example.org" || body != "Preserved body" {
		t.Fatalf("migrated row %q %q", assigned, body)
	}
	if err := db.QueryRow("SELECT assignee_email IS NULL FROM requests WHERE id='unassigned'").Scan(&unset); err != nil {
		t.Fatal(err)
	}
	if !unset {
		t.Fatal("unassigned row acquired an assignee")
	}
	if err := sqlitex.Migrate(ctx, db, TeamMigrations()); err != nil {
		t.Fatal(err)
	}
	// An older pilot still writes assignments. A rolling replacement or
	// rollback must not leave an old volunteer authorised in the root row.
	for _, step := range []struct{ query, want string }{
		{"UPDATE assignments SET assignee_email='next@example.org' WHERE request_id='assigned'", "next@example.org"},
		{"DELETE FROM assignments WHERE request_id='assigned'", ""},
		{"INSERT INTO assignments(request_id,assignee_email) VALUES('assigned','last@example.org')", "last@example.org"},
	} {
		if _, err := db.Exec(step.query); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT coalesce(assignee_email,'') FROM requests WHERE id='assigned'").Scan(&assigned); err != nil {
			t.Fatal(err)
		}
		if assigned != step.want {
			t.Fatalf("older writer left assignee %q, want %q", assigned, step.want)
		}
	}

}
