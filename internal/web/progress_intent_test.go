//go:build kittest

package web

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/requests/internal/store"
)

func TestProgressIntent(t *testing.T) {
	for _, mode := range []string{"disabled", "eligible", "ineligible", "insert failure"} {
		t.Run(mode, func(t *testing.T) { checkProgressIntent(t, mode) })
	}
}

func checkProgressIntent(t *testing.T, mode string) {
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	db := s.Store.MatrixDB()
	var seen store.ObservedProgress
	calls := 0
	// A connection-local integer only. No payload, dispatcher or persistent schema.
	// The database has one connection, so the temporary probe table is
	// the one the app's own transaction writes to.
	dbTx := func(fn func(*sql.Tx) error) {
		t.Helper()
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := fn(tx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if mode != "disabled" {
		s.Store.ObserveProgressForTest(func(c context.Context, tx *sql.Tx, ch store.ObservedProgress) error {
			calls++
			seen = ch
			id, ok := gateway.From(c)
			if !ok || id.Email != admin.Email {
				t.Error("wrong transaction identity")
				return errors.New("identity")
			}
			if mode == "ineligible" {
				return nil
			}
			_, err := tx.ExecContext(c, "INSERT INTO temp.probe VALUES(1)")
			if mode == "insert failure" {
				var n int
				if err == nil || !strings.Contains(err.Error(), "probe refused") || tx.QueryRowContext(c, "SELECT count(*) FROM temp.probe").Scan(&n) != nil || n != 1 {
					t.Error("insertion failure did not leave a provisional marker")
				}
			}
			return err
		})
	}
	submit := func(body string) string {
		t.Helper()
		w := s.request(member, "POST", "/requests", url.Values{"title": {"Trolley"}, "category": {"maintenance"}, "resource": {"ramp"}, "body": {body}}, nil)
		path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
		if w.Code != 303 || !strings.HasPrefix(path, "/requests/") {
			t.Fatal("submission")
		}
		return path
	}
	one, two := submit("Front wheel"), submit("Rear wheel")
	if one == two {
		t.Fatal("same destination")
	}
	first := strings.TrimPrefix(one, "/requests/")
	second := strings.TrimPrefix(two, "/requests/")
	// The app starts no job queue, so the queue's table may not exist; an
	// absent table holds no job.
	jobs := func() int {
		var n int
		if e := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='kit_jobs'").Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			return 0
		}
		if e := db.QueryRow("SELECT count(*) FROM kit_jobs").Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	dbTx(func(tx *sql.Tx) error {
		if _, e := tx.Exec("CREATE TEMP TABLE probe(marker INTEGER)"); e != nil {
			return e
		}
		if mode == "insert failure" {
			// FAIL keeps this statement's row until the outer transaction rolls back.
			_, e := tx.Exec("CREATE TEMP TRIGGER broken AFTER INSERT ON probe BEGIN SELECT RAISE(FAIL,'probe refused'); END")
			return e
		}
		return nil
	})
	before := jobs()
	if s.request(admin, "POST", two+"/comments", url.Values{"body": {"We have the repair kit."}}, nil).Code != 303 {
		t.Fatal("reply")
	}
	check := func(status string, changes, markers int) {
		t.Helper()
		dbTx(func(tx *sql.Tx) error {
			var n int
			if e := tx.QueryRow("SELECT count(*) FROM temp.probe").Scan(&n); e != nil {
				return e
			}
			if n != markers {
				t.Errorf("committed markers %d", n)
			}
			if e := tx.QueryRow("SELECT count(*) FROM status_changes").Scan(&n); e != nil {
				return e
			}
			if n != changes {
				t.Errorf("audit rows %d", n)
			}
			if changes == 1 && mode != "disabled" {
				if e := tx.QueryRow("SELECT count(*) FROM status_changes WHERE id=? AND request_id=? AND status=?", seen.ChangeID, second, status).Scan(&n); e != nil {
					return e
				}
				if n != 1 {
					t.Error("callback does not identify the committed transition")
				}
			}
			if e := tx.QueryRow("SELECT count(*) FROM requests WHERE (id=? AND status='submitted') OR (id=? AND status=?)", first, second, status).Scan(&n); e != nil {
				return e
			}
			if n != 2 {
				t.Error("wrong request status")
			}
			return nil
		})
		if jobs() != before {
			t.Fatal("unexpected app job")
		}
		for _, path := range []string{one, two} {
			want := store.Submitted
			if path == two {
				want = status
			}
			w := s.request(member, "GET", path, nil, nil)
			b := w.Body.String()
			if w.Code != 200 || !strings.Contains(b, `data-request-status="`+want+`"`) || strings.Contains(b, "We have the repair kit.") != (path == two) {
				t.Fatal("member thread mismatch")
			}
		}
	}
	check(store.Submitted, 0, 0)
	if calls != 0 {
		t.Fatal("submission or reply created intent")
	}
	w := s.request(admin, "POST", two+"/progress", url.Values{"status": {store.InProgress}}, nil)
	if mode == "disabled" {
		if calls != 0 {
			t.Fatal("callback enabled")
		}
	} else if calls != 1 || seen.RequestID != second || seen.Recipient != member.Email || seen.ChangeID == "" || seen.From != store.Submitted || seen.To != store.InProgress {
		t.Fatal("incorrect transition binding")
	}
	if mode == "insert failure" {
		if w.Code != 500 {
			t.Fatalf("failure returned %d", w.Code)
		}
		check(store.Submitted, 0, 0)
		return
	}
	if w.Code != 303 {
		t.Fatalf("progress returned %d", w.Code)
	}
	markers := 0
	if mode == "eligible" {
		markers = 1
	}
	check(store.InProgress, 1, markers)
}
