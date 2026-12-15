//go:build kittest

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func matrixInternalNotesStayWithTheirRequest(t *testing.T) {
	s := newServer(t, nativeSite)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}, Team: testkit.TeamA}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}, Team: testkit.TeamA}
	requests := [3]struct {
		title, body, note, path string
	}{
		{title: "Check the trolley tyre", body: "The front tyre is flat.", note: "The spare tyre is in the boat shed."},
		{title: "Check the clubroom window", body: "The window latch is loose.", note: "The committee has booked a repair."},
		{title: "Check the other shed", body: "The other door sticks.", note: "The other team ordered a hinge."},
	}
	inTeam := func(i int, who testkit.Identity) testkit.Identity {
		if i == 2 {
			who.Team = testkit.TeamB
		}
		return who
	}
	for i := range requests {
		req := &requests[i]
		created := s.request(inTeam(i, member), http.MethodPost, "/requests", url.Values{
			"title": {req.title}, "body": {req.body}, "category": {"maintenance"},
		}, nil)
		assertResponse(t, created, http.StatusSeeOther, "")
		req.path, _, _ = strings.Cut(created.Header().Get("Location"), "?")
		id, ok := strings.CutPrefix(req.path, "/requests/")
		if !ok || !queueID(id) {
			t.Fatalf("invalid details path for %q: %q", req.title, req.path)
		}
	}
	if requests[0].path == requests[1].path {
		t.Fatal("two requests returned the same details path")
	}
	for i, req := range requests {
		path := "/admin" + req.path + "/notes"
		created := s.request(inTeam(i, committee), http.MethodPost, path, url.Values{"body": {req.note}}, nil)
		assertResponse(t, created, http.StatusSeeOther, "")
		if got := created.Header().Get("Location"); got != path+"?saved=note" {
			t.Fatalf("notes redirect for %q is %q", req.title, got)
		}
	}
	for i, req := range requests {
		t.Run(req.title, func(t *testing.T) {
			path := "/admin" + req.path + "/notes"
			member, committee := inTeam(i, member), inTeam(i, committee)
			others := []string{requests[(i+1)%3].note, requests[(i+2)%3].note}
			outsider := committee
			outsider.Team = testkit.TeamB
			if committee.Team == testkit.TeamB {
				outsider.Team = testkit.TeamA
			}
			foreign := s.request(outsider, http.MethodGet, path, nil, nil)
			assertResponse(t, foreign, http.StatusNotFound, "")
			assertAbsent(t, foreign, req.note)
			notes := s.request(committee, http.MethodGet, path, nil, nil)
			assertResponse(t, notes, http.StatusOK, "<h1>"+req.title+"</h1>")
			assertResponse(t, notes, http.StatusOK, `<p class="message-body">`+req.note+`</p>`)
			assertAbsent(t, notes, others...)

			refused := s.request(member, http.MethodGet, path, nil, nil)
			assertResponse(t, refused, http.StatusForbidden, "")
			assertAbsent(t, refused, requests[0].note, requests[1].note, requests[2].note)

			for _, reader := range []testkit.Identity{member, committee} {
				conversation := s.request(reader, http.MethodGet, req.path, nil, nil)
				assertResponse(t, conversation, http.StatusOK, req.body)
				assertAbsent(t, conversation, requests[0].note, requests[1].note, requests[2].note)
			}
		})
	}
}
