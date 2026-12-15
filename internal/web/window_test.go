package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestConversationWindow(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := newServer(t, nativeSite)
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	s.Store.WithClock(func() time.Time { return now })
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	create := func(body string) string {
		w := s.request(member, "POST", "/requests", url.Values{"title": {"Trolley"}, "body": {body}, "category": {"maintenance"}, "resource": {"ramp"}}, nil)
		assertResponse(t, w, 303, "")
		path, _, _ := strings.Cut(w.Header().Get("Location"), "?")
		return path
	}
	path, other := create("Front wheel"), create("Rear wheel")
	assertResponse(t, s.request(admin, "POST", "/admin"+path+"/notes", url.Values{"body": {"Internal detail"}}, nil), 303, "")
	assertResponse(t, s.request(member, "POST", other+"/comments", url.Values{"body": {"Other reply"}}, nil), 303, "")
	now = now.Add(time.Second)
	assertResponse(t, s.request(admin, "POST", path+"/progress", url.Values{"status": {"in_progress"}}, nil), 303, "")
	const notice = "This conversation shows only the latest 200 comments and status changes."
	for n := 2; n <= 201; n++ {
		now = now.Add(time.Second)
		latest := fmt.Sprintf("Reply %03d", n)
		var headers map[string]string
		if n >= 199 {
			headers = map[string]string{"HX-Request": "true"}
		}
		w := s.request(member, "POST", path+"/comments", url.Values{"body": {latest}}, headers)
		if n < 199 {
			assertResponse(t, w, 303, "")
			continue
		}
		assertResponse(t, w, 200, "Your comment has been added.")
		assertAbsent(t, w, "<!doctype html>")
		full := s.request(member, "GET", path, nil, nil)
		assertResponse(t, full, 200, `data-request-status="in_progress"`)
		wantNotice := 0
		if n > 200 {
			wantNotice = 1
		}
		for mode, body := range map[string]string{"fragment": w.Body.String(), "page": full.Body.String()} {
			if strings.Count(body, notice) != wantNotice {
				t.Errorf("%s at %d: wrong history notice", mode, n)
			}
			if strings.Count(body, `class="timeline-entry"`) != min(n, 200) || strings.Contains(body, `class="timeline-status"`) != (n <= 200) {
				t.Errorf("%s at %d: wrong window", mode, n)
			}
			for _, text := range []string{"Front wheel", "Reply 002", latest} {
				if !strings.Contains(body, text) {
					t.Fatalf("%s at %d: missing %s", mode, n, text)
				}
			}
			for _, text := range []string{"Internal detail", "Rear wheel", "Other reply"} {
				if strings.Contains(body, text) {
					t.Fatalf("%s at %d: unrelated content", mode, n)
				}
			}
		}
	}
}
