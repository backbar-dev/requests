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
func (s *Server) queueOrigin(r *http.Request) (list, query string) {
	if s.site.Pack != "chartroom" {
		return "", ""
	}
	q := r.URL.Query()
	name := q.Get("from")
	switch name {
	case "report", "inbox":
		if !identity(r).HasRole(AdminRole) {
			return "", ""
		}
		list = "/admin"
		if name == "report" {
			list += "/report"
		}
	case "requests":
		list = "/requests"
	default:
		return "", ""
	}
	if len(q["from"]) != 1 || len(q["before"]) > 1 {
		return "", ""
	}
	context := url.Values{"from": {name}}
	if name == "requests" && comparing(r) {
		context.Set("compare", "1")
	}
	if before := q.Get("before"); before != "" {
		if !validCursor(before) {
			return "", ""
		}
		context.Set("before", before)
	}
	return list, "?" + context.Encode()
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
	if v.Cues != nil || before != "" || name == "report" || (name == "requests" && v.Admin) {
		values := url.Values{"from": {name}}
		if v.Cues != nil {
			values.Set("compare", "1")
		}
		if before != "" {
			values.Set("before", before)
		}
		v.Origin = "?" + values.Encode()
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

func (s *Server) queueReturn(r *http.Request, v *threadView) {
	list, origin := s.queueOrigin(r)
	if list == "" {
		return
	}
	q := url.Values{"returning": {v.Request.ID}}
	if before := r.URL.Query().Get("before"); before != "" {
		q.Set("before", before)
	}
	if list == "/requests" && comparing(r) {
		q.Set("compare", "1")
	}
	v.Back = list + "?" + q.Encode()
	v.Origin = origin
	v.Report = list == "/admin/report"
}

func (s *Server) savedPath(r *http.Request, path, saved string) string {
	_, origin := s.queueOrigin(r)
	if origin != "" {
		return path + origin + "&saved=" + saved
	}
	return path + "?saved=" + saved
}

// Reference shortens display text only. Links always use the full ID.
// A six-character ending is useful only when it identifies one row.
func (v inboxView) Reference(id string) string {
	const length = 6
	if len(id) <= length {
		return id
	}
	suffix := id[len(id)-length:]
	for _, item := range v.Items {
		if item.ID != id && strings.HasSuffix(item.ID, suffix) {
			return id
		}
	}
	return suffix
}
