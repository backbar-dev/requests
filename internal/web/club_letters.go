package web

import (
	"context"
	"net/url"
	"strconv"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

var (
	clubMailRequests = ownership.Unrestricted("requests", "The public South Bay demo lists only request references, categories and times for fictional member enquiries.")
	clubMailComments = ownership.Unrestricted("comments", "The public South Bay demo uses reply references and times to show activity between its two fictional accounts without publishing comment text or names.")
	clubMailChanges  = ownership.Unrestricted("status_changes", "The public South Bay demo preserves conversation history limits and lists fixed resolution notices for member-owned requests.")
)

// Reserve the two public bylines for the demo accounts. The comment grant
// and the person recording it are independent of this display label.
func (s *Server) commentByline(id gateway.Identity) string {
	if !s.site.ClubVisit || s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return id.Display()
	}
	switch {
	case id.Email == "admin@example.com" && id.HasRole(AdminRole):
		return "Sailing committee"
	case id.Email == "member@example.com" && !id.HasRole(AdminRole) && !volunteerView(id):
		return "Member"
	default:
		return "Visitor"
	}
}

// Fixed summaries of the member conversations in cmd/seed/testdata/requests.sql.
// A new reply inherits the subject, but only the original events get sample copy.
var sampleEnquiries = map[string]struct{ subject, body string }{
	"01KBP000000000000000000001": {"Launching trolley 3", "The left wheel is stuck. The tagged trolley is beside the ramp."},
	"01KBP000000000000000000002": {"Junior sailing briefing", "Can 24 sailors and six parents use the clubroom if the weather turns?"},
	"01KBP000000000000000000003": {"Training dinghy 2", "The rack label has come off. Can someone replace it?"},
	"01KBP000000000000000000004": {"Spare paddles", "We found two paddles in the race box. Where do they go?"},
	"01KBP000000000000000000006": {"Wednesday clubroom hire", "A group of 24 needs the galley and access from 10.15 am for an 11 am start."},
}

// Only the two original decisions belong to the example. Committee
// actions during this visit are live even on a preloaded request.
var sampleResolutions = map[string]string{
	"01KBP000000000000000000003": "01KBP000000000000000000033",
	"01KBP000000000000000000004": "01KBP000000000000000000035",
}

var sampleReplies = map[string]string{
	"01KBP000000000000000000011": "There’s room for all 30. Which day and time should we check?",
	"01KBP000000000000000000012": "Rack 2 has a new label. Can you see it from the shed door?",
	"01KBP000000000000000000013": "Please hang both paddles on the blue hooks inside the boat shed.",
	"01KBP000000000000000000014": "Both paddles are back on the hooks.",
}

func matchesClubNotice(query url.Values, request store.Request, entries []store.Entry) bool {
	at, err := strconv.ParseInt(query.Get("notice"), 10, 64)
	if err != nil || at <= 0 {
		return false
	}
	if !query.Has("reply") {
		if at == request.Created.UnixMilli() {
			return true
		}
		for _, e := range entries {
			if e.Status == store.Resolved && at == e.When.UnixMilli() {
				return true
			}
		}
		return false
	}
	for _, e := range entries {
		if e.ID == query.Get("reply") && e.Status == "" && at == e.When.UnixMilli() {
			return true
		}
	}
	return false
}

func (s *Server) clubLetters(ctx context.Context) ([]clubLetter, error) {
	if !s.site.ClubVisit || s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return nil, nil
	}
	messages, err := s.store.ClubMessages(ctx, clubMailRequests.Scope(), clubMailComments.Scope(), clubMailChanges.Scope())
	if err != nil {
		return nil, err
	}
	letters := make([]clubLetter, 0, len(messages))
	for _, m := range messages {
		enquiry, sample := sampleEnquiries[m.Record]
		category := map[string]string{"general": "General", "administration": "Administration", "maintenance": "Maintenance"}[m.Category]
		if category == "" {
			continue
		}
		if m.Status == store.Resolved {
			letters = append(letters, clubLetter{
				Account: "member", Kind: "request", Record: m.Record, At: m.At.UnixMilli(),
				Subject: category + " request resolved · " + m.Record[len(m.Record)-6:],
				Body:    "The club marked this request as resolved. Open it to review the result.",
				Sample:  m.Comment != "" && sampleResolutions[m.Record] == m.Comment,
			})
			continue
		}
		if !sample {
			enquiry.subject = category + " request"
			enquiry.body = "A member sent the committee a new request."
		}
		l := clubLetter{Account: "admin", Kind: "request", Record: m.Record, Comment: m.Comment, At: m.At.UnixMilli(),
			Subject: enquiry.subject + " · " + m.Record[len(m.Record)-6:],
			Body:    enquiry.body, Sample: sample}
		if m.Comment != "" {
			l.Kind = "reply"
			l.Subject = "Re: " + l.Subject
			l.Body = "The member added a reply to the conversation."
			if m.ToMember {
				l.Account = "member"
				l.Body = "The sailing committee replied to your request."
			}
			body, seededReply := sampleReplies[m.Comment]
			l.Sample = sample && seededReply
			if l.Sample {
				l.Body = body
			}
		}
		letters = append(letters, l)
	}
	return letters, nil
}
