package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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
	if err := json.Unmarshal(w.Body.Bytes(), &letters); err != nil || len(letters) != 9 {
		t.Fatalf("got %d demo notices, want 9 (error %v)", len(letters), err)
	}
	if q := visit(demo, http.MethodGet, path+"?account=admin&limit=1"); q.Code != w.Code || q.Body.String() != w.Body.String() {
		t.Fatal("query changed the public list")
	}
	if post := visit(demo, http.MethodPost, path); post.Code < 400 || post.Code >= 500 {
		t.Fatalf("demo mail POST returned %d", post.Code)
	}

	// The public shell has no account. Only a signed visit to the app
	// itself can select one of the two fictional inboxes.
	for _, want := range []string{"", "member", "admin"} {
		r := httptest.NewRequest(http.MethodHead, clubURL+"/requests", nil)
		r.Header.Set("X-Club-Inbox", "1")
		if want != "" {
			id := testkit.Identity{Email: want + "@example.com", Roles: []string{"user"}}
			if want == "admin" {
				id.Roles = append(id.Roles, AdminRole)
			}
			id.Sign(r)
			demo.signer.Sign(r)
		}
		response := httptest.NewRecorder()
		demo.ServeHTTP(response, r)
		if got := response.Header().Get("X-Club-Inbox"); got != want {
			t.Fatalf("selected inbox %q, want %q (status %d)", got, want, response.Code)
		}
		if want != "" && (response.Code != http.StatusNoContent || response.Header().Get("Cache-Control") != "private, no-store" || response.Body.Len() != 0) {
			t.Fatalf("expected a private, empty HEAD for %s, got %d", want, response.Code)
		}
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
	if next := get(); next.Body.String() != first.Body.String() || s.clubInbox.until != deadline || deadline.IsZero() {
		t.Fatal("second read did not reuse the current answer")
	}
	reset()
	if stale := get(); stale.Code != http.StatusServiceUnavailable || stale.Body.String() != "[]" || stale.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("warm inbox survived reset")
	}
}
