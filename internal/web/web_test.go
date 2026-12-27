package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

const origin = "https://requests.example.org"

type testServer struct {
	http.Handler
	app    *Server
	signer *testkit.Signer
	Store  *store.Store
}

func newServer(t *testing.T, site Site, configure ...func(*Deps)) *testServer {
	t.Helper()
	site.Name = "requests"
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
	return &testServer{Handler: s.Handler(), app: s, signer: signer, Store: st}
}

func get(s *testServer, path, email, roles string) *httptest.ResponseRecorder {
	who := testkit.Identity{Email: email}
	if email != "" {
		who.Roles = strings.Split(roles, ",")
	}
	return s.request(who, http.MethodGet, path, nil, nil)
}

func (s *testServer) request(who testkit.Identity, method, path string, data url.Values, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, origin+path, strings.NewReader(data.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
		{"/", "Club requests"}, {"/privacy", "What the app holds"}, {"/access", "Access by action and role"}, {"/privacy", "Administrators can view unresolved requests. CSV downloads are unavailable."}, {"/access", "view the unresolved report"},
	} {
		t.Run(c.path, func(t *testing.T) {
			assertResponse(t, get(s, c.path, "", ""), 200, c.text)
		})
	}
}

func TestRequestsWorkflow(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
	peer := testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}}
	const title = "Trolley wheel repair"
	sub := url.Values{"title": {title}, "body": {"The trolley <script>needs work</script>."},
		"category": {"maintenance"}, "resource": {"ramp"}, "author_email": {peer.Email}}
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{"Origin": "https://foreign.example.org"}), 403, "")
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
	w = s.request(peer, "GET", path, nil, nil)
	assertResponse(t, w, 404, "Read the access matrix")
	assertAbsent(t, w, "needs work", title)
	if stripNonce(w.Body.String()) != stripNonce(missing.Body.String()) {
		t.Error("known and missing records produced different refusals")
	}
	assertResponse(t, s.request(peer, "GET", path, nil, map[string]string{"HX-Request": "true"}), 404, "")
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
	assertAbsent(t, s.request(member, "GET", path, nil, nil), "Committee-only detail.")
	w = s.request(admin, "GET", "/admin/report", nil, nil)
	assertResponse(t, w, 200, title)
	assertAbsent(t, w, "/admin/report.csv", "Download CSV")
	w = s.request(admin, "GET", "/admin/report.csv", nil, nil)
	assertResponse(t, w, 404, "")
	assertAbsent(t, w, title)
	assertResponse(t, s.request(member, "GET", "/admin/report", nil, nil), 403, "")
	for _, status := range []string{"in_progress", "resolved"} {
		assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {status}}, nil), 303, "")
	}
	assertAbsent(t, s.request(admin, "GET", "/admin/report", nil, nil), title)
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

func TestRequestPagination(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	who := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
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

func TestSubmitValidationField(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
	for _, tc := range []struct {
		key, invalid, id string
		err              store.Sentence
	}{
		{"title", "  ", "subject", store.ErrTitle},
		{"body", "  ", "description", store.ErrDescription},
		{"category", "unknown", "category", store.ErrCategory},
		{"resource", "unknown", "resource", store.ErrResource},
	} {
		t.Run(tc.key, func(t *testing.T) {
			form := url.Values{
				"title": {"Trolley repair"}, "body": {"The wheel needs repair."},
				"category": {"administration"}, "resource": {"ramp"},
			}
			form.Set(tc.key, tc.invalid)
			w := s.request(member, http.MethodPost, "/requests", form, nil)
			assertResponse(t, w, http.StatusUnprocessableEntity, tc.err.Error())
			assertSubmissionError(t, w.Body.String(), tc.id)
			for key, want := range map[string]string{
				"title": `value="Trolley repair"`, "body": ">The wheel needs repair.</textarea>",
				"category": `<option value="administration" selected>`, "resource": `<option value="ramp" selected>`,
			} {
				if key != tc.key && !strings.Contains(w.Body.String(), want) {
					t.Errorf("valid %s was not preserved", key)
				}
			}
		})
	}
	w := s.request(member, http.MethodGet, "/requests/new", nil, nil)
	assertResponse(t, w, http.StatusOK, `id="description-hint"`)
	assertAbsent(t, w, `id="submission-error"`, `aria-invalid="true"`, " autofocus")
}

func TestSubmitGeneralError(t *testing.T) {
	s := newServer(t, nativeSite)
	var v submissionView
	err := fmt.Errorf("store validation: %w", store.Sentence("The request could not be saved."))
	if !v.setError(err) {
		t.Fatal("general validation message was not recognised")
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, origin+"/requests", nil)
	s.app.render(w, r, http.StatusUnprocessableEntity, "submit.html", "Send a request", v)
	assertResponse(t, w, http.StatusUnprocessableEntity, "The request could not be saved.")
	assertSubmissionError(t, w.Body.String(), "")
}

func assertSubmissionError(t *testing.T, body, field string) {
	t.Helper()
	tag := func(id string) string {
		out := regexp.MustCompile(`<(?:div|select|input|textarea)\b[^>]*\bid="` + id + `"[^>]*>`).FindString(body)
		if out == "" {
			t.Fatalf("submission markup has no %s element", id)
		}
		return out
	}
	alert := tag("submission-error")
	if !strings.Contains(alert, `role="alert"`) || strings.Count(body, " autofocus") != 1 {
		t.Fatal("expected one alert and one autofocus target")
	}
	if (field == "" && !strings.Contains(alert, `tabindex="-1" autofocus`)) ||
		(field != "" && strings.Contains(alert, " autofocus")) {
		t.Error("alert has wrong focus behaviour")
	}

	for _, id := range []string{"subject", "description", "resource", "category"} {
		control := tag(id)
		selected := id == field
		describedBy := ""
		if id == "description" {
			describedBy = "description-hint"
		}
		if selected {
			label := strings.Index(body, `<label for="`+id+`">`)
			message := strings.Index(body, alert)
			if label < 0 || message <= label || message >= strings.Index(body, control) {
				t.Errorf("expected the error between the %s label and control", id)
			}
			describedBy = strings.TrimSpace(describedBy + " submission-error")
		}
		if strings.Contains(control, `aria-invalid="true"`) != selected ||
			strings.Contains(control, " autofocus") != selected ||
			(describedBy != "" && !strings.Contains(control, `aria-describedby="`+describedBy+`"`)) ||
			(describedBy == "" && strings.Contains(control, "aria-describedby=")) {
			t.Errorf("unexpected error attributes on %s: %s", id, control)
		}
	}
	if !strings.Contains(tag("subject"), `type="text"`) {
		t.Error("request title has no explicit text input type")
	}
}

// Each signed page opens for a person who holds its role. A copy of the app
// is one campus, so no workspace has to be chosen first, and the notice the
// workspace build showed is gone.
func TestSignedPagesOpenWithoutWorkspace(t *testing.T) {
	s := newServer(t, nativeSite)
	for _, tc := range []struct{ path, roles, content string }{
		{"/requests", "user", "<h1>My requests</h1>"},
		{"/requests/new?example=trolley", "user", `<form action="/requests" method="post" class="request-form"`},
		{"/requests", "user,volunteer", "<h1>Assigned maintenance</h1>"},
		{"/requests", "user,admin", "<h1>Request inbox</h1>"},
		{"/admin", "user,admin", "<h1>Request inbox</h1>"},
		{"/admin/report", "user,admin", "<h1>Unresolved requests</h1>"},
	} {
		t.Run(tc.path+"/"+tc.roles, func(t *testing.T) {
			who := testkit.Identity{Email: "alex@demo.example.invalid", Roles: strings.Split(tc.roles, ",")}
			w := s.request(who, http.MethodGet, tc.path, nil, nil)
			assertResponse(t, w, http.StatusOK, tc.content)
			assertAbsent(t, w, "No workspace is open")
		})
	}
}

// The team headers of earlier releases, and the form field that named the
// workspace, are ignored: a signed person's request is saved as theirs in the
// one database, whatever team a client claims, and is read back unchanged
// without the forged headers by its sender and by an administrator. A forged
// person header that differs from the signed assertion is refused.
func TestForgedTeamHeadersAreIgnored(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "alex@demo.example.invalid", Roles: []string{"user"}}
	peer := testkit.Identity{Email: "jamie@demo.example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "taylor@demo.example.invalid", Roles: []string{"user", "admin"}}
	forged := map[string]string{
		gateway.HeaderTeam: "tenant-b", gateway.HeaderTenant: "tenant-b", "X-Kit-Team": "tenant-b", "Remote-Name": "Someone Else",
	}
	const title, body = "Forged team request", "The forged team description."
	sub := url.Values{"title": {title}, "body": {body}, "category": {"maintenance"}, "team": {"tenant-b"}}
	w := s.request(member, "POST", "/requests", sub, forged)
	assertResponse(t, w, 303, "")
	path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
	assertResponse(t, s.request(member, "GET", path, nil, forged), 200, title)
	assertResponse(t, s.request(peer, "GET", path, nil, forged), 404, "")

	// Read back without any forged header. The request is in the one
	// database, with the title and description sent, under the signed
	// person's name and not the forged one.
	w = s.request(member, "GET", path, nil, nil)
	assertResponse(t, w, 200, "<h1>"+title+"</h1>")
	assertResponse(t, w, 200, body)
	assertAbsent(t, w, "Someone Else", "tenant-b")
	w = s.request(member, "GET", "/requests", nil, nil)
	assertResponse(t, w, 200, title)
	row := `class="queue-row-link" href="` + path
	if n := strings.Count(w.Body.String(), row); n != 1 {
		t.Errorf("the member's list shows the request %d times, want 1", n)
	}
	w = s.request(admin, "GET", "/admin", nil, nil)
	assertResponse(t, w, 200, title)
	if n := strings.Count(w.Body.String(), row); n != 1 {
		t.Errorf("the administrator's inbox shows the request %d times, want 1", n)
	}
	assertAbsent(t, w, "Someone Else")
	w = s.request(admin, "GET", path, nil, nil)
	assertResponse(t, w, 200, body)
	assertAbsent(t, w, "Someone Else", "tenant-b")
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{gateway.HeaderEmail: peer.Email}), 401, "")
	assertResponse(t, s.request(member, "POST", "/requests", sub, map[string]string{gateway.HeaderUser: peer.Email}), 401, "")
}

func TestClubContact(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.ContactEmail = "help@example.org"
	site.ClubVisit = true
	h := newServer(t, site)
	for _, tc := range []struct {
		path, email, role string
		want              int
	}{
		{"/", "", "", 200},
		{"/privacy", "", "", 200},
		{"/admin", "member@example.org", "user", 403},
	} {
		w := get(h, tc.path, tc.email, tc.role)
		html := w.Body.String()
		if w.Code != tc.want || strings.Contains(html, site.ContactEmail) || !strings.Contains(html, `href="https://southbay.backbar.run/handbook/"`) {
			t.Errorf("%s returned %d, want %d with a Front desk link and no sample contact", tc.path, w.Code, tc.want)
		}
	}
	site.ClubVisit = false
	page := get(newServer(t, site), "/privacy", "", "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "mailto:"+site.ContactEmail) {
		t.Error("ordinary privacy page lost the site's contact")
	}
}
