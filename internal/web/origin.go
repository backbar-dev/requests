package web

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

func queueID(id string) bool {
	return len(id) == 26 && strings.Trim(id, "0123456789ABCDEFGHJKMNPQRSTVWXYZ") == ""
}

func validCursor(raw string) bool {
	stamp, id, ok := strings.Cut(raw, "/")
	_, err := time.Parse(time.RFC3339Nano, stamp)
	return ok && err == nil && queueID(id)
}

// The list is a closed choice, never a caller-supplied URL. Only carry a
// cursor that the list itself accepts. The normal record checks still apply.
func (s *Server) queueOrigin(r *http.Request) (list string, query url.Values) {
	if s.site.Pack != "chartroom" {
		return "", nil
	}
	q := r.URL.Query()
	name := q.Get("from")
	switch name {
	case "report", "inbox":
		if !identity(r).HasRole(AdminRole) {
			return "", nil
		}
		list = "/admin"
		if name == "report" {
			list += "/report"
		}
	case "requests", "compose":
		if name == "compose" && !memberView(r) {
			return "", nil
		}
		list = "/requests"
	default:
		return "", nil
	}
	if len(q["from"]) != 1 || len(q["before"]) > 1 {
		return "", nil
	}
	context := url.Values{"from": {name}}
	if list == "/requests" && comparing(r) {
		context.Set("compare", "1")
	}
	if before := q.Get("before"); before != "" {
		if !validCursor(before) {
			return "", nil
		}
		context.Set("before", before)
	}
	return list, context
}

func comparing(r *http.Request) bool {
	q := r.URL.Query()
	return len(q["compare"]) == 1 && q.Get("compare") == "1" && memberView(r)
}

func memberView(r *http.Request) bool {
	id := identity(r)
	return !id.HasRole(AdminRole) && !volunteerView(id)
}

// Compare only the member's own repeated titles on this page. No additional
// reads, query text, comments or internal notes enter the comparison.
func (v *inboxView) comparison(r *http.Request) {
	if v.Admin || r.URL.Path != "/requests" || !memberView(r) {
		return
	}
	author := identity(r).Email
	if author == "" {
		return
	}
	counts := make(map[string]int)
	for _, item := range v.Items {
		if item.AuthorEmail == author {
			counts[item.Title]++
		}
	}
	q := r.URL.Query()
	show := comparing(r)
	toggle := url.Values{}
	if before := q.Get("before"); before != "" {
		toggle.Set("before", before)
	}
	if !show {
		toggle.Set("compare", "1")
	}
	// Hire forms already show the distinguishing fields in each row.
	for i, item := range v.Items {
		if item.AuthorEmail != author || counts[item.Title] < 2 || v.RoomSummary(i) != "" {
			continue
		}
		v.CompareLink = "/requests"
		if len(toggle) > 0 {
			v.CompareLink += "?" + toggle.Encode()
		}
		if !show {
			return
		}
		if v.Cues == nil {
			v.Cues = make(map[string]string)
		}
		line, _, more := strings.Cut(item.Body, "\n")
		text := []rune(strings.TrimSpace(line))
		if len(text) > 48 {
			text = text[:48]
			more = true
		}
		cue := string(text)
		if more {
			cue += "…"
		}
		v.Cues[item.ID] = cue
	}
}

func (s *Server) queueLinks(r *http.Request, v *inboxView) {
	if s.site.Pack != "chartroom" {
		return
	}
	q := r.URL.Query()
	before := q.Get("before")
	name := "requests"
	switch r.URL.Path {
	case "/admin/report":
		name = "report"
	case "/admin":
		name = "inbox"
	}
	v.comparison(r)
	values := url.Values{}
	if name == "requests" && comparing(r) {
		values.Set("compare", "1")
	}
	if before != "" {
		if name == "requests" && memberView(r) {
			v.Heading = "Older requests"
			v.Empty = "There are no older requests on this page."
			v.Latest = "/requests"
			if values.Has("compare") {
				v.Latest += "?compare=1"
			}
		}
		values.Set("before", before)
	}
	if len(values) != 0 || name == "report" || (name == "requests" && v.Admin) {
		values.Set("from", name)
		v.Origin = "?" + values.Encode()
		if name == "requests" && memberView(r) {
			values.Set("from", "compose")
			v.SendOrigin = "?" + values.Encode()
		}
	}
	id := q.Get("returning")
	if len(q["returning"]) != 1 || !queueID(id) {
		return
	}
	for _, row := range v.Items {
		if row.ID == id {
			return
		}
	}
	v.Missing = id
}

// Only fixed South Bay tasks can offer a way back. The link and suggested
// subject come from the app, never from a supplied return URL or from a draft.
type clubTopic struct {
	origin, subject, resource string
	URL, Label                string
}

func (s *Server) clubTopic(r *http.Request) *clubTopic {
	if !s.site.ClubVisit || volunteerView(identity(r)) {
		return nil
	}
	q := r.URL.Query()
	if len(q["example"]) != 1 || q.Has("from") || q.Has("mail") {
		return nil
	}
	switch q.Get("example") {
	case "gear":
		return &clubTopic{"?example=gear", "Missing dinghy gear", "dinghy",
			"https://southbay.backbar.run/handbook/booking-club-boats/", "Back to the gear checklist"}
	case "race":
		return &clubTopic{"?example=race", "Race day at Brannock Point", "",
			"https://southbay.backbar.run/racing/regatta-2027/", "Back to the race timetable"}
	case "outing":
		return &clubTopic{"?example=outing", outingSubject(q), "",
			"https://bookings.demo.backbar.run/bookings#booking-history", "Back to sailing plans"}
	}
	return nil
}

// The two menu choices suggest an editable title. No plan identifier
// or free text crosses between apps, and a suggestion never creates a record.
func outingSubject(q url.Values) string {
	const fallback = "My sailing plan"
	if len(q["day"]) != 1 || len(q["session"]) != 1 {
		return fallback
	}
	day, err := time.Parse(time.DateOnly, q.Get("day"))
	if err != nil || (day.Weekday() != time.Saturday && day.Weekday() != time.Sunday) {
		return fallback
	}
	session := q.Get("session")
	if session != "Morning" && session != "Afternoon" {
		return fallback
	}
	return "Sailing plan for " + day.Format("Monday 2 January") + ", " + strings.ToLower(session)
}

// The form carries the same list through Cancel, validation and separate drafts.
func (s *Server) composeLinks(r *http.Request, v *submissionView) {
	if task := s.clubTopic(r); task != nil {
		v.Task, v.Origin = task, task.origin
		return
	}
	_, q := s.queueOrigin(r)
	if q.Get("from") != "compose" || len(q) == 1 {
		return
	}
	v.Origin = "?" + q.Encode()
	q.Del("from")
	v.Back = "?" + q.Encode()
}

func (s *Server) queueReturn(r *http.Request, v *threadView) {
	if task := s.clubTopic(r); task != nil {
		v.Task, v.Origin = task, task.origin
		return
	}
	list, q := s.queueOrigin(r)
	if list == "" {
		return
	}
	v.Origin = "?" + q.Encode()
	// A newly created request never occupied a row on the older page.
	v.FromOlder = q.Get("from") == "compose" && q.Has("before")
	q.Del("from")
	if !v.FromOlder {
		q.Set("returning", v.Request.ID)
	}
	v.Back = list + "?" + q.Encode()
	v.Report = list == "/admin/report"
}

func (s *Server) savedPath(r *http.Request, path, saved string) string {
	if task := s.clubTopic(r); task != nil {
		return path + task.origin + "&saved=" + saved
	}
	_, q := s.queueOrigin(r)
	if len(q) != 0 {
		return path + "?" + q.Encode() + "&saved=" + saved
	}
	return path + "?saved=" + saved
}

// Reference shortens display text only. Links always use the full ID.
// Extend the ending as needed to distinguish rows on this page; if no shorter
// suffix works, keep the complete ID so the reference remains unambiguous.
func (v inboxView) Reference(id string) string {
	const minimum = 6
	if len(id) <= minimum {
		return id
	}
	for length := minimum; length < len(id); length++ {
		suffix := id[len(id)-length:]
		unique := true
		for _, item := range v.Items {
			if item.ID != id && strings.HasSuffix(item.ID, suffix) {
				unique = false
				break
			}
		}
		if unique {
			return suffix
		}
	}
	return id
}
