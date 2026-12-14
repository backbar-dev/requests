package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uppertoe/vps-app-kit/events"
	"github.com/uppertoe/vps-app-kit/jobs"
	"github.com/uppertoe/vps-app-kit/sqlitex"
	"github.com/uppertoe/vps-app-kit/teams"
	"github.com/uppertoe/vps-app-kit/testkit"

	app "github.com/backbar-dev/requests"
)

func withNoticeboard(t *testing.T) func(*Deps) {
	t.Helper()
	return func(d *Deps) {
		q, err := d.Store.Jobs(context.Background(), jobs.Options{})
		if err != nil {
			t.Fatal(err)
		}
		m, err := app.Manifest()
		if err != nil {
			t.Fatal(err)
		}
		// No worker is started. Read the exact committed queue payloads
		// without an endpoint or a connection outside the test process.
		d.Events, err = events.New(q, m, events.Options{URL: "http://frontdesk:8090/events", Token: strings.Repeat("x", 40)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Events.Close)
	}
}

func TestNoticeboardContainsOnlyApprovedKeys(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite, withNoticeboard(t))
	who := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	data := url.Values{"title": {"visitor title"}, "body": {"visitor message"}, "category": {"maintenance"}, "resource": {"visitor resource"}}
	assertResponse(t, s.request(who, "POST", "/requests", data, nil), 422, "Choose a club resource")
	data.Set("resource", "ramp")
	w := s.request(who, "POST", "/requests", data, nil)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 409, "")
	assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {"in_progress"}}, nil), 303, "")
	assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 303, "")
	data.Set("resource", "")
	assertResponse(t, s.request(who, "POST", "/requests", data, nil), 303, "")

	db, err := sqlitex.Open(s.Store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT kind, tenant, payload FROM kit_jobs ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var seen []string
	for rows.Next() {
		var kind, team string
		var payload []byte
		if err := rows.Scan(&kind, &team, &payload); err != nil {
			t.Fatal(err)
		}
		var fields map[string]string
		if err := json.Unmarshal(payload, &fields); err != nil {
			t.Fatal(err)
		}
		wantFields := 2
		if fields["resource"] != "" {
			wantFields++
		}
		if kind != events.JobKind || team != who.Team || len(fields) != wantFields || fields["minute"] == "" ||
			strings.Contains(string(payload), "visitor") || strings.Contains(string(payload), who.Email) {
			t.Fatalf("unexpected noticeboard contents: %s", payload)
		}
		seen = append(seen, fields["event"]+"/"+fields["resource"])
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, " "); got != "request.submitted/ramp request.resolved/ramp request.submitted/" {
		t.Fatalf("queued events %q", got)
	}
}

func TestWorkspaceExpiryKeepsOtherWorkspaceAndHistory(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	a := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	b := a
	b.Team = testkit.TeamB
	for _, entry := range []struct {
		person testkit.Identity
		title  string
	}{{a, "Workspace A trolley"}, {b, "Workspace B centreboard"}} {
		values := url.Values{"title": {entry.title}, "body": {"Example description"}, "category": {"maintenance"}}
		assertResponse(t, s.request(entry.person, "POST", "/requests", values, nil), 303, "")
	}
	aFile := filepath.Join(filepath.Dir(s.Store.Path()), "teams", a.Team, "team.db")
	bFile := filepath.Join(filepath.Dir(s.Store.Path()), "teams", b.Team, "team.db")
	for _, file := range []string{aFile, bFile} {
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	token := strings.Repeat("y", 40)
	h, err := teams.Handler(s.Store.Records(), teams.Options{Token: token})
	if err != nil {
		t.Fatal(err)
	}
	internal := func(path, token, browserOrigin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(url.Values{"team": {a.Team}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if browserOrigin != "" {
			r.Header.Set("Origin", browserOrigin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	assertResponse(t, s.request(a, "POST", teams.PathExpire, url.Values{"team": {a.Team}}, nil), 404, "")
	assertResponse(t, internal(teams.PathExpire, "", ""), 401, "")
	assertResponse(t, internal(teams.PathExpire, token, origin), 403, "")
	assertResponse(t, internal(teams.PathUsage, token, ""), 200, `"requests":1`)
	assertResponse(t, internal(teams.PathExpire, token, ""), 200, `"requests":1`)
	assertResponse(t, internal(teams.PathExpire, token, ""), 200, `"total":0`)
	if _, err := os.Stat(aFile); !os.IsNotExist(err) {
		t.Fatalf("expired workspace file remains: %v", err)
	}
	assertResponse(t, s.request(a, "GET", "/requests", nil, nil), 403, "")
	w := s.request(b, "GET", "/admin", nil, nil)
	assertResponse(t, w, 200, "Workspace B centreboard")
	assertAbsent(t, w, "Workspace A trolley")
	assertResponse(t, s.request(b, "GET", "/admin/history", nil, nil), 200, "Antifouling for Southerly")
}
