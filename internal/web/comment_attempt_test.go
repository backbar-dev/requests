package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/requests/internal/store"
)

func TestCommentAttemptMailReplayAfterReopen(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	created := s.request(member, "POST", "/requests", url.Values{
		"title": {"Trolley"}, "category": {"maintenance"}, "body": {"Loose wheel"},
	}, nil)
	assertResponse(t, created, http.StatusSeeOther, "")
	thread, _, _ := strings.Cut(created.Header().Get("Location"), "?")
	page := s.request(member, "GET", thread+"?mail=1", nil, nil)
	assertResponse(t, page, http.StatusOK, "")
	key := regexp.MustCompile(`name="attempt" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
	if len(key) != 2 {
		t.Fatal("missing reply attempt")
	}
	const reply = "The trolley is beside the shed."
	form := url.Values{"attempt": {key[1]}, "body": {reply}}
	headers := map[string]string{"HX-Request": "true"}
	post := func() *httptest.ResponseRecorder {
		return s.request(member, "POST", thread+"/comments?mail=1", form, headers)
	}
	assertResponse(t, post(), http.StatusOK, reply)

	path := s.Store.Path()
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s = newServer(t, nativeSite, func(d *Deps) { d.Store = reopened })
	assertResponse(t, s.request(member, "GET", thread, nil, nil), http.StatusOK, reply)
	retry := post()
	assertResponse(t, retry, http.StatusOK, reply)
	if got := strings.Count(retry.Body.String(), `<p class="message-body">`+reply+`</p>`); got != 1 {
		t.Fatalf("matching replies after retry = %d, want 1", got)
	}
}

func TestCommentAttempt(t *testing.T) {
	testkit.SkipInMutationRun(t)
	attempt := regexp.MustCompile(`name="attempt" value="([^"]+)"`)
	comment := regexp.MustCompile(`<textarea[^>]* id="comment"[^>]*>([^<]*)</textarea>`)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}

	for _, tc := range []struct {
		name string
		hx   bool
	}{
		{name: "normal form"},
		{name: "HTMX form", hx: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newServer(t, nativeSite)
			created := s.request(member, http.MethodPost, "/requests", url.Values{
				"title": {"Trolley inspection"}, "category": {"maintenance"}, "body": {"The rear wheel needs a check."},
			}, nil)
			assertResponse(t, created, http.StatusSeeOther, "")
			thread, _, _ := strings.Cut(created.Header().Get("Location"), "?")
			if !strings.HasPrefix(thread, "/requests/") {
				t.Fatal("request creation did not redirect to its thread")
			}

			var headers map[string]string
			if tc.hx {
				headers = map[string]string{"HX-Request": "true"}
			}
			key := func(w *httptest.ResponseRecorder) string {
				t.Helper()
				assertResponse(t, w, http.StatusOK, "")
				match := attempt.FindStringSubmatch(w.Body.String())
				if len(match) != 2 {
					t.Fatal("comment form has no generated attempt")
				}
				return match[1]
			}
			post := func(token, body string) *httptest.ResponseRecorder {
				return s.request(member, http.MethodPost, thread+"/comments", url.Values{
					"attempt": {token}, "body": {body},
				}, headers)
			}
			savedForm := func(w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
				t.Helper()
				if tc.hx {
					assertResponse(t, w, http.StatusOK, "")
					return w
				}
				assertResponse(t, w, http.StatusSeeOther, "")
				location := w.Header().Get("Location")
				path, _, _ := strings.Cut(location, "?")
				if path != thread {
					t.Fatal("comment submission did not return to its thread")
				}
				return s.request(member, http.MethodGet, location, nil, nil)
			}
			const body = "The trolley is beside the shed."
			const changed = "The trolley is back on the ramp."
			countEntries := func(want int) {
				t.Helper()
				w := s.request(member, http.MethodGet, thread, nil, nil)
				assertResponse(t, w, http.StatusOK, "")
				html := w.Body.String()
				if got := strings.Count(html, `<p class="message-body">`+body+`</p>`); got != want {
					t.Errorf("matching timeline entries = %d, want %d", got, want)
				}
				assertAbsent(t, w, changed)
			}

			first := key(s.request(member, http.MethodGet, thread, nil, headers))
			invalid := post(first, "   ")
			assertResponse(t, invalid, http.StatusUnprocessableEntity, `name="attempt" value="`+first+`"`)
			next := key(savedForm(post(first, body)))
			countEntries(1)
			savedForm(post(first, body))
			countEntries(1)

			if next == first {
				t.Fatal("successful submission did not produce a fresh attempt")
			}
			savedForm(post(next, body))
			countEntries(2)

			conflict := post(first, changed)
			assertResponse(t, conflict, http.StatusUnprocessableEntity, "")
			match := comment.FindStringSubmatch(conflict.Body.String())
			if len(match) != 2 || match[1] != changed {
				t.Error("changed submission did not preserve the draft in the comment field")
			}
			countEntries(2)
			assertResponse(t, conflict, http.StatusUnprocessableEntity, `name="draft" value="separate"`)
			draft := s.request(member, http.MethodPost, thread+"/comments", url.Values{
				"attempt": {first}, "body": {changed}, "draft": {"separate"},
			}, headers)
			next = key(draft)
			if next == first || !strings.Contains(draft.Body.String(), changed+"</textarea>") {
				t.Fatal("separate draft did not keep the changed reply with a fresh attempt")
			}
			countEntries(2)
			savedForm(post(next, changed))
			assertResponse(t, s.request(member, http.MethodGet, thread, nil, nil), http.StatusOK, `<p class="message-body">`+changed+`</p>`)
		})
	}
}
