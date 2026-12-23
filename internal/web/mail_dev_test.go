//go:build dev

package web

import (
	"strings"
	"testing"
	"time"
)

func TestPlainLetter(t *testing.T) {
	title, body, err := readLetter("Subject: =?utf-8?q?Tern_=C2=B7_cover?=\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nTorn strap.\r\nPort side.")
	if err != nil || title != "Tern · cover" || body != "Torn strap.\nPort side." {
		t.Fatal(title, body, err)
	}
	for _, r := range []string{"Subject: Bad\nContent-Type: text/html\n\nHi", "Subject: A\nSubject: B\n\nx", "Subject: X\nContent-Type: multipart/mixed\n\nbody", "No header"} {
		if _, _, err := readLetter(r); err == nil {
			t.Fatal("expected format error")
		}
	}
}

func TestRoomRequest(t *testing.T) {
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC).In(loc)
	for _, bad := range [][3]string{{"2026-12-14", "12", "yes"}, {"2026-12-19", "12", "yes"}, {"2026-12-20", "12", "yes"}, {"2026-12-15", "0", "yes"}, {"2026-12-15", "61", "yes"}, {"2026-12-15", "1.5", "no"}, {"2026-12-15", "2", ""}, {"2026-02-30", "1", "no"}} {
		if title, body, msg := roomRequest(roomForm{Day: bad[0], Guests: bad[1], Galley: bad[2], Start: "09:00", Finish: "10:30"}, now); title != "" || body != "" || msg == "" {
			t.Fatal(bad)
		}
	}
	for _, c := range [][3]string{{"1", "yes", "1 guest · Galley required."}, {"60", "no", "60 guests · Room only."}} {
		title, body, msg := roomRequest(roomForm{Day: "2026-12-15", Guests: c[0], Galley: c[1], Start: "09:00", Finish: "10:30"}, now)
		if title != "Clubroom hire for Tuesday, 15 December 2026 at 9:00 am" || !strings.Contains(body, "9:00 am to 10:30 am Melbourne time") || !strings.Contains(body, c[2]) || msg != "" {
			t.Fatal(title, body, msg)
		}
	}
}

func TestRoomHours(t *testing.T) {
	now := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC) // Tuesday 10.30 am in Melbourne.
	for _, times := range [][2]string{{"", "11:00"}, {"11:00", ""}, {"10:29", "11:00"}, {"12:00", "12:00"}, {"14:00", "13:00"}, {"23:00", "00:00"}, {"23:00", "24:00"}} {
		room := roomForm{Day: "2026-12-15", Guests: "12", Galley: "yes", Start: times[0], Finish: times[1]}
		if title, body, msg := roomRequest(room, now); msg == "" || title != "" || body != "" {
			t.Fatal(times)
		}
	}
	room := roomForm{Day: "2026-12-15", Guests: "12", Galley: "no", Start: "12:00", Finish: "13:30"}
	if _, body, msg := roomRequest(room, now); msg != "" || !strings.Contains(body, "12:00 pm to 1:30 pm Melbourne time") {
		t.Fatal(body, msg)
	}
}

func TestMailReviewKeepsReplyOpen(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	data := threadView{Action: "/requests/one", Confirm: true, Comment: "Unsent reply", CommentAttempt: "ABCDEFGHIJKLMNOPQRSTUVWXYZ"}
	var b strings.Builder
	if err := pages.byName["_partials"].ExecuteTemplate(&b, "mail-thread", view{Data: data}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`href="/requests/one" target="_blank" rel="noopener"`,
		`href="/requests/one#resolution-heading" target="_blank" rel="noopener"`,
		`data-check-mail href="/requests/one?mail=1"`,
		`Unsent reply</textarea>`,
		`name="attempt" value="ABCDEFGHIJKLMNOPQRSTUVWXYZ"`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestRoomExample(t *testing.T) {
	v := inboxView{RoomAttempt: "first"}
	for _, tc := range []struct{ utc, day string }{
		{"2026-12-14T13:15:00Z", "2026-12-22"},
		{"2026-12-18T14:15:00Z", "2026-12-28"},
		{"2026-12-26T20:00:00Z", "2027-01-04"},
		{"2026-09-27T13:30:00Z", "2026-10-05"},
	} {
		now, err := time.Parse(time.RFC3339, tc.utc)
		if err != nil {
			t.Fatal(err)
		}
		room := v.roomExample(now)
		_, body, msg := roomRequest(room, now)
		if room.Day != tc.day || room.Attempt != "first" || msg != "" || !strings.Contains(body, "9:00 am to 10:30 am Melbourne time") {
			t.Fatal(room, body, msg)
		}
	}
}
