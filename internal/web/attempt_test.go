package web

import (
	"context"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/requests/internal/store"
)

func TestMemberAttempt(t *testing.T) {
	testkit.SkipInMutationRun(t)
	path := filepath.Join(t.TempDir(), "requests.db")
	open := func() *testServer {
		return newServer(t, nativeSite, func(d *Deps) {
			st, err := store.Open(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			d.Store = st
		})
	}
	s := open()
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	key := func() string {
		w := s.request(member, "GET", "/requests/new", nil, nil)
		assertResponse(t, w, 200, "")
		m := regexp.MustCompile(`name="attempt" value="([^"]+)"`).FindStringSubmatch(w.Body.String())
		if len(m) != 2 {
			t.Fatal("missing attempt")
		}
		return m[1]
	}
	first := key()
	form := url.Values{"attempt": {first}, "title": {"Trolley"}, "category": {"maintenance"}, "body": {" "}}
	assertResponse(t, s.request(member, "POST", "/requests", form, nil), 422, first)
	form.Set("body", "Rear wheel")
	start := make(chan struct{})
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { <-start; replies <- s.request(member, "POST", "/requests", form, nil) }()
	}
	close(start)
	location := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		assertResponse(t, w, 303, "")
		l := w.Header().Get("Location")
		if !strings.HasSuffix(l, "?saved=submitted") {
			t.Fatal("missing thread")
		}
		return l
	}
	a, b := <-replies, <-replies
	original := location(a)
	if location(b) != original {
		t.Fatal("concurrent retry created a sibling")
	}
	s.app.store.Close()
	s = open()
	defer s.app.store.Close()
	post := func(who testkit.Identity) string { return location(s.request(who, "POST", "/requests", form, nil)) }
	if post(member) != original {
		t.Fatal("lost attempt on reopen")
	}
	form.Set("body", "Front wheel")
	assertResponse(t, s.request(member, "POST", "/requests", form, nil), 409, "already sent different details")
	form.Set("body", "Rear wheel")
	other, elsewhere := member, member
	other.Email = "second@example.invalid"
	elsewhere.Team = testkit.TeamB
	for _, who := range []testkit.Identity{other, elsewhere} {
		assertResponse(t, s.request(who, "GET", original, nil, nil), 404, "")
		own := post(who)
		if own == original || post(who) != own {
			t.Fatal("retry crossed member or workspace")
		}
	}
	form.Set("attempt", key())
	if post(member) == original {
		t.Fatal("fresh identical submission merged")
	}
	form.Add("attempt", first)
	assertResponse(t, s.request(member, "POST", "/requests", form, nil), 400, "")
	form.Set("attempt", "")
	assertResponse(t, s.request(member, "POST", "/requests", form, nil), 400, "")
	queue := s.request(member, "GET", "/requests", nil, nil)
	assertResponse(t, queue, 200, "")
	if strings.Count(queue.Body.String(), `class="queue-row-link"`) != 2 {
		t.Fatal("wrong member row count")
	}
}
