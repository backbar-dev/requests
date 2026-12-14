package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uppertoe/vps-app-kit/gateway"
	"github.com/uppertoe/vps-app-kit/testkit"

	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

const origin = "https://requests.example.org"

type testServer struct {
	http.Handler
	signer *testkit.Signer
	Store  *store.Store
}

func newServer(t *testing.T, site Site, configure ...func(*Deps)) *testServer {
	t.Helper()
	site.Name = "requests"
	t.Setenv("GATEWAY_SENDS_TEAM", "true")
	signer := testkit.SignedIdentity(t, site.Name)
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	deps := Deps{Config: config.Config{PublicURL: origin}, Store: st, Site: site}
	for _, f := range configure {
		f(&deps)
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return &testServer{Handler: s.Handler(), signer: signer, Store: st}
}

func get(s *testServer, path, email, roles string) *httptest.ResponseRecorder {
	who := testkit.Identity{Email: email}
	if email != "" {
		who.Team, who.Roles = testkit.TeamA, strings.Split(roles, ",")
	}
	return s.request(who, http.MethodGet, path, nil, nil)
}

func (s *testServer) request(who testkit.Identity, method, path string, data url.Values, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, origin+path, strings.NewReader(data.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Kit-Team", who.Team)
	}
	who.Sign(r)
	if who.Named() || len(who.Roles) != 0 {
		s.signer.Sign(r)
	}
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestPublicPages(t *testing.T) {
	s := newServer(t, nativeSite)
	for _, c := range []struct{ path, text string }{
		{"/", "Club requests"}, {"/privacy", "What the app holds"}, {"/access", "Access by action and role"},
	} {
		t.Run(c.path, func(t *testing.T) {
			assertResponse(t, get(s, c.path, "", ""), 200, c.text)
		})
	}
}

func TestRequestsWorkflow(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	peer := testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	outsider := admin
	outsider.Team = testkit.TeamB
	sub := url.Values{"title": {"=HYPERLINK(trolley)"}, "body": {"The trolley <script>needs work</script>."},
		"category": {"maintenance"}, "resource": {"ramp"}, "author_email": {peer.Email}}
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{"Origin": "https://foreign.example.org"}), 403, "")
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{"X-Kit-Team": testkit.TeamB}), 409, "")
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{"X-Kit-Team": ""}), 409, "")
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{gateway.HeaderAssertion: ""}), 401, "")
	w := s.request(member, "POST", "/requests", sub, nil)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	if !strings.HasPrefix(path, "/requests/") || len(strings.TrimPrefix(path, "/requests/")) != 26 {
		t.Fatalf("unexpected new request location %q", path)
	}
	w = s.request(member, "GET", path, nil, nil)
	assertResponse(t, w, 200, "&lt;script&gt;needs work&lt;/script&gt;")
	assertAbsent(t, w, "<script>needs work</script>", "Internal notes")
	missing := s.request(peer, "GET", path+"-missing", nil, nil)
	for _, who := range []testkit.Identity{peer, outsider} {
		w = s.request(who, "GET", path, nil, nil)
		assertResponse(t, w, 404, "Read the access matrix")
		assertAbsent(t, w, "needs work", "HYPERLINK")
		if stripNonce(w.Body.String()) != stripNonce(missing.Body.String()) && who.Email == peer.Email {
			t.Error("known and missing records produced different refusals")
		}
		assertResponse(t, s.request(who, "GET", path, nil, map[string]string{"HX-Request": "true"}), 404, "")
	}
	assertResponse(t, s.request(member, "POST", path+"/confirm", nil, nil), 409, "This status change is no longer available")
	assertResponse(t, s.request(member, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 404, "")
	assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {"resolved"}}, nil), 409, "")
	assertResponse(t, s.request(member, "POST", path+"/comments", url.Values{"body": {"   "}},
		map[string]string{"HX-Request": "true"}), 422, "Enter a message")
	w = s.request(member, "POST", path+"/comments", url.Values{"body": {"The wheel has seized."}}, map[string]string{"HX-Request": "true"})
	assertResponse(t, w, 200, "The wheel has seized.")
	assertAbsent(t, w, "<!doctype html>")
	adminPath := "/admin" + path
	assertResponse(t, s.request(admin, "POST", adminPath+"/triage",
		url.Values{"priority": {"high"}, "category": {"maintenance"}, "assignee": {peer.Email}}, nil), 303, "")
	assertResponse(t, s.request(admin, "POST", adminPath+"/notes", url.Values{"body": {"Committee-only detail."}}, nil), 303, "")
	assertResponse(t, s.request(admin, "GET", adminPath+"/notes", nil, nil), 200, "Committee-only detail.")
	assertResponse(t, s.request(member, "GET", adminPath+"/notes", nil, nil), 403, "")
	assertResponse(t, s.request(outsider, "GET", adminPath+"/notes", nil, nil), 404, "")
	assertAbsent(t, s.request(member, "GET", path, nil, nil), "Committee-only detail.")
	w = s.request(admin, "GET", "/admin/report.csv", nil, nil)
	assertResponse(t, w, 200, "'=HYPERLINK(trolley)")
	if w.Header().Get("Content-Type") != "text/csv; charset=utf-8" {
		t.Fatalf("CSV content type %q", w.Header().Get("Content-Type"))
	}
	assertAbsent(t, w, "The wheel", "Committee-only", member.Email)
	assertAbsent(t, s.request(outsider, "GET", "/admin/report.csv", nil, nil), "HYPERLINK")
	assertResponse(t, s.request(member, "GET", "/admin/report.csv", nil, nil), 403, "")
	for _, status := range []string{"in_progress", "resolved"} {
		assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {status}}, nil), 303, "")
	}
	assertAbsent(t, s.request(admin, "GET", "/admin/report.csv", nil, nil), "HYPERLINK")
	assertResponse(t, s.request(admin, "POST", path+"/confirm", nil, nil), 404, "")
	assertResponse(t, s.request(member, "POST", path+"/confirm", nil, nil), 303, "")
	assertResponse(t, s.request(member, "GET", path, nil, nil), 200, `data-request-status="closed"`)
	assertResponse(t, s.request(member, "POST", path+"/confirm", nil, nil), 409, "")
}

func stripNonce(s string) string {
	// Forms and layout may carry a response-specific CSP nonce.
	for {
		prefix, after, ok := strings.Cut(s, ` nonce="`)
		if !ok {
			return s
		}
		_, rest, _ := strings.Cut(after, `"`)
		s = prefix + rest
	}
}

func TestPaginationAndFormulaProtection(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	who := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	for i := 1; i <= 32; i++ {
		data := url.Values{"title": {fmt.Sprintf("Request item %02d", i)}, "body": {"The wheel needs work."}, "category": {"maintenance"}}
		assertResponse(t, s.request(who, "POST", "/requests", data, nil), 303, "")
	}
	w := s.request(who, "GET", "/requests", nil, nil)
	assertResponse(t, w, 200, "Request item 32")
	assertAbsent(t, w, "Request item 01")
	href := strings.SplitN(strings.SplitN(w.Body.String(), `href="/requests?before=`, 2)[1], `"`, 2)[0]
	w = s.request(who, "GET", "/requests?before="+href, nil, nil)
	assertResponse(t, w, 200, "Request item 01")
	assertAbsent(t, w, "Request item 32")
	if got := csvText("\t=1+1"); got != "'\t=1+1" {
		t.Fatalf("CSV formula was not escaped: %q", got)
	}
}

func assertResponse(t *testing.T, w *httptest.ResponseRecorder, status int, contains string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), contains) {
		t.Fatalf("status %d, want %d and %q: %.700s", w.Code, status, contains, w.Body.String())
	}
}

func assertAbsent(t *testing.T, w *httptest.ResponseRecorder, values ...string) {
	t.Helper()
	for _, value := range values {
		if strings.Contains(w.Body.String(), value) {
			t.Errorf("unexpected %q in response", value)
		}
	}
}
