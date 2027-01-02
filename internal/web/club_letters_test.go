package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"

	"github.com/backbar-dev/requests/internal/store"
)

func TestClubLetters(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(t, nativeSite, clubDataset(t, visitA, string(seed)))
	s := server.app
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", "admin"}}
	m, a := member.Gateway(), admin.Gateway()
	m.Name, a.Name = "Club visitor", "Club visitor"
	if s.commentByline(m) != "Member" || s.commentByline(a) != "Sailing committee" {
		t.Fatal("identical display names must still give distinct public bylines")
	}
	if ordinary := (&Server{}).commentByline(m); ordinary != m.Display() {
		t.Fatal("ordinary installation changed its comment byline")
	}

	inbox := func(want int) []clubLetter {
		t.Helper()
		letters, err := s.clubLetters(t.Context())
		if err != nil || len(letters) != want {
			t.Fatalf("got %d notices, want %d (error %v)", len(letters), want, err)
		}
		for i, l := range letters {
			if !queueID(l.Record) || l.At <= 0 || i > 0 && l.At > letters[i-1].At || l.Subject == "" || l.Body == "" {
				t.Fatalf("incomplete or out-of-order notice at %d", i)
			}
			if !strings.Contains(l.Subject, l.Record[20:]) || strings.ContainsAny(l.Subject+l.Body, "@<>") || strings.Contains(l.Subject+l.Body, "PRIVATE") {
				t.Fatal("expected only fixed text and the short reference")
			}
			switch l.Kind {
			case "request":
				if strings.Contains(l.Subject, " request resolved · ") {
					if l.Account != "member" || l.Comment != "" || l.Body != "The club marked this request as resolved. Open it to review the result." {
						t.Fatal("incorrect member resolution notice")
					}
				} else if l.Account != "admin" || l.Comment != "" {
					t.Fatal("incorrect request notice")
				}
			case "reply":
				if !queueID(l.Comment) || !strings.HasPrefix(l.Subject, "Re: ") {
					t.Fatal("missing reply reference")
				}
			default:
				t.Fatal("unexpected activity")
			}
		}
		return letters
	}
	counts := map[string]int{}
	foundBriefing := false
	foundEnquiryNotice := false
	foundGeneralResolution := false
	for _, l := range inbox(11) {
		if !l.Sample {
			t.Fatal("unmarked sample")
		}
		counts[l.Account]++
		if l.Comment == "01KBP000000000000000000011" {
			for _, ms := range []int64{l.At, l.At - 1} {
				target := fmt.Sprintf("/requests/%s?notice=%d&reply=%s", l.Record, ms, l.Comment)
				res := server.request(member, http.MethodGet, target, nil, nil)
				gone := ms != l.At
				if res.Code != http.StatusOK || strings.Contains(res.Body.String(), `id="comment-`+l.Comment+`"`) == gone ||
					strings.Contains(res.Body.String(), "That message is no longer") != gone {
					t.Errorf("notice at %d opened the wrong conversation (status %d)", ms, res.Code)
				}
			}
			foundBriefing = l.Subject == "Re: Junior sailing briefing · 000002" &&
				l.Body == "There’s room for all 30. Which day and time should we check?"
		}
		if l.Kind == "request" && l.Record == "01KBP000000000000000000001" {
			for _, ms := range []int64{l.At, l.At - 1} {
				target := fmt.Sprintf("/requests/%s?notice=%d", l.Record, ms)
				res := server.request(admin, http.MethodGet, target, nil, nil)
				gone := ms != l.At
				if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "That message is no longer") != gone {
					t.Errorf("enquiry notice at %d opened the wrong conversation (status %d)", ms, res.Code)
				}
			}
			foundEnquiryNotice = l.Account == "admin"
		}
		if strings.Contains(l.Subject, " request resolved · ") {
			if l.Record == "01KBP000000000000000000004" {
				foundGeneralResolution = l.Account == "member" && l.Sample &&
					l.Subject == "General request resolved · 000004"
			}
			for _, ms := range []int64{l.At, l.At - 1} {
				target := fmt.Sprintf("/requests/%s?notice=%d", l.Record, ms)
				res := server.request(member, http.MethodGet, target, nil, nil)
				gone := ms != l.At
				if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "That message is no longer") != gone {
					t.Errorf("resolution notice at %d opened the wrong conversation (status %d)", ms, res.Code)
				}
			}
		}
	}
	if !foundBriefing {
		t.Fatal("missing the committee’s question about the junior briefing")
	}
	if !foundEnquiryNotice {
		t.Fatal("missing the administrator’s launching trolley enquiry notice")
	}
	if !foundGeneralResolution {
		t.Fatal("missing the member’s general request resolution notice")
	}
	if counts["admin"] != 6 || counts["member"] != 5 {
		t.Fatal("incorrect sample recipients")
	}

	// New comments on an example are never sample data. Unknown bylines
	// and internal notes do not contribute a public notice.
	const requestID = "01KBP000000000000000000001"
	when := time.Now().UTC()
	s.store.WithClock(func() time.Time { return when })
	reply := func(who testkit.Identity, byline string) string {
		t.Helper()
		when = when.Add(time.Second)
		ctx := who.Context(t.Context())
		grant, err := s.own.CreateUnder(ctx, store.Comments, requestID)
		if err != nil {
			t.Fatal(err)
		}
		id, err := s.store.AddCommentOnce(ctx, grant, byline, "PRIVATE reply", byline)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	question := reply(member, s.commentByline(m))
	answer := reply(admin, s.commentByline(a))
	reply(admin, "Unknown visitor")
	latest := inbox(13)
	if latest[0].Subject != "Re: Launching trolley 3 · 000001" || latest[0].Body != "The sailing committee replied to your request." {
		t.Fatal("new reply should retain the thread subject without repeating the sample report")
	}
	if latest[0].Comment != answer || latest[0].Account != "member" || latest[0].Sample ||
		latest[1].Comment != question || latest[1].Account != "admin" || latest[1].Sample {
		t.Fatal("fresh replies missing or misdirected")
	}
	for _, ms := range []int64{latest[0].At, latest[0].At - 1} {
		res := server.request(member, http.MethodGet,
			fmt.Sprintf("/requests/%s?notice=%d&reply=%s", requestID, ms, answer), nil, nil)
		gone := ms != latest[0].At
		if res.Code != http.StatusOK || strings.Contains(res.Body.String(), `id="comment-`+answer+`"`) == gone ||
			strings.Contains(res.Body.String(), "That message is no longer") != gone {
			t.Errorf("reply notice at %d opened the wrong conversation (status %d)", ms, res.Code)
		}
	}
	submit := func(who testkit.Identity) string {
		t.Helper()
		ctx := who.Context(t.Context())
		grant, err := s.own.Create(ctx, store.Requests)
		if err != nil {
			t.Fatal(err)
		}
		sub := store.Submission{Title: "PRIVATE title", Body: "PRIVATE text <member@example.com>", Category: "general"}
		record, err := s.store.AddRequest(ctx, grant, who.Gateway().Display(), sub)
		if err != nil {
			t.Fatal(err)
		}
		return record.ID
	}
	submit(testkit.Identity{Email: "other@example.com", Roles: []string{"user"}})
	created := submit(member)
	if l := inbox(14)[0]; l.Record != created || l.Sample || l.At != when.UnixMilli() || l.Subject != "General request · "+created[20:] {
		t.Fatal("new request metadata mismatch")
	}
	for range 25 {
		submit(member)
	}
	latest = inbox(20)
	for i, l := range latest[:19] {
		if l.Account != "admin" || i > 0 && latest[i-1].Record <= l.Record {
			t.Fatal("unstable request ordering")
		}
	}
	if latest[19].Comment != answer {
		t.Fatal("newer submissions displaced the last committee reply")
	}
	s.cfg.PublicURL += ".invalid"
	inbox(0)
	s.cfg.PublicURL = clubURL

	db, err := sqlitex.Open(s.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkMailReset(t, s, func() {
		if _, err = db.Exec("UPDATE demo_generation SET value = ? WHERE id = 1", visitB); err != nil {
			t.Fatal(err)
		}
	})
	if got, err := s.clubLetters(t.Context()); !errors.Is(err, store.ErrVisitEnded) || len(got) > 0 {
		t.Fatal("stale demo returned notices")
	}
}

func TestClubLettersEmptyDemo(t *testing.T) {
	s := newServer(t, nativeSite, clubDataset(t, visitA)).app
	if got, err := s.clubLetters(t.Context()); err != nil || len(got) != 0 {
		t.Fatal("empty demo should have no activity")
	}
}

func TestLiveResolutionOfExampleRequest(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(t, nativeSite, clubDataset(t, visitA, string(seed)))
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", AdminRole}}
	const id = "01KBP000000000000000000002"
	assertResponse(t, server.request(admin, http.MethodPost, "/requests/"+id+"/progress", url.Values{
		"status": {store.Resolved}, "demo_generation": {visitA},
	}, map[string]string{"Origin": clubURL}), http.StatusSeeOther, "")
	letters, err := server.app.clubLetters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, letter := range letters {
		if letter.Record == id && strings.Contains(letter.Subject, "request resolved") {
			if letter.Sample || letter.Account != "member" {
				t.Fatal("the member should see a fresh resolution, even for an example request")
			}
			return
		}
	}
	t.Fatal("missing resolution for the example request")
}

func TestClubResolutionNoticeReopensOnlyTheMatchingMemberRequest(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(t, nativeSite, clubDataset(t, visitA, string(seed)))
	s := server.app
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", AdminRole}}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s.store.WithClock(func() time.Time { return now })

	grant, err := s.own.Create(member.Context(t.Context()), store.Requests)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.store.AddRequest(member.Context(t.Context()), grant, "Member", store.Submission{
		Title: "PRIVATE repair title", Body: "PRIVATE repair description", Category: "maintenance",
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	assertResponse(t, server.request(admin, http.MethodPost, "/requests/"+created.ID+"/progress", url.Values{
		"status": {store.InProgress}, "demo_generation": {visitA},
	}, map[string]string{"Origin": clubURL}), http.StatusSeeOther, "")
	beforeResolution, err := s.clubLetters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, letter := range beforeResolution {
		if letter.Record == created.ID && strings.HasPrefix(letter.Subject, "Maintenance request resolved · ") {
			t.Fatal("in-progress work produced a resolution notice")
		}
	}
	now = now.Add(time.Second)
	resolutionAt := now.UnixMilli()
	assertResponse(t, server.request(admin, http.MethodPost, "/requests/"+created.ID+"/progress", url.Values{
		"status": {store.Resolved}, "demo_generation": {visitA},
	}, map[string]string{"Origin": clubURL}), http.StatusSeeOther, "")

	letters, err := s.clubLetters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var found *clubLetter
	for i := range letters {
		if letters[i].Record == created.ID && strings.HasPrefix(letters[i].Subject, "Maintenance request resolved · ") {
			found = &letters[i]
		}
	}
	if found == nil || found.Account != "member" || found.Kind != "request" || found.Comment != "" || found.At != resolutionAt ||
		found.Subject != "Maintenance request resolved · "+created.ID[20:] ||
		found.Body != "The club marked this request as resolved. Open it to review the result." || found.Sample ||
		strings.Contains(found.Subject+found.Body, "PRIVATE") {
		t.Fatalf("unexpected resolution notice: %+v", found)
	}

	for _, tc := range []struct {
		stamp int64
		valid bool
	}{{resolutionAt, true}, {resolutionAt - 1, false}} {
		res := server.request(member, http.MethodGet,
			fmt.Sprintf("/requests/%s?notice=%d", created.ID, tc.stamp), nil, nil)
		unavailable := strings.Contains(res.Body.String(), "That message is no longer")
		if res.Code != http.StatusOK || unavailable == tc.valid {
			t.Fatalf("resolution notice at %d did not validate against its request (HTTP %d)", tc.stamp, res.Code)
		}
	}
	wrongRequest := server.request(member, http.MethodGet,
		fmt.Sprintf("/requests/01KBP000000000000000000001?notice=%d", resolutionAt), nil, nil)
	if wrongRequest.Code != http.StatusOK || !strings.Contains(wrongRequest.Body.String(), "That message is no longer") {
		t.Fatal("resolution time was accepted for a different request")
	}
}
