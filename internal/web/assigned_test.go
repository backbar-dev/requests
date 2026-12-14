package web

import (
	"net/url"
	"strings"
	"testing"

	"github.com/uppertoe/vps-app-kit/testkit"
)

func TestAssignedVolunteerJourney(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	volunteer := testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user", "volunteer"}, Team: testkit.TeamA}
	other := testkit.Identity{Email: "second@demo.example.invalid", Roles: volunteer.Roles, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin", "volunteer"}, Team: testkit.TeamA}
	foreign := volunteer
	foreign.Team = testkit.TeamB
	values := url.Values{"title": {"Assignment marker"}, "body": {"Private maintenance description"}, "category": {"maintenance"}, "resource": {"ramp"}}
	w := s.request(member, "POST", "/requests", values, nil)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	for _, who := range []testkit.Identity{volunteer, other, foreign} {
		assertAbsent(t, s.request(who, "GET", "/requests", nil, nil), "Assignment marker")
		assertResponse(t, s.request(who, "GET", path, nil, nil), 404, "")
	}
	triage := url.Values{"category": {"maintenance"}, "priority": {"normal"}, "assignee": {"JAMIE@demo.example.invalid"}}
	assertResponse(t, s.request(admin, "POST", "/admin"+path+"/triage", triage, nil), 303, "")
	assertResponse(t, s.request(volunteer, "GET", "/requests", nil, nil), 200, "Assignment marker")
	assertResponse(t, s.request(volunteer, "GET", path, nil, nil), 200, "Private maintenance description")
	assertResponse(t, s.request(volunteer, "POST", path+"/comments", url.Values{"body": {"Working on the trolley."}}, nil), 303, "")
	assertResponse(t, s.request(volunteer, "POST", path+"/progress", url.Values{"status": {"in_progress"}, "assignee": {other.Email}}, nil), 303, "")
	assertResponse(t, s.request(other, "GET", path, nil, nil), 404, "")
	assertResponse(t, s.request(foreign, "GET", path, nil, nil), 404, "")
	assertResponse(t, s.request(volunteer, "POST", "/admin"+path+"/triage", triage, nil), 403, "")
	assertResponse(t, s.request(volunteer, "GET", "/admin"+path+"/notes", nil, nil), 403, "")
	assertResponse(t, s.request(volunteer, "POST", path+"/confirm", nil, nil), 404, "")
	triage.Set("assignee", other.Email)
	assertResponse(t, s.request(admin, "POST", "/admin"+path+"/triage", triage, nil), 303, "")
	assertResponse(t, s.request(volunteer, "GET", path, nil, nil), 404, "")
	assertResponse(t, s.request(volunteer, "POST", path+"/comments", url.Values{"body": {"Must not persist"}}, nil), 404, "")
	assertResponse(t, s.request(volunteer, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 404, "")
	assertResponse(t, s.request(other, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 303, "")
	assertAbsent(t, s.request(member, "GET", path, nil, nil), "Must not persist")
	triage.Set("assignee", "")
	assertResponse(t, s.request(admin, "POST", "/admin"+path+"/triage", triage, nil), 303, "")
	assertResponse(t, s.request(other, "GET", path, nil, nil), 404, "")
	assertResponse(t, s.request(member, "POST", path+"/confirm", nil, nil), 303, "")
	assertResponse(t, s.request(member, "GET", path, nil, nil), 200, `data-request-status="closed"`)
}

func TestVolunteerSenderConfirmsWithoutReadingThread(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	sender := testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	w := s.request(sender, "POST", "/requests", url.Values{"title": {"Unassigned sender marker"}, "body": {"Private thread marker"}, "category": {"maintenance"}}, nil)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	sender.Roles = append(sender.Roles, "volunteer")
	assertResponse(t, s.request(sender, "GET", path, nil, nil), 404, "")
	assertAbsent(t, s.request(sender, "GET", "/requests", nil, nil), "Unassigned sender marker")
	for _, status := range []string{"in_progress", "resolved"} {
		assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {status}}, nil), 303, "")
	}
	w = s.request(sender, "POST", path+"/confirm", nil, nil)
	assertResponse(t, w, 303, "")
	if w.Header().Get("Location") != "/requests/new?saved=confirmed" {
		t.Fatalf("confirmation redirects to a thread: %q", w.Header().Get("Location"))
	}
	outcome := s.request(sender, "GET", w.Header().Get("Location"), nil, nil)
	assertResponse(t, outcome, 200, "You have confirmed the resolution")
	assertAbsent(t, outcome, "Private thread marker", "Unassigned sender marker")
	assertResponse(t, s.request(sender, "GET", path, nil, nil), 404, "")
	w = s.request(sender, "POST", path+"/confirm", nil, nil)
	assertResponse(t, w, 409, "This status change is no longer available")
	assertAbsent(t, w, "Private thread marker", "Unassigned sender marker")
	assertResponse(t, s.request(admin, "GET", path, nil, nil), 200, `data-request-status="closed"`)
}
