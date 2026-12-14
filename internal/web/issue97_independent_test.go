package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	app "github.com/backbar-dev/requests"
	"github.com/uppertoe/vps-app-kit/manifest"
	"github.com/uppertoe/vps-app-kit/ownership"
	"github.com/uppertoe/vps-app-kit/testkit"
)

// Independently authored for Circuit #97. Only the existing signed, in-process
// transport and temporary database setup are shared with the app's tests.
// All requests below are ordinary forms and reads using valid test identities.
func TestIssue97AssignmentLifecycle(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "sender97@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "triage97@example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	workers := []testkit.Identity{
		{Email: "worker97a@example.invalid", Roles: []string{"user", "volunteer"}, Team: testkit.TeamA},
		{Email: "worker97b@example.invalid", Roles: []string{"user", "volunteer"}, Team: testkit.TeamA},
	}
	type record struct{ path, title, body, comment string }
	records := []record{
		{title: "Issue97 ramp repair", body: "Synthetic ramp work detail", comment: "Synthetic ramp conversation"},
		{title: "Issue97 shed repair", body: "Synthetic shed work detail", comment: "Synthetic shed conversation"},
		{title: "Issue97 trolley repair", body: "Synthetic trolley work detail", comment: "Synthetic trolley conversation"},
	}
	status := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("ordinary request returned status %d; want %d", w.Code, want)
		}
	}
	post := func(who testkit.Identity, path string, values url.Values) {
		t.Helper()
		status(s.request(who, http.MethodPost, path, values, nil), http.StatusSeeOther)
	}
	for i := range records {
		r := &records[i]
		w := s.request(member, http.MethodPost, "/requests", url.Values{
			"title": {r.title}, "body": {r.body}, "category": {"maintenance"},
		}, nil)
		status(w, http.StatusSeeOther)
		r.path, _, _ = strings.Cut(w.Header().Get("Location"), "?")
		if !strings.HasPrefix(r.path, "/requests/") || len(strings.TrimPrefix(r.path, "/requests/")) != 26 {
			t.Fatal("creation did not return a request record path")
		}
		post(member, r.path+"/comments", url.Values{"body": {r.comment}})
		post(admin, r.path+"/progress", url.Values{"status": {"in_progress"}})
	}
	assign := func(i int, email string) {
		t.Helper()
		post(admin, "/admin"+records[i].path+"/triage", url.Values{
			"category": {"maintenance"}, "priority": {"normal"}, "assignee": {email},
		})
	}
	// Check both the list's filtering and each actual request/child timeline.
	// This would not pass merely by authorising a separate assignment resource.
	view := func(who testkit.Identity, visible ...int) {
		t.Helper()
		allowed := map[int]bool{}
		for _, i := range visible {
			allowed[i] = true
		}
		list := s.request(who, http.MethodGet, "/requests", nil, nil)
		status(list, http.StatusOK)
		for i, r := range records {
			if strings.Contains(list.Body.String(), r.title) != allowed[i] {
				t.Errorf("list visibility for synthetic record %d does not match its assignment", i)
			}
			thread := s.request(who, http.MethodGet, r.path, nil, nil)
			want := http.StatusNotFound
			if allowed[i] {
				want = http.StatusOK
			}
			status(thread, want)
			for _, marker := range []string{r.title, r.body, r.comment, `class="timeline-status"`} {
				if strings.Contains(thread.Body.String(), marker) != allowed[i] {
					t.Errorf("request %d parent/child visibility mismatch for %q", i, marker)
				}
			}
		}
	}
	t.Log("no_assignment_means_no_worker_records")
	{
		view(workers[0])
		view(workers[1])
		view(member, 0, 1, 2)
		view(admin, 0, 1, 2)
	}
	assign(0, workers[0].Email)
	assign(1, workers[1].Email)
	t.Log("same_role_distinct_assigned_records")
	{
		view(workers[0], 0)
		view(workers[1], 1)
		for i, who := range workers {
			post(who, records[i].path+"/comments", url.Values{"body": {"Synthetic worker update"}})
		}
	}
	assign(0, workers[1].Email)
	t.Log("reassignment_moves_existing_parent_and_children")
	{
		view(workers[0])
		view(workers[1], 0, 1)
		// A routine stale form from the former assignee must not append a child
		// or advance status. The new assignee continues the ordinary workflow.
		status(s.request(workers[0], http.MethodPost, records[0].path+"/comments", url.Values{"body": {"Former assignment update"}}, nil), http.StatusNotFound)
		status(s.request(workers[0], http.MethodPost, records[0].path+"/progress", url.Values{"status": {"resolved"}}, nil), http.StatusNotFound)
		before := s.request(admin, http.MethodGet, records[0].path, nil, nil)
		status(before, http.StatusOK)
		if strings.Contains(before.Body.String(), "Former assignment update") || !strings.Contains(before.Body.String(), `data-request-status="in_progress"`) {
			t.Fatal("a former assignee changed the parent or its children")
		}
		post(workers[1], records[0].path+"/comments", url.Values{"body": {"New assignment update"}})
		post(workers[1], records[0].path+"/progress", url.Values{"status": {"resolved"}})
		after := s.request(workers[1], http.MethodGet, records[0].path, nil, nil)
		status(after, http.StatusOK)
		for _, marker := range []string{"New assignment update", `data-request-status="resolved"`, "changed the status to Resolved."} {
			if !strings.Contains(after.Body.String(), marker) {
				t.Errorf("new assignee's ordinary child update missing: %q", marker)
			}
		}
	}
	assign(0, "")
	t.Log("removal_retains_unrelated_assignment_and_owner_access")
	{
		view(workers[0])
		view(workers[1], 1)
		view(member, 0, 1, 2)
		view(admin, 0, 1, 2)
		status(s.request(workers[1], http.MethodPost, records[0].path+"/comments", url.Values{"body": {"Removed assignment update"}}, nil), http.StatusNotFound)
		thread := s.request(member, http.MethodGet, records[0].path, nil, nil)
		status(thread, http.StatusOK)
		if strings.Contains(thread.Body.String(), "Removed assignment update") || !strings.Contains(thread.Body.String(), "New assignment update") {
			t.Fatal("assignment removal changed the historical conversation or allowed a new worker comment")
		}
	}
}

func TestIssue97DeclarationAndGeneratedRecordsPage(t *testing.T) {
	testkit.SkipInMutationRun(t)
	m, err := app.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]manifest.Record{}
	for _, r := range m.Records {
		rows[r.Table] = r
	}
	r, ok := rows["requests"]
	if !ok || r.Assignee == nil || r.Assignee.Column != "assignee_email" || r.Assignee.Role != "volunteer" || r.Owner != "author_email" || r.Read != "managed:admin" || r.Change != r.Read {
		t.Fatal("request records do not declare the expected owner/admin/assigned-volunteer rule")
	}
	if _, exists := rows["assignments"]; exists {
		t.Fatal("the old assignment resource is still declared as separate authority")
	}
	for _, name := range []string{"comments", "status_changes"} {
		r, ok := rows[name]
		if !ok || r.ChildOf != "requests" || r.Parent != "request_id" || r.Read != "" || r.Change != "" {
			t.Errorf("%s does not inherit the actual request record's access", name)
		}
	}
	page := ownership.Page(m)
	stored, err := os.ReadFile("../../design-docs/records.md")
	if err != nil {
		t.Fatal(err)
	}
	if page != string(stored) {
		t.Fatal("committed records page differs from the released Circuit generator")
	}
	for _, line := range strings.Split(page, "\n") {
		if strings.Contains(line, "(`requests`)") && !strings.Contains(line, "Volunteer role see only records assigned to them") {
			t.Error("requests documentation omits assignment restriction")
		}
	}
	for _, fragment := range []string{
		"| Requests (`requests`) | Everyone with the Administrator role. Others with the Volunteer role see only records assigned to them. Other members see their own.",
		"| Comments (`comments`) | Everyone who can read its request | Everyone who can change its request |",
		"| Status changes (`status_changes`) | Everyone who can read its request | Everyone who can change its request |",
	} {
		if !strings.Contains(page, fragment) {
			t.Errorf("generated records page omits the assignment/child path: %q", fragment)
		}
	}
}
