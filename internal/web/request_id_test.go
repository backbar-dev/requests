package web

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestChartroomRequestID(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.Pack, site.Native = "chartroom", true
	s := newServer(t, site)
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	s.Store.WithClock(func() time.Time { return now })
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	create := func(body string) string {
		now = now.Add(time.Second)
		w := s.request(member, "POST", "/requests", url.Values{"title": {"Trolley"}, "body": {body}, "category": {"maintenance"}, "resource": {"ramp"}}, nil)
		assertResponse(t, w, 303, "")
		path, ok := strings.CutSuffix(w.Header().Get("Location"), "?saved=submitted")
		if !ok || !strings.HasPrefix(path, "/requests/") {
			t.Fatal("missing submission destination")
		}
		return path
	}
	front, rear := create("Front wheel"), create("Rear wheel")
	if front == rear {
		t.Fatal("expected distinct requests")
	}
	bodies := map[string]string{front: "Front wheel", rear: "Rear wheel"}
	links := regexp.MustCompile(`(?s)<a class="queue-row-link" href="([^"]+)"[^>]*>(.*?)</a>`)
	reference := regexp.MustCompile(`Reference <span class="figures">([^<]+)</span>`)
	check := func(who testkit.Identity, list, suffix string, order ...string) {
		t.Helper()
		queue := s.request(who, "GET", list, nil, nil)
		assertResponse(t, queue, 200, "Trolley")
		assertAbsent(t, queue, "Front wheel")
		assertAbsent(t, queue, "Rear wheel")
		rows := links.FindAllStringSubmatch(queue.Body.String(), -1)
		if len(rows) != len(order) {
			t.Fatalf("%s: unexpected row count %d", list, len(rows))
		}
		references := make(map[string]bool, len(order))
		for i, path := range order {
			href, row := rows[i][1], rows[i][2]
			id := strings.TrimPrefix(path, "/requests/")
			foundReference := reference.FindStringSubmatch(row)
			if href != path+suffix || len(foundReference) != 2 || foundReference[1] == id || len(foundReference[1]) >= len(id) ||
				strings.Contains(row, id) || strings.Contains(row, "Request ID") {
				t.Fatalf("%s row %d: short reference and destination must match the same submission", list, i)
			}
			references[foundReference[1]] = true
			detail := s.request(who, "GET", href, nil, nil)
			assertResponse(t, detail, 200, bodies[path])
			_, rest, ok := strings.Cut(detail.Body.String(), `<header class="page-head requests-heading">`)
			header, _, end := strings.Cut(rest, `</header>`)
			detailCue := `Request ID <span class="figures">` + id + `</span>`
			if !ok || !end || !strings.Contains(header, detailCue) {
				t.Fatalf("%s row %d: missing thread ID", list, i)
			}
		}
		if len(references) != len(order) {
			t.Fatalf("%s: matching titles need distinct references", list)
		}
	}
	both := func(first, second string) {
		t.Helper()
		check(member, "/requests", "", first, second)
		check(committee, "/admin/report", "?from=report", first, second)
	}
	both(rear, front)
	now = now.Add(time.Second)
	assertResponse(t, s.request(committee, "POST", front+"/progress", url.Values{"status": {"in_progress"}}, nil), 303, "")
	both(front, rear)
}
