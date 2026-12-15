//go:build kittest

package web

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
	app "github.com/backbar-dev/requests"
	"github.com/backbar-dev/requests/internal/store"
)

func TestRequestsAccessMatrix(t *testing.T) {
	s := newServer(t, nativeSite)
	m, err := app.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	db := s.Store.MatrixDB()
	o := testkit.Options{Manifest: m, Handler: s.Handler, DB: db, Origin: origin, Signer: s.signer}
	// Every fixture is written to the installation's one database, the
	// file the app reads.
	inTx := func(t *testing.T, fn func(*sql.Tx) error) error {
		t.Helper()
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	o.Seed = func(t *testing.T, table string, who testkit.Identity, marker string) string {
		key := store.NewIDForTest()
		err := inTx(t, func(tx *sql.Tx) error {
			switch table {
			case "requests":
				_, err := tx.Exec(`INSERT INTO requests(id,author_email,author_name,title,body,category,resource,created_at,updated_at) VALUES(?,?,?, ?,?,'maintenance','','2026-12-10T00:00:00.000000000Z','2026-12-10T00:00:00.000000000Z')`, key, who.Email, who.Email, marker, marker)
				return err
			default:
				t.Fatalf("unknown matrix table %s", table)
				return nil
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	o.SeedUnder = func(t *testing.T, table, parent string, who testkit.Identity, marker string) string {
		key := store.NewIDForTest()
		err := inTx(t, func(tx *sql.Tx) error {
			var err error
			switch table {
			case "comments":
				_, err = tx.Exec("INSERT INTO comments(id,request_id,author_name,body,created_at) VALUES(?,?,?,?,'2026-12-10T00:00:00.000000000Z')", key, parent, who.Email, marker)
			case "internal_notes":
				_, err = tx.Exec("INSERT INTO internal_notes(id,request_id,author_name,body,created_at) VALUES(?,?,?,?,'2026-12-10T00:00:00.000000000Z')", key, parent, who.Email, marker)
			case "status_changes":
				_, err = tx.Exec("INSERT INTO status_changes(id,request_id,author_name,status,created_at) VALUES(?,?,?,'submitted','2026-12-10T00:00:00.000000000Z')", key, parent, marker)
			default:
				t.Fatalf("unknown child %s", table)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	o.State = func(t *testing.T, table, key string, who testkit.Identity, state string) {
		if table != "requests" {
			t.Fatalf("unexpected state table %s", table)
		}
		if err := inTx(t, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE requests SET status=? WHERE id=?", state, key)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) func() *http.Request {
		return func() *http.Request { return httptest.NewRequest("GET", origin+path, nil) }
	}
	record := func(prefix, suffix string) func(string) *http.Request {
		return func(key string) *http.Request { return get(prefix + key + suffix)() }
	}
	post := func(path string, v url.Values) *http.Request {
		r := httptest.NewRequest("POST", origin+path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return r
	}
	testkit.Run(t, "../../design-docs/access-matrix.md", o, map[string]testkit.Action{
		"request.list": testkit.List("requests", get("/requests")),
		"request.read": testkit.OnRecord("requests", record("/requests/", "")),
		"request.create": testkit.Create("requests", func(marker string) *http.Request {
			return post("/requests", url.Values{"title": {marker}, "body": {marker}, "category": {"maintenance"}})
		}),
		"comment.create": testkit.CreateUnder("comments", func(key, marker string) *http.Request {
			return post("/requests/"+key+"/comments", url.Values{"body": {marker}})
		}),
		"request.confirm": testkit.OnRecord("requests", func(key string) *http.Request { return post("/requests/"+key+"/confirm", nil) }).In("resolved"),
		"request.triage": testkit.OnRecord("requests", func(key string) *http.Request {
			return post("/admin/requests/"+key+"/triage", url.Values{"category": {"maintenance"}, "priority": {"normal"}, "assignee": {"worker@example.org"}})
		}),
		"request.progress": testkit.OnRecord("requests", func(key string) *http.Request {
			return post("/requests/"+key+"/progress", url.Values{"status": {"in_progress"}})
		}),
		"request.inbox": testkit.List("requests", get("/admin")),
		"note.read":     testkit.OnRecord("requests", record("/admin/requests/", "/notes")),
		"note.create": testkit.CreateUnder("internal_notes", func(key, marker string) *http.Request {
			return post("/admin/requests/"+key+"/notes", url.Values{"body": {marker}})
		}),
		"request.report": testkit.List("requests", get("/admin/report")),
	})

	// These rows also constrain which request the displayed entries belong to.
	t.Run("note.read/parent", matrixInternalNotesStayWithTheirRequest)
	t.Run("request.read/status-parent", matrixStatusChangesStayWithTheirRequest)
}
