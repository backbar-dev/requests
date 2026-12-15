package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

// A request names a club resource from the fixed list or none, and an
// administrator moves it to resolved only through in progress. These checks
// were part of the noticeboard contract test, which went with Circuit's
// events in v0.33.0.
func TestRequestResourceAndProgressOrder(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	who := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}}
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
}

// Circuit v0.32 served a workspace's usage, expiry and clearing on an
// internal listener. A copy of the app now holds one campus, so no such path
// exists, and none may be reached through the public router by any reader.
// The club history stays an administrator's page in the one database.
func TestRetiredWorkspacePathsAreNotServed(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}}
	assertResponse(t, s.request(admin, "POST", "/requests", url.Values{"title": {"Campus trolley"}, "body": {"Example description"}, "category": {"maintenance"}}, nil), 303, "")
	for _, path := range []string{"/_kit/team/usage", "/_kit/team/expire", "/_kit/team/clear"} {
		for _, who := range []testkit.Identity{{}, member, admin} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				if w := s.request(who, method, path, url.Values{"team": {"tenant-a"}}, nil); w.Code != http.StatusNotFound {
					t.Errorf("%s %s as %q answered %d, want 404", method, path, who.Email, w.Code)
				}
			}
		}
	}
	assertResponse(t, s.request(admin, "GET", "/admin", nil, nil), 200, "Campus trolley")
	assertResponse(t, s.request(admin, "GET", "/admin/history", nil, nil), 200, "Antifouling for Southerly")
	w := s.request(member, "GET", "/admin/history", nil, nil)
	if w.Code != http.StatusForbidden {
		t.Errorf("a member reached the club history: %d", w.Code)
	}
	assertAbsent(t, w, "Antifouling for Southerly")
}
