package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestSouthBayClubVisitCountsOnlyPublicComments(t *testing.T) {
	testkit.SkipInMutationRun(t)
	site := nativeSite
	site.Pack, site.Native = "chartroom", true
	site.ClubVisit = true
	s := newServer(t, site)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	committee := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}

	const title = "Check the launching trolley"
	created := s.request(member, http.MethodPost, "/requests", url.Values{
		"title": {title}, "body": {"The wheel needs a check."}, "category": {"maintenance"}, "resource": {"ramp"},
	}, nil)
	assertResponse(t, created, http.StatusSeeOther, "")
	thread, _, _ := strings.Cut(created.Header().Get("Location"), "?")
	if !strings.HasPrefix(thread, "/requests/") {
		t.Fatalf("unexpected request location %q", created.Header().Get("Location"))
	}

	count := func(want string) {
		t.Helper()
		page := s.request(member, http.MethodGet, "/requests", nil, nil)
		assertResponse(t, page, http.StatusOK, title)
		assertResponse(t, page, http.StatusOK, "https://southbay.backbar.run/handbook/")
		if want == "" {
			assertAbsent(t, page, "1 comment</strong>", "2 comments</strong>")
			return
		}
		assertResponse(t, page, http.StatusOK, "<strong>"+want+"</strong>")
	}

	const firstNote = "Staff note before replying."
	assertResponse(t, s.request(committee, http.MethodPost, "/admin"+thread+"/notes", url.Values{"body": {firstNote}}, nil), http.StatusSeeOther, "")
	assertResponse(t, s.request(committee, http.MethodPost, thread+"/progress", url.Values{"status": {"in_progress"}}, nil), http.StatusSeeOther, "")
	count("")

	conversation := s.request(committee, http.MethodGet, thread, nil, nil)
	assertResponse(t, conversation, http.StatusOK, title)
	attempt := regexp.MustCompile(`name="attempt" value="([^"]+)"`).FindStringSubmatch(conversation.Body.String())
	if len(attempt) != 2 {
		t.Fatal("comment form has no attempt key")
	}
	const reply = "The wheel is secure after inspection."
	assertResponse(t, s.request(committee, http.MethodPost, thread+"/comments", url.Values{
		"attempt": {attempt[1]}, "body": {reply},
	}, nil), http.StatusSeeOther, "")
	count("1 comment")

	const secondNote = "Staff follow-up after the reply."
	assertResponse(t, s.request(committee, http.MethodPost, "/admin"+thread+"/notes", url.Values{"body": {secondNote}}, nil), http.StatusSeeOther, "")
	assertResponse(t, s.request(committee, http.MethodPost, thread+"/progress", url.Values{"status": {"resolved"}}, nil), http.StatusSeeOther, "")
	count("1 comment")
	private := s.request(member, http.MethodGet, "/admin"+thread+"/notes", nil, nil)
	assertResponse(t, private, http.StatusForbidden, "")
	assertAbsent(t, private, firstNote, secondNote)
}
