package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestWithheldCSV(t *testing.T) {
	testkit.SkipInMutationRun(t)
	server := newServer(t, nativeSite, func(deps *Deps) {
		deps.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	})
	member := testkit.Identity{Email: "sender-a@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "reviewer@example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	otherAdmin := admin
	otherAdmin.Team = testkit.TeamB

	const submitted = `Repair, "contact" title-only@example.invalid`
	const submittedMarker = "title-only@example.invalid"
	const inProgress = "In progress sample request"
	const resolved = "Resolved sample request"
	const otherTitle = "Other workspace control"
	const csvPath = "/admin/report.csv"

	submit := func(actor testkit.Identity, title string) string {
		t.Helper()
		resp := server.request(actor, http.MethodPost, "/requests", url.Values{
			"title": {title}, "body": {"Fictional description"}, "category": {"maintenance"},
		}, nil)
		assertResponse(t, resp, http.StatusSeeOther, "")
		path, _, _ := strings.Cut(resp.Header().Get("Location"), "?")
		if !strings.HasPrefix(path, "/requests/") {
			t.Fatalf("submit Location = %q, want request path", path)
		}
		return path
	}
	progress := func(path, status string) {
		t.Helper()
		resp := server.request(admin, http.MethodPost, path+"/progress", url.Values{"status": {status}}, nil)
		assertResponse(t, resp, http.StatusSeeOther, "")
	}
	submit(member, submitted)
	progress(submit(member, inProgress), "in_progress")
	resolvedPath := submit(member, resolved)
	progress(resolvedPath, "in_progress")
	progress(resolvedPath, "resolved")
	submit(otherAdmin, otherTitle)

	for _, actor := range []struct {
		name string
		who  testkit.Identity
	}{{"admin", admin}, {"member", member}, {"other-workspace-admin", otherAdmin}} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(actor.name+"/"+method, func(t *testing.T) {
				resp := server.request(actor.who, method, csvPath, nil, nil)
				if resp.Code != http.StatusNotFound {
					t.Errorf("retired CSV route returned %d, want 404", resp.Code)
				}
				if got := resp.Header().Get("Content-Disposition"); got != "" {
					t.Errorf("retired CSV route returned Content-Disposition %q", got)
				}
				if got := resp.Header().Get("Content-Type"); strings.HasPrefix(got, "text/csv") {
					t.Errorf("retired CSV route returned Content-Type %q", got)
				}
				assertAbsent(t, resp, submittedMarker, inProgress, resolved, otherTitle)
			})
		}
	}

	for _, view := range []struct {
		name    string
		headers map[string]string
	}{{"page", nil}, {"fragment", map[string]string{"HX-Request": "true"}}} {
		t.Run("report/"+view.name, func(t *testing.T) {
			report := server.request(admin, http.MethodGet, "/admin/report", nil, view.headers)
			assertResponse(t, report, http.StatusOK, submittedMarker)
			assertResponse(t, report, http.StatusOK, inProgress)
			assertAbsent(t, report, resolved, otherTitle)
			if body := strings.ToLower(report.Body.String()); strings.Contains(body, csvPath) || strings.Contains(body, "download csv") {
				t.Error("admin report still advertises CSV")
			}

			other := server.request(otherAdmin, http.MethodGet, "/admin/report", nil, view.headers)
			assertResponse(t, other, http.StatusOK, otherTitle)
			assertAbsent(t, other, submittedMarker, inProgress, resolved, csvPath, "Download CSV")

			denied := server.request(member, http.MethodGet, "/admin/report", nil, view.headers)
			if denied.Code != http.StatusForbidden {
				t.Errorf("member report returned %d, want 403", denied.Code)
			}
			assertAbsent(t, denied, submittedMarker, inProgress, resolved, otherTitle, csvPath, "Download CSV")
		})
	}
}
