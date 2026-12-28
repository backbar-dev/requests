package web

import (
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/requests/internal/store"
)

func TestRoomOverlap(t *testing.T) {
	enquiry := func(id, day, start, end, status string) store.Request {
		title, body, msg := roomRequest(roomForm{Day: day, Start: start, Finish: end, Guests: "6", Galley: "no"}, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
		if msg != "" {
			t.Fatal(msg)
		}
		return store.Request{ID: id, Title: title, Body: body, Resource: "clubroom", Status: status}
	}
	const day = "2026-12-15"
	rows := []store.Request{
		enquiry("a", day, "11:30", "13:00", "submitted"),
		enquiry("b", day, "12:15", "12:45", "in_progress"),
		enquiry("c", day, "13:00", "14:00", "submitted"),
		enquiry("d", day, "11:30", "13:00", "resolved"),
		enquiry("e", "2026-12-16", "11:30", "13:00", "submitted"),
		enquiry("f", day, "11:30", "13:00", "closed"),
		enquiry("g", day, "11:30", "13:00", "submitted"),
	}
	rows[6].Body = "Please call about the galley."
	for i := range rows {
		v := inboxView{Items: rows, PreviewIndex: i}
		v.compareRoomHours()
		v.PreviewLinks = []string{"first", "second", "unrelated"}
		if v.ClashLink() != "second" {
			t.Fatal("expected the later overlapping enquiry")
		}
		if v.RoomPreview != (i == 0 || i == 1 || i == 2 || i == 4) {
			t.Fatalf("unexpected room preview for %s", rows[i].ID)
		}
		if len(v.RoomOverlap) != 2 || !v.RoomOverlap["a"] || !v.RoomOverlap["b"] {
			t.Fatal(v.RoomOverlap)
		}
		if i < 2 {
			if len(v.RoomMatches) != 1 || v.RoomMatches[0].Index != 1-i {
				t.Fatal(i, v.RoomMatches)
			}
		} else if len(v.RoomMatches) != 0 {
			t.Fatal(i, v.RoomMatches)
		}
	}
}

func TestRoomPreviewAcrossPages(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	pages.byName["inbox.html"].Funcs(template.FuncMap{"asset": func(name string) string { return "/static/" + name }})
	for _, start := range []string{"11:30", "12:15"} {
		title, body, msg := roomRequest(roomForm{Day: "2026-12-15", Start: start, Finish: "13:00", Guests: "6", Galley: "no"}, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
		if msg != "" {
			t.Fatal(msg)
		}
		v := inboxView{Admin: true, Items: []store.Request{{ID: "01KBP000000000000000000003", Title: title, Body: body, Resource: "clubroom", Status: "submitted"}}}
		v.preparePreview(httptest.NewRequest("GET", "/admin", nil))
		var out strings.Builder
		if err := pages.byName["inbox.html"].ExecuteTemplate(&out, "content", view{Data: v, Site: Site{Pack: "chartroom"}, Path: "/admin"}); err != nil {
			t.Fatal(err)
		}
		if html := out.String(); !strings.Contains(html, "on this page") || !strings.Contains(html, "Check the club calendar") || strings.Contains(html, "Overlapping enquiry") {
			t.Fatalf("missing comparison limits or false clash for %s", start)
		}
	}
}

func TestRoomEnquiryOutcome(t *testing.T) {
	title, body, msg := roomRequest(roomForm{Day: "2026-12-18", Start: "12:30", Finish: "14:30", Guests: "12", Galley: "yes"}, time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC))
	if msg != "" || strings.Contains(body, "Awaiting") {
		t.Fatal(msg, body)
	}
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	v := threadView{Request: store.Request{Title: title, Body: body, Resource: "clubroom"}, Admin: true}
	for _, state := range []string{"submitted", "in_progress", "resolved", "closed"} {
		v.Request.Status = state
		if !v.RoomEnquiry() {
			t.Fatalf("lost enquiry at %s", state)
		}
		var out strings.Builder
		if err := pages.byName["_partials"].ExecuteTemplate(&out, "room-outcome", view{Site: Site{ClubVisit: true}, Data: v}); err != nil {
			t.Fatal(err)
		}
		wantCheck := state == store.Submitted || state == store.InProgress
		if strings.Contains(out.String(), "Check the calendar") != wantCheck {
			t.Errorf("calendar prompt for %s: %s", state, out.String())
		}
	}
	v.Request.Body += "\n\nAwaiting a calendar check by the Social Convenor."
	if !v.RoomEnquiry() {
		t.Fatal("earlier form no longer recognised")
	}
	v.Request.Body = "Please fix the window."
	if v.RoomEnquiry() {
		t.Fatal("ordinary clubroom request treated as hire")
	}
}

func TestRoomSummary(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ guests, galley, needs string }{
		{"1", "no", "1 guest · Room only."}, {"60", "yes", "60 guests · Galley required."},
	} {
		title, body, msg := roomRequest(roomForm{Day: "2026-12-15", Start: "09:00", Finish: "10:30", Guests: tc.guests, Galley: tc.galley}, now)
		if msg != "" {
			t.Fatal(msg)
		}
		v := inboxView{Items: []store.Request{{Title: title, Body: body, Resource: "clubroom"}}}
		if got := v.RoomSummary(0); got != "9:00 am to 10:30 am · "+tc.needs {
			t.Fatal(got)
		}
		for _, text := range []string{"Call me", "61 guests · Room only.", "2 guests · Room only. Call me"} {
			v.Items[0].Body = strings.Replace(body, tc.needs, text, 1)
			if got := v.RoomSummary(0); got != "" {
				t.Fatal(got)
			}
		}
	}
}

func TestRoomAccess(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	item := func(id, start, finish, arrive, leave string) store.Request {
		t.Helper()
		title, body, msg := roomRequest(roomForm{Day: "2026-12-15", Start: start, Finish: finish, Arrive: arrive, Leave: leave, Guests: "12", Galley: "no"}, now)
		if msg != "" {
			t.Fatal(msg)
		}
		return store.Request{ID: id, Title: title, Body: body, Resource: "clubroom", Status: "submitted"}
	}
	a := item("a", "09:00", "10:30", "", "10:45")
	b := item("b", "11:00", "12:00", "10:40", "")
	c := item("c", "11:00", "12:00", "10:45", "")
	v := inboxView{Items: []store.Request{a, b, c}}
	v.compareRoomHours()
	if len(v.RoomMatches) != 1 || v.RoomMatches[0].Index != 1 || v.RoomMatches[0].Overlap != "10:40 am to 10:45 am" {
		t.Fatal(v.RoomMatches)
	}
	if got := v.RoomSummary(1); got != "Room access 10:40 am to 12:00 pm · Event 11:00 am to 12:00 pm · 12 guests · Room only." {
		t.Fatal(got)
	}
	if !strings.HasSuffix(b.Title, "at 11:00 am") {
		t.Fatal(b.Title)
	}
	if item("d", "11:00", "12:00", "11:00", "12:00").Body != item("e", "11:00", "12:00", "", "").Body {
		t.Fatal("no extra access")
	}
	for _, bad := range [][2]string{{"11:01", ""}, {"", "11:59"}, {"bad", ""}, {"", "24:00"}, {"", "00:15"}, {"10:59", "12:00"}} {
		// It is 11 am in Melbourne.
		title, body, msg := roomRequest(roomForm{Day: "2026-12-14", Start: "11:00", Finish: "12:00", Arrive: bad[0], Leave: bad[1], Guests: "12", Galley: "no"}, now)
		if msg == "" || title != "" || body != "" {
			t.Fatal(bad)
		}
	}
}

func TestPairedHire(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	var rows []store.Request
	var previous string
	for _, example := range []string{"morning", "setup"} {
		var v inboxView
		v.prepareHire(httptest.NewRequest("GET", "/requests?hire="+example, nil))
		room := v.roomExample(now)
		if room.Day != "2026-12-28" || room.Attempt == previous || v.HireExample != example {
			t.Fatal(room)
		}
		previous = room.Attempt
		title, body, msg := roomRequest(room, now)
		if msg != "" {
			t.Fatal(msg)
		}
		rows = append(rows, store.Request{ID: example, Title: title, Body: body, Resource: "clubroom", Status: store.Submitted})
	}
	admin := inboxView{Items: rows}
	admin.compareRoomHours()
	if len(admin.RoomMatches) != 1 || admin.RoomMatches[0].Overlap != "10:15 am to 10:30 am" {
		t.Fatal(admin.RoomMatches)
	}
}

func TestRoomOption(t *testing.T) {
	makeRoom := func(start, end, arrive, leave string) store.Request {
		title, body, msg := roomRequest(roomForm{Day: "2026-12-15", Start: start, Finish: end, Arrive: arrive, Leave: leave, Guests: "8", Galley: "yes"}, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
		if msg != "" {
			t.Fatal(msg)
		}
		return store.Request{ID: start, Resource: "clubroom", Status: store.Submitted, Title: title, Body: body}
	}
	selected := makeRoom("11:00", "12:00", "10:15", "12:15")
	first := makeRoom("09:00", "10:30", "", "")
	later := makeRoom("12:20", "12:50", "", "")
	end := makeRoom("14:50", "16:00", "", "")
	v := inboxView{Items: []store.Request{selected, end, later, first}}
	v.compareRoomHours()
	if v.RoomShift != 155 || v.RoomOption != "1:35 pm to 2:35 pm, with room access from 12:50 pm to 2:50 pm" {
		t.Fatal(v.RoomOption, v.RoomShift)
	}
	d := threadView{Admin: true, Request: selected}
	d.draftRoomReply("155")
	if !strings.Contains(d.Comment, v.RoomOption) {
		t.Fatal(d.Comment)
	}
	d.Comment = "Keep this"
	d.draftRoomReply("15")
	if d.Comment != "Keep this" {
		t.Fatal("lost edit")
	}
	for _, raw := range []string{"0", "-1", "900", "9999999999", "x"} {
		d.Comment = ""
		d.draftRoomReply(raw)
		if d.Comment != "" {
			t.Fatal(raw)
		}
	}
	blocked := inboxView{Items: []store.Request{selected, makeRoom("09:00", "22:00", "", "")}}
	blocked.compareRoomHours()
	if blocked.RoomOption != "" {
		t.Fatal("access ends at midnight")
	}
	first.Status = store.Resolved
	clear := inboxView{Items: []store.Request{selected, first}}
	clear.compareRoomHours()
	if clear.RoomOption != "" {
		t.Fatal("resolved enquiry blocked the room")
	}
}

func TestRoomHireWithoutDemoMail(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	page := pages.byName["inbox.html"].Funcs(template.FuncMap{"asset": func(name string) string { return "/static/" + name }})
	v := inboxView{Submit: true}
	v.prepareHire(httptest.NewRequest("GET", "/requests?hire=setup", nil))
	var out strings.Builder
	if err := page.ExecuteTemplate(&out, "content", view{Data: v, Role: "Member", Site: Site{Pack: "chartroom"}, Path: "/requests"}); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if v.RoomAttempt == "" || !strings.Contains(html, v.RoomAttempt) || !strings.Contains(html, "Hire the clubroom") || strings.Contains(html, "data-open-mail") {
		t.Fatal("expected a usable hire form without demo mail")
	}
}
