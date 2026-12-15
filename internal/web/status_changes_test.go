//go:build kittest

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func matrixStatusChangesStayWithTheirRequest(t *testing.T) {
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}

	const changedBody = "The first trolley needs attention."
	const siblingBody = "The second trolley needs attention."
	submit := func(who testkit.Identity, body string) string {
		t.Helper()
		form := url.Values{"title": {"Trolley maintenance"}, "body": {body}, "category": {"maintenance"}}
		w := s.request(who, http.MethodPost, "/requests", form, nil)
		assertResponse(t, w, http.StatusSeeOther, "")
		path, saved, _ := strings.Cut(w.Header().Get("Location"), "?")
		id, ok := strings.CutPrefix(path, "/requests/")
		if !ok || !queueID(id) || saved != "saved=submitted" {
			t.Fatalf("unexpected submission location %q", w.Header().Get("Location"))
		}
		return path
	}
	changed, sibling := submit(member, changedBody), submit(member, siblingBody)
	if changed == sibling {
		t.Fatal("the two submissions must have distinct request paths")
	}

	for _, next := range []string{"in_progress", "resolved"} {
		w := s.request(committee, http.MethodPost, changed+"/progress", url.Values{"status": {next}}, nil)
		assertResponse(t, w, http.StatusSeeOther, "")
		if location := w.Header().Get("Location"); location != changed+"?saved=status" {
			t.Fatalf("%s redirected to %q", next, location)
		}
	}

	foreignMember, foreignAdmin := member, committee
	foreignMember.Team, foreignAdmin.Team = testkit.TeamB, testkit.TeamB
	const foreignBody = "The other club needs a wheel."
	foreign := submit(foreignMember, foreignBody)
	assertResponse(t, s.request(foreignAdmin, http.MethodPost, foreign+"/progress", url.Values{"status": {"in_progress"}}, nil), http.StatusSeeOther, "")

	const progress = "changed the status to In progress."
	const resolved = "changed the status to Resolved."
	const statusEntry = `class="timeline-status"`
	for _, reader := range []testkit.Identity{member, committee} {
		selected := s.request(reader, http.MethodGet, changed, nil, nil)
		assertResponse(t, selected, http.StatusOK, changedBody)
		assertResponse(t, selected, http.StatusOK, `data-request-status="resolved"`)
		body := selected.Body.String()
		if strings.Count(body, statusEntry) != 2 || strings.Count(body, progress) != 1 ||
			strings.Count(body, resolved) != 1 || strings.Index(body, progress) >= strings.Index(body, resolved) {
			t.Fatalf("roles %v should see exactly two ordered status changes on the updated request", reader.Roles)
		}
		assertAbsent(t, selected, siblingBody, foreignBody)
		assertResponse(t, s.request(reader, http.MethodGet, foreign, nil, nil), http.StatusNotFound, "")
		readerB := reader
		readerB.Team = testkit.TeamB
		assertResponse(t, s.request(readerB, http.MethodGet, changed, nil, nil), http.StatusNotFound, "")
		local := s.request(readerB, http.MethodGet, foreign, nil, nil)
		assertResponse(t, local, http.StatusOK, foreignBody)
		assertResponse(t, local, http.StatusOK, progress)
		assertAbsent(t, local, resolved, changedBody, siblingBody)
		if strings.Count(local.Body.String(), statusEntry) != 1 {
			t.Fatal("expected one status change for the second team")
		}

		other := s.request(reader, http.MethodGet, sibling, nil, nil)
		assertResponse(t, other, http.StatusOK, siblingBody)
		assertResponse(t, other, http.StatusOK, `data-request-status="submitted"`)
		assertAbsent(t, other, changedBody, statusEntry, progress, resolved)
	}
}
