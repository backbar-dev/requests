package web

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestQueueOrigin(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.Pack, site.Native = "chartroom", true
	s := newServer(t, site)
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	s.Store.WithClock(func() time.Time { return now })
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	get := func(person testkit.Identity, path string) string {
		path, _, _ = strings.Cut(path, "#")
		w := s.request(person, "GET", path, nil, nil)
		assertResponse(t, w, 200, "")
		return w.Body.String()
	}
	post := func(who testkit.Identity, path string, values url.Values) string {
		now = now.Add(time.Second)
		w := s.request(who, "POST", path, values, nil)
		assertResponse(t, w, 303, "")
		return w.Header().Get("Location")
	}
	one := func(body, pattern string) string {
		t.Helper()
		links := regexp.MustCompile(pattern).FindAllStringSubmatch(body, -1)
		if len(links) != 1 {
			t.Fatalf("expected one %s, got %d", pattern, len(links))
		}
		return html.UnescapeString(links[0][1])
	}
	submit := func(body string) string {
		return strings.TrimSuffix(post(member, "/requests", url.Values{"title": {"Trolley"}, "body": {body}, "category": {"maintenance"}, "resource": {"ramp"}}), "?saved=submitted")
	}
	path := submit("Front wheel")
	id := strings.TrimPrefix(path, "/requests/")
	for i := 0; i < 30; i++ {
		p := submit("Rear wheel")
		for _, state := range []string{"in_progress", "resolved"} {
			post(committee, p+"/progress", url.Values{"status": {state}})
		}
	}
	older := func(person testkit.Identity, list string) string {
		return one(get(person, list), `href="([^"]+)">Older requests</a>`)
	}
	visit := func(person testkit.Identity, list string) string {
		t.Helper()
		link := one(get(person, list), `class="queue-row-link" href="([^"]+)"`)
		if !strings.HasPrefix(link, path+"?") {
			t.Fatal("lost queue context")
		}
		return link
	}
	check := func(person testkit.Identity, link, list string, present bool) {
		t.Helper()
		detail := get(person, link)
		if !strings.Contains(detail, "Front wheel") {
			t.Fatal("wrong thread")
		}
		back := one(detail, `class="breadcrumbs"><a href="([^"]+)"`)
		u, err := url.Parse(back)
		if err != nil || u.Fragment != "request-"+id {
			t.Fatal("missing exact target")
		}
		q := u.Query()
		q.Del("returning")
		u.RawQuery = q.Encode()
		if u.RequestURI() != list {
			t.Fatal("wrong list", u.RequestURI())
		}
		landing := get(person, back)
		if strings.Count(landing, `id="request-`+id+`"`) != 1 {
			t.Fatal("missing or duplicate focus destination")
		}
		if strings.Contains(landing, `class="queue-row-link" href="`+path+`?`) != present {
			t.Fatal("wrong row")
		}
		if !present {
			if strings.Contains(landing, `class="queue-preview"`) {
				t.Fatal("competing preview")
			}
			reopen := one(landing, `href="([^"]+)">Open this request</a>`)
			if !strings.HasPrefix(reopen, path+"?") {
				t.Fatal("missing direct return context")
			}
			again := one(get(person, reopen), `class="breadcrumbs"><a href="([^"]+)"`)
			if again != back || one(get(person, again), `href="([^"]+)">Open this request</a>`) != reopen {
				t.Fatal("lost context on second return")
			}
		}
	}
	report := "/admin/report"
	link := visit(committee, report)
	check(committee, link, report, true)
	notes := one(get(committee, link), `href="([^"]+)">Open internal notes</a>`)
	notePost := one(get(committee, notes), `<form action="([^"]+/notes[^"]*)"`)
	noteLoc := post(committee, notePost, url.Values{"body": {"Private note"}})
	if one(get(committee, noteLoc), `href="([^"]+)">Conversation</a>`) != link {
		t.Fatal("lost context from notes")
	}
	for _, bad := range []string{"from=report", "from=unknown", "from=requests&before=bad", "from=inbox&from=requests"} {
		if one(get(member, path+"?"+bad), `class="breadcrumbs"><a href="([^"]+)"`) != "/requests#request-"+id {
			t.Fatal("unexpected context")
		}
	}
	previous := older(member, "/requests")
	oldLink := visit(member, previous)
	check(member, oldLink, previous, true)
	for _, list := range []string{"/admin", "/requests"} {
		page := older(committee, list)
		check(committee, visit(committee, page), page, true)
	}
	act := func(suffix, key, value string) string {
		action := one(get(committee, link), `<form action="([^"]+/`+suffix+`[^"]*)"`)
		return post(committee, action, url.Values{key: {value}})
	}
	fragment := s.request(committee, "POST", path+"/comments?from=report", url.Values{"body": {"Check the wheel."}}, map[string]string{"HX-Request": "true"})
	assertResponse(t, fragment, 200, `hx-post="`+path+`/comments?from=report"`)
	assertAbsent(t, fragment, "Private note")
	link = act("comments", "body", "We will inspect it.")
	check(committee, link, report, true)
	// Public replies move the thread ahead of the old page cursor.
	check(member, oldLink, previous, false)
	first := regexp.MustCompile(`class="queue-row-link" href="([^"]+)"`).FindStringSubmatch(get(member, "/requests"))
	if len(first) != 2 || first[1] != path {
		t.Fatal("shared reply did not move the request to the top")
	}
	link = act("progress", "status", "in_progress")
	check(committee, link, report, true)
	check(member, oldLink, previous, false)
	link = act("progress", "status", "resolved")
	other := submit("Other work")
	check(committee, link, report, false)
	if one(get(committee, report), `class="queue-row-link" href="([^"]+)"`) != other+"?from=report" {
		t.Fatal("other item lost")
	}
}
