//go:build kittest

package web

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

// planObservation is what one signed journey ran on one campus database.
type planObservation struct {
	Size       int
	Executions int64
	Distinct   int
	Findings   []string
}

// TestQueryPlans measures the same signed journey on two campus databases,
// one holding 1,000 requests and one holding 7. The number of statements may
// not grow with the data, and no statement may read a whole growing table.
// Each run uses its own copy of the app, as each campus does.
func TestQueryPlans(t *testing.T) {
	if os.Getenv("PERF_HARNESS") != "1" {
		t.Skip("set PERF_HARNESS=1 to observe Requests' signed journeys")
	}
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	var report []planObservation
	for _, n := range []int{1000, 7} {
		queries, plans := new(testkit.Queries), new(testkit.Plans)
		s := newServer(t, nativeSite, func(d *Deps) {
			if err := d.Store.ObserveForTest(t.Context(), func(dr driver.Driver) driver.Driver { return plans.Wrap(queries.Wrap(dr)) }); err != nil {
				t.Fatal(err)
			}
		})
		db := s.Store.MatrixDB()
		seedRequestPlans(t, db, member, n)
		plans.Reset()
		before := queries.Count()
		runRequestPlanJourney(t, s, member)
		obs := planObservation{Size: n, Executions: queries.Count() - before, Distinct: plans.Statements()}

		findings, err := testkit.CheckPlans(t.Context(), db, plans, testkit.PlanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range findings {
			obs.Findings = append(obs.Findings, f.Level+" "+f.Table)
			if f.Level == "fail" {
				t.Errorf("fixture of %d: a statement reads the whole of %s: %s [%s] [%s]", n, f.Table, f.Reason, f.SQL, f.Detail)
			}
		}
		// The fixture's own count runs after the plans are read, so it is
		// never recorded as one of the app's statements.
		var requests, comments, notes, changes int
		if err := db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM requests), (SELECT count(*) FROM comments), (SELECT count(*) FROM internal_notes), (SELECT count(*) FROM status_changes)").Scan(&requests, &comments, &notes, &changes); err != nil {
			t.Fatal(err)
		}
		if requests != n+1 || comments != n || notes != n || changes != n {
			t.Errorf("fixture of %d counts: requests=%d comments=%d notes=%d status changes=%d", n, requests, comments, notes, changes)
		}
		if obs.Executions == 0 || obs.Distinct == 0 {
			t.Errorf("fixture of %d: no statements were observed", n)
		}
		report = append(report, obs)
	}
	if report[0].Executions != report[1].Executions {
		t.Errorf("query count changed with fixture size: %d vs %d", report[0].Executions, report[1].Executions)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("signed journey query counts and plan findings (large campus, small campus): %s", encoded)
}

const planVolunteer = "volunteer@example.invalid"

func seedRequestPlans(t *testing.T, db *sql.DB, member testkit.Identity, n int) {
	t.Helper()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const stamp = "2001-01-01T00:00:00.000000000Z"
	for i := 1; i <= n; i++ {
		key := fmt.Sprintf("%026d", i)
		if _, err := tx.ExecContext(ctx, "INSERT INTO requests(id,author_email,author_name,title,body,category,resource,created_at,updated_at) VALUES(?,?,?,'Plan fixture request','Synthetic description','maintenance','ramp',?,?)", key, member.Email, "Member", stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	for _, statement := range []string{
		"INSERT INTO assignments(request_id,assignee_email) SELECT id,? FROM requests",
		"INSERT INTO comments(id,request_id,author_name,body,created_at) SELECT id,id,?,'Synthetic comment',created_at FROM requests",
		"INSERT INTO internal_notes(id,request_id,author_name,body,created_at) SELECT id,id,?,'Synthetic internal note',created_at FROM requests",
		"INSERT INTO status_changes(id,request_id,author_name,status,created_at) SELECT id,id,?,status,created_at FROM requests",
	} {
		if _, err := tx.ExecContext(ctx, statement, planVolunteer); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func runRequestPlanJourney(t *testing.T, s *testServer, member testkit.Identity) {
	t.Helper()
	volunteer := testkit.Identity{Email: planVolunteer, Roles: []string{"user", "volunteer"}}
	admin := testkit.Identity{Email: "admin@example.invalid", Roles: []string{"user", "admin"}}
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
