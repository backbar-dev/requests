//go:build kittest

package web

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/uppertoe/vps-app-kit/events"
	"github.com/uppertoe/vps-app-kit/teamstore"
	"github.com/uppertoe/vps-app-kit/testkit"
)

// TestQueryPlans measures signed requests on two real team files. Each
// submission also enqueues a notice on the app database. No worker is started.
func TestQueryPlans(t *testing.T) {
	if os.Getenv("PERF_HARNESS") != "1" {
		t.Skip("set PERF_HARNESS=1 to observe Requests' signed journeys")
	}
	s := newServer(t, nativeSite, withNoticeboard(t))
	db, files := s.Store.MatrixStores()
	teams := []testkit.Identity{
		{Team: testkit.TeamA, Email: "member@example.invalid", Roles: []string{"user"}},
		{Team: testkit.TeamB, Email: "member@example.invalid", Roles: []string{"user"}},
	}
	sizes := []int{1000, 7}
	for i, member := range teams {
		seedRequestPlans(t, files, member, sizes[i])
	}

	report, err := testkit.ObserveQueries(t, s.Store.Records(), teams, testkit.PlanOptions{}, func() {
		for _, member := range teams {
			runRequestPlanJourney(t, s, member)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	// Check actual queue commits after capture. An ignored enqueue error in
	// the best-effort noticeboard path must not count as successful coverage.
	for i, member := range teams {
		var queued int
		if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM kit_jobs WHERE kind=? AND tenant=? AND state='queued'", events.JobKind, member.Team).Scan(&queued); err != nil || queued != 1 {
			t.Fatalf("fixture %d queued %d notices, want 1: %v", i+1, queued, err)
		}
		ctx := member.Context(t.Context())
		if err := files.Read(ctx, func(r teamstore.Reader) error {
			var requests, comments, notes, changes int
			if err := r.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM requests), (SELECT count(*) FROM comments), (SELECT count(*) FROM internal_notes), (SELECT count(*) FROM status_changes)").Scan(&requests, &comments, &notes, &changes); err != nil {
				return err
			}
			n := sizes[i]
			if requests != n+1 || comments != n || notes != n || changes != n {
				t.Errorf("fixture %d counts: requests=%d comments=%d notes=%d status changes=%d", i+1, requests, comments, notes, changes)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(report.Teams) != 2 {
		t.Fatalf("observed %d team files, want 2", len(report.Teams))
	}
	if report.Teams[0].Executions != report.Teams[1].Executions {
		t.Errorf("query count changed with fixture size: %d vs %d", report.Teams[0].Executions, report.Teams[1].Executions)
	}
	for i, scope := range append([]testkit.QueryScopeReport{report.App}, report.Teams...) {
		if scope.Executions == 0 || scope.Distinct == 0 {
			t.Errorf("scope %d had no observed statements", i)
		}
		for _, f := range scope.Findings {
			if f.Level == "fail" {
				t.Errorf("scope %d statement %d failed plan classification", i, f.Statement)
			}
		}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("signed journey query counts and plan ordinals (app, large team, small team): %s", encoded)
}

const planVolunteer = "volunteer@example.invalid"

func seedRequestPlans(t *testing.T, files *teamstore.Store, member testkit.Identity, n int) {
	t.Helper()
	ctx := member.Context(t.Context())
	if err := files.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	err := files.Tx(ctx, func(tx *sql.Tx) error {
		const stamp = "2001-01-01T00:00:00.000000000Z"
		for i := 1; i <= n; i++ {
			key := fmt.Sprintf("%026d", i)
			if _, err := tx.ExecContext(ctx, "INSERT INTO requests(id,author_email,author_name,title,body,category,resource,created_at,updated_at) VALUES(?,?,?,'Plan fixture request','Synthetic description','maintenance','ramp',?,?)", key, member.Email, "Member", stamp, stamp); err != nil {
				return err
			}
		}
		for _, statement := range []string{
			"INSERT INTO assignments(request_id,assignee_email) SELECT id,? FROM requests",
			"INSERT INTO comments(id,request_id,author_name,body,created_at) SELECT id,id,?,'Synthetic comment',created_at FROM requests",
			"INSERT INTO internal_notes(id,request_id,author_name,body,created_at) SELECT id,id,?,'Synthetic internal note',created_at FROM requests",
			"INSERT INTO status_changes(id,request_id,author_name,status,created_at) SELECT id,id,?,status,created_at FROM requests",
		} {
			if _, err := tx.ExecContext(ctx, statement, planVolunteer); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func runRequestPlanJourney(t *testing.T, s *testServer, member testkit.Identity) {
	t.Helper()
	volunteer := testkit.Identity{Team: member.Team, Email: planVolunteer, Roles: []string{"user", "volunteer"}}
	admin := testkit.Identity{Team: member.Team, Email: "admin@example.invalid", Roles: []string{"user", "admin"}}
	assigned := "/requests/" + fmt.Sprintf("%026d", 1)
	data := url.Values{"title": {"New plan request"}, "body": {"Private submission"}, "category": {"maintenance"}, "resource": {"ramp"}}
	w := s.request(member, http.MethodPost, "/requests", data, nil)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	assertResponse(t, s.request(member, http.MethodGet, "/requests", nil, nil), 200, "New plan request")
	assertResponse(t, s.request(member, http.MethodGet, path, nil, nil), 200, "Private submission")
	w = s.request(volunteer, http.MethodGet, "/requests", nil, nil)
	assertResponse(t, w, 200, "Plan fixture request")
	assertResponse(t, s.request(volunteer, http.MethodGet, assigned, nil, nil), 200, "Synthetic comment")
	assertResponse(t, s.request(admin, http.MethodGet, "/admin/report", nil, nil), 200, "New plan request")
	assertResponse(t, s.request(admin, http.MethodGet, "/admin"+assigned+"/notes", nil, nil), 200, "Synthetic internal note")
}
