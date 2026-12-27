package web

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestChartroomReturn(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.Pack, site.Native = "chartroom", true
	s := newServer(t, site)
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	s.Store.WithClock(func() time.Time { return now })
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	create := func(body string) string {
		r := s.request(member, "POST", "/requests", url.Values{"title": {"Trolley"}, "body": {body}, "category": {"maintenance"}, "resource": {"ramp"}}, nil)
		assertResponse(t, r, 303, "")
		path, ok := strings.CutSuffix(r.Header().Get("Location"), "?saved=submitted")
		if !ok || !strings.HasPrefix(path, "/requests/") {
			t.Fatal("missing request location")
		}
		return path
	}
	first, second := create("Front wheel"), create("Rear wheel")
	if first == second {
		t.Fatal("requests conflated")
	}
	checkPreview := func(path, body, other string) {
		t.Helper()
		id := strings.TrimPrefix(path, "/requests/")
		q := s.request(committee, "GET", "/admin?returning="+id, nil, nil)
		assertResponse(t, q, 200, `href="/admin?returning=`+id+`#preview" aria-current="true"`)
		assertResponse(t, q, 200, `class="queue-preview-body">`+body+`</p>`)
		assertResponse(t, q, 200, `href="`+path+`?from=inbox">Open request</a>`)
		assertAbsent(t, q, other)
	}
	check := func(who testkit.Identity, list string) {
		t.Helper()
		queue := s.request(who, "GET", list, nil, nil)
		assertResponse(t, queue, 200, "Trolley")
		for _, path := range []string{first, second} {
			target := "request-" + strings.TrimPrefix(path, "/requests/")
			if strings.Count(queue.Body.String(), `id="`+target+`"`) != 1 {
				t.Fatal("expected a unique return target")
			}
			assertResponse(t, queue, 200, `class="queue-row-link" href="`+path+`" id="`+target+`"`)
			pointer := ""
			if list == "/requests" {
				pointer = " data-return-row"
			}
			assertResponse(t, s.request(who, "GET", path, nil, nil), 200, `href="`+list+"#"+target+`"`+pointer+`>Requests</a>`)
		}
	}
	check(member, "/requests")
	check(committee, "/admin")
	checkPreview(first, "Front wheel", "Rear wheel")
	checkPreview(second, "Rear wheel", "Front wheel")
	now = now.Add(time.Minute)
	assertResponse(t, s.request(committee, "POST", first+"/progress", url.Values{"status": {"in_progress"}}, nil), 303, "")
	check(member, "/requests")
	check(committee, "/admin")
	checkPreview(first, "Front wheel", "Rear wheel")
	checkPreview(second, "Rear wheel", "Front wheel")
}
