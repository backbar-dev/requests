package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestClubMailRoute(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	const path = "/club-mail.json"
	visit := func(s *testServer, method, target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, s.app.cfg.PublicURL+target, nil)
		if method == http.MethodPost {
			r.Header.Set("Origin", s.app.cfg.PublicURL)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	ordinary := newServer(t, nativeSite, func(d *Deps) {
		unprepared := *d
		unprepared.Config.PublicURL = clubURL
		if server, err := New(unprepared); err == nil || server != nil {
			t.Fatal("demo origin must refuse startup before serving club mail without a prepared database")
		}
	})
	prepared := newServer(t, nativeSite, clubDataset(t, visitA, string(seed)), func(d *Deps) {
		d.Config.PublicURL = origin
		bound, err := d.Store.ForDemo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		d.Store = bound
	})
	for _, s := range []*testServer{ordinary, prepared} {
		w := visit(s, http.MethodGet, path)
		if w.Code != http.StatusNotFound {
			t.Fatalf("ordinary origin returned %d for demo mail", w.Code)
		}
	}

	demo := newServer(t, nativeSite, clubDataset(t, visitA, string(seed)))
	w := visit(demo, http.MethodGet, path)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected demo response: %d, %q, %q", w.Code, w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
	}
	var letters []clubLetter
	if err := json.Unmarshal(w.Body.Bytes(), &letters); err != nil || len(letters) != 11 {
		t.Fatalf("got %d demo notices, want 11 (error %v)", len(letters), err)
	}
	if q := visit(demo, http.MethodGet, path+"?account=admin&limit=1"); q.Code != w.Code || q.Body.String() != w.Body.String() {
		t.Fatal("query changed the public list")
	}
	if post := visit(demo, http.MethodPost, path); post.Code < 400 || post.Code >= 500 {
		t.Fatalf("demo mail POST returned %d", post.Code)
	}

	// The public shell has no account. Only a signed visit to the app
	// itself can select one of the two fictional inboxes.
	home := visit(demo, http.MethodGet, "/")
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `id="cm-drawer"`) ||
		!strings.Contains(home.Body.String(), `class="cm-start" href="/requests"`) || strings.Contains(home.Body.String(), `data-account=`) {
		t.Fatalf("public page should offer the app link without selecting an inbox (HTTP %d)", home.Code)
	}
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", AdminRole}}
	other := testkit.Identity{Email: "other@example.com"}
	volunteer := testkit.Identity{Email: "volunteer@example.com", Roles: []string{VolunteerRole}}
	for _, tc := range []struct {
		id                   testkit.Identity
		method, header, want string
	}{
		{testkit.Identity{}, http.MethodHead, "1", ""},
		{member, http.MethodHead, "1", "member"},
		{admin, http.MethodHead, "1", "admin"},
		{other, http.MethodHead, "1", ""},
		{volunteer, http.MethodHead, "1", ""},
		{member, http.MethodGet, "1", ""},
		{member, http.MethodHead, "", ""},
		{member, http.MethodHead, "true", ""},
	} {
		r := httptest.NewRequest(tc.method, clubURL+"/requests", nil)
		if tc.header != "" {
			r.Header.Set("X-Club-Inbox", tc.header)
		}
		if tc.id.Email != "" {
			tc.id.Sign(r)
			demo.signer.Sign(r)
		}
		response := httptest.NewRecorder()
		demo.ServeHTTP(response, r)
		if got := response.Header().Get("X-Club-Inbox"); got != tc.want {
			t.Fatalf("%s with marker %q and roles %v selected %q, want %q", tc.method, tc.header, tc.id.Roles, got, tc.want)
		}
		if tc.id.Email == member.Email && tc.want == "" && response.Code != http.StatusOK {
			t.Fatalf("%s with marker %q did not serve the normal page: %d", tc.method, tc.header, response.Code)
		}
		if tc.want != "" && (response.Code != http.StatusNoContent || response.Header().Get("Cache-Control") != "private, no-store" || response.Body.Len() != 0) {
			t.Fatalf("expected a private, empty HEAD for %s, got %d", tc.want, response.Code)
		}
	}

	fields := url.Values{
		"demo_generation": {visitA}, "category": {"general"},
		"title": {"Trolley update"}, "body": {"The launch trolley needs a check."},
	}
	submitted := demo.request(member, http.MethodPost, "/requests", fields, map[string]string{"Origin": clubURL})
	assertResponse(t, submitted, http.StatusSeeOther, "")
	refreshed := visit(demo, http.MethodGet, path)
	if refreshed.Code != http.StatusOK || refreshed.Body.String() == w.Body.String() {
		t.Fatalf("warm list did not reflect new request immediately (HTTP %d)", refreshed.Code)
	}
}

func checkMailReset(t *testing.T, s *Server, reset func()) {
	t.Helper()
	get := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/club-mail.json", nil)
		w := httptest.NewRecorder()
		s.clubMail(w, r)
		return w
	}
	first := get()
	if first.Code != 200 || len(first.Body.Bytes()) <= 3 {
		t.Fatal("expected a populated inbox before reset")
	}
	deadline := s.clubInbox.until
	if left := time.Until(deadline); left <= 0 || left > 5*time.Second {
		t.Fatalf("expected a warm result for at most five seconds, got %v", left)
	}
	if next := get(); next.Body.String() != first.Body.String() || s.clubInbox.until != deadline {
		t.Fatal("second read did not reuse the current answer")
	}
	reset()
	if stale := get(); stale.Code != http.StatusServiceUnavailable || stale.Body.String() != "[]" || stale.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("warm inbox survived reset")
	}
}
