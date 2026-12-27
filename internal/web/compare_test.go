package web

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestMemberComparison(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.Pack, site.Native = "chartroom", true
	s := newServer(t, site)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	other := testkit.Identity{Email: "other@example.invalid", Roles: []string{"user"}}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	submit := func(who testkit.Identity, title, body string) string {
		t.Helper()
		w := s.request(who, "POST", "/requests", url.Values{"title": {title}, "body": {body}, "category": {"maintenance"}, "resource": {"ramp"}}, nil)
		assertResponse(t, w, 303, "")
		return strings.Split(w.Header().Get("Location"), "?")[0]
	}
	front := submit(member, "Trolley", "Front wheel\nPrivate continuation")
	submit(other, "Trolley", "Other author")
	const compare = "/requests?compare=1"
	single := s.request(member, "GET", compare, nil, nil)
	assertAbsent(t, single, "Front wheel")
	assertAbsent(t, single, "Compare my descriptions")
	rear := submit(member, "Trolley", "Rear wheel <test> "+strings.Repeat("界", 60)+"Private suffix")
	submit(member, "Sail", "Unique description")
	ordinary := s.request(member, "GET", "/requests", nil, nil)
	assertResponse(t, ordinary, 200, "Compare my descriptions")
	assertAbsent(t, ordinary, "Front wheel")
	shown := s.request(member, "GET", compare, nil, nil)
	assertResponse(t, shown, 200, "Hide descriptions")
	for _, text := range []string{"Private continuation", "Private suffix", "Unique description", "Other author", "<test>"} {
		assertAbsent(t, shown, text)
	}
	for path, cue := range map[string]string{front: "Front wheel", rear: "Rear wheel &lt;test&gt;"} {
		link := regexp.MustCompile(`(?s)<a class="queue-row-link" href="` + regexp.QuoteMeta(path) + `\?compare=1&amp;from=requests"[^>]*>(.*?)</a>`).FindString(shown.Body.String())
		if !strings.Contains(link, cue) || strings.Count(shown.Body.String(), cue) != 1 {
			t.Fatal("cue and destination mismatch")
		}
	}
	report := s.request(committee, "GET", "/admin/report?compare=1", nil, nil)
	for _, text := range []string{"Front wheel", "Rear wheel", "Hide descriptions", "Compare my descriptions"} {
		assertAbsent(t, report, text)
	}
	assertAbsent(t, s.request(other, "GET", compare, nil, nil), "Front wheel")

	// Put the original pair on the next page behind another repeated title.
	for range 30 {
		submit(member, "Shed", "Door needs attention")
	}
	older := func(list string) string {
		t.Helper()
		page := s.request(member, "GET", list, nil, nil)
		link := regexp.MustCompile(`href="([^"]+)">Older requests</a>`).FindStringSubmatch(page.Body.String())
		if link == nil {
			t.Fatal("missing older requests link")
		}
		return html.UnescapeString(link[1])
	}
	plain := older("/requests")
	assertAbsent(t, s.request(member, "GET", plain, nil, nil), "Front wheel")
	compared := older(compare)
	page := s.request(member, "GET", compared, nil, nil)
	assertResponse(t, page, 200, "Front wheel")
	assertResponse(t, page, 200, "Rear wheel")
	assertResponse(t, page, 200, `href="`+html.EscapeString(plain)+`">Hide descriptions`)
	assertAbsent(t, page, "Private continuation")

	// A new request belongs at the top, but the member was reading an older page.
	link := func(body, pattern string) string {
		t.Helper()
		match := regexp.MustCompile(pattern).FindStringSubmatch(body)
		if match == nil {
			t.Fatalf("missing %s", pattern)
		}
		return html.UnescapeString(match[1])
	}
	send := link(page.Body.String(), `href="([^"]+)">Send a request</a>`)
	form := s.request(member, "GET", send, nil, nil)
	assertResponse(t, form, 200, `href="`+html.EscapeString(compared)+`">Cancel</a>`)
	action := link(form.Body.String(), `<form action="([^"]+)" method="post" class="request-form"`)
	attempt := link(form.Body.String(), `name="attempt" value="([^"]+)"`)
	fields := url.Values{"title": {"Sail repair"}, "category": {"maintenance"}, "resource": {"ramp"}, "attempt": {attempt}}
	invalid := s.request(member, "POST", action, fields, nil)
	assertResponse(t, invalid, 422, `action="`+html.EscapeString(action)+`"`)
	fields.Set("body", "The seam is coming apart.")
	saved := s.request(member, "POST", action, fields, nil)
	assertResponse(t, saved, 303, "")
	receipt := s.request(member, "GET", saved.Header().Get("Location"), nil, nil)
	assertResponse(t, receipt, 200, "Sail repair")
	back := link(receipt.Body.String(), `class="breadcrumbs"><a href="([^"]+)"`)
	if back != compared {
		t.Fatalf("after sending, got %q, want %q", back, compared)
	}
	reopened := s.request(member, "GET", back, nil, nil)
	assertResponse(t, reopened, 200, "Front wheel")
	assertAbsent(t, reopened, "This request isn’t on this page")
	latest := link(reopened.Body.String(), `href="([^"]+)">Latest requests</a>`)
	assertResponse(t, s.request(member, "GET", latest, nil, nil), 200, "Sail repair")
}
