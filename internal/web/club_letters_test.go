package web

import (
	"errors"
	"fmt"
	"net/http"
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
				if l.Account != "admin" || l.Comment != "" {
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
	for _, l := range inbox(9) {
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
	}
	if !foundBriefing {
		t.Fatal("missing the committee’s question about the junior briefing")
	}
	if !foundEnquiryNotice {
		t.Fatal("missing the administrator’s launching trolley enquiry notice")
	}
	if counts["admin"] != 6 || counts["member"] != 3 {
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
	latest := inbox(11)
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
	if l := inbox(12)[0]; l.Record != created || l.Sample || l.At != when.UnixMilli() || l.Subject != "General request · "+created[20:] {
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
