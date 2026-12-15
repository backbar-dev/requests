//go:build dev

package web

import (
	"errors"
	"fmt"
	"io"
	"mime"

	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/backbar-dev/requests/internal/store"
)

const demoMail = true

// Only the subject and plain text are imported. The ordinary request form
// supplies the attempt key and the normal Requests handler owns the write.
func readLetter(raw string) (string, string, error) {
	invalid := errors.New("Use a plain-text email with a Subject line and a blank line before the message.")
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil || len(m.Header["Subject"]) != 1 {
		return "", "", invalid
	}
	if typ := m.Header.Get("Content-Type"); typ != "" {
		mt, params, err := mime.ParseMediaType(typ)
		if err != nil || mt != "text/plain" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
			return "", "", invalid
		}
	}
	switch strings.ToLower(m.Header.Get("Content-Transfer-Encoding")) {
	case "", "7bit", "8bit":
	default:
		return "", "", invalid
	}
	if m.Header.Get("Content-Disposition") != "" {
		return "", "", invalid
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil {
		return "", "", invalid
	}
	body, err := io.ReadAll(m.Body)
	if err != nil {
		return "", "", invalid
	}
	return strings.TrimSpace(subject), strings.TrimSpace(strings.ReplaceAll(string(body), "\r\n", "\n")), nil
}

func roomRequest(room roomForm, now time.Time) (string, string, string) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		return "", "", "Melbourne time is unavailable. Please try again later."
	}
	now = now.In(zone)
	date, err := time.ParseInLocation(time.DateOnly, room.Day, zone)
	if err != nil || room.Day < now.Format(time.DateOnly) || date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
		return "", "", "Choose a weekday that has not passed."
	}
	start, err := time.ParseInLocation("2006-01-02 15:04", room.Day+" "+room.Start, zone)
	if err != nil || start.Before(now.Truncate(time.Minute)) {
		return "", "", "Choose a start time that has not passed in Melbourne."
	}
	finish, err := time.ParseInLocation("2006-01-02 15:04", room.Day+" "+room.Finish, zone)
	if err != nil || !finish.After(start) {
		return "", "", "Choose a finish time after the start on the same day."
	}
	arrival, departure := start, finish
	if room.Arrive != "" {
		arrival, err = time.ParseInLocation("2006-01-02 15:04", room.Day+" "+room.Arrive, zone)
		if err != nil || arrival.After(start) || arrival.Before(now.Truncate(time.Minute)) {
			return "", "", "Choose an arrival time that has not passed and is no later than the event start."
		}
	}
	if room.Leave != "" {
		departure, err = time.ParseInLocation("2006-01-02 15:04", room.Day+" "+room.Leave, zone)
		if err != nil || departure.Before(finish) {
			return "", "", "Choose a departure time at or after the event finish on the same day."
		}
	}
	n, err := strconv.Atoi(room.Guests)
	if err != nil || n < 1 || n > 60 {
		return "", "", "Enter a whole number from 1 to 60 guests."
	}
	guests := fmt.Sprintf("%d guests", n)
	if n == 1 {
		guests = "1 guest"
	}
	var kitchen string
	switch room.Galley {
	case "yes":
		kitchen = "Galley required."
	case "no":
		kitchen = "Room only."
	default:
		return "", "", "Choose whether you need the galley."
	}
	when := date.Format("Monday, 2 January 2006")
	hours := start.Format("3:04 pm") + " to " + finish.Format("3:04 pm")
	title := "Clubroom hire for " + when + " at " + start.Format("3:04 pm")
	body := fmt.Sprintf("Community event · %s\n%s Melbourne time\n%s · %s", when, hours, guests, kitchen)
	if arrival.Before(start) || departure.After(finish) {
		body += "\nRoom access · " + arrival.Format("3:04 pm") + " to " + departure.Format("3:04 pm")
	}
	return title, body, ""
}

// Recognise the hire form separately from other questions about the clubroom.
func (v threadView) RoomEnquiry() bool {
	_, ok := roomHours(v.Request)
	return ok
}

type roomSlot struct {
	day, hours, access               string
	start, end, eventStart, eventEnd time.Time
}

func roomHours(r store.Request) (roomSlot, bool) {
	if r.Resource != "clubroom" {
		return roomSlot{}, false
	}
	first, rest, _ := strings.Cut(r.Body, "\n")
	day, ok := strings.CutPrefix(first, "Community event · ")
	if !ok {
		return roomSlot{}, false
	}
	date, err := time.Parse("Monday, 2 January 2006", day)
	if err != nil || date.Format("Monday, 2 January 2006") != day {
		return roomSlot{}, false
	}
	line, details, _ := strings.Cut(rest, "\n")
	hours, ok := strings.CutSuffix(line, " Melbourne time")
	if !ok {
		return roomSlot{}, false
	}
	from, to, ok := strings.Cut(hours, " to ")
	if !ok || r.Title != "Clubroom hire for "+day+" at "+from {
		return roomSlot{}, false
	}
	start, e1 := time.Parse("3:04 pm", from)
	end, e2 := time.Parse("3:04 pm", to)
	if e1 != nil || e2 != nil || !start.Before(end) {
		return roomSlot{}, false
	}

	slot := roomSlot{day: day, hours: hours, start: start, end: end, eventStart: start, eventEnd: end}
	// The event remains in the title. Compare the whole time the group needs the room.
	needs, last, _ := strings.Cut(details, "\n")
	if raw, exists := strings.CutPrefix(last, "Room access · "); exists && roomNeeds.MatchString(needs) {
		from, to, _ := strings.Cut(raw, " to ")
		arrival, e1 := time.Parse("3:04 pm", from)
		departure, e2 := time.Parse("3:04 pm", to)
		if e1 == nil && e2 == nil && !arrival.After(start) && !departure.Before(end) {
			slot.start, slot.end = arrival, departure
			slot.access = "Room access " + arrival.Format("3:04 pm") + " to " + departure.Format("3:04 pm")
		}
	}
	return slot, true
}

// Only show fields produced by the hire form. Never copy an arbitrary
// description line into the queue or an overlapping enquiry link.
var roomNeeds = regexp.MustCompile(`^(1 guest|([2-9]|[1-5][0-9]|60) guests) · (Galley required|Room only)\.$`)

func (v inboxView) RoomSummary(index int) string {
	item := v.Items[index]
	slot, ok := roomHours(item)
	if !ok {
		return ""
	}
	_, rest, _ := strings.Cut(item.Body, "\n")
	_, rest, _ = strings.Cut(rest, "\n")
	needs, _, _ := strings.Cut(rest, "\n")
	if !roomNeeds.MatchString(needs) {
		return ""
	}
	if slot.access != "" {
		return slot.access + " · Event " + slot.hours + " · " + needs
	}
	return slot.hours + " · " + needs
}

// Compare only the club form's local hours on this inbox page. Enquiries
// aren't reservations. No extra lookups or calendar state are involved.
func (v *inboxView) compareRoomHours() {
	type slot struct {
		index int
		roomSlot
	}
	var slots []slot
	for i, r := range v.Items {
		if r.Status != "submitted" && r.Status != "in_progress" {
			continue
		}
		current, ok := roomHours(r)
		if !ok {
			continue
		}
		if i == v.PreviewIndex {
			v.RoomPreview = true
		}
		for _, other := range slots {
			if current.day != other.day || !current.start.Before(other.end) || !other.start.Before(current.end) {
				continue
			}
			if v.RoomOverlap == nil {
				v.RoomOverlap = make(map[string]bool)
			}
			v.RoomOverlap[r.ID], v.RoomOverlap[v.Items[other.index].ID] = true, true
			if i != v.PreviewIndex && other.index != v.PreviewIndex {
				continue
			}
			match := roomMatch{Index: other.index, Hours: other.hours}
			if other.index == v.PreviewIndex {
				match.Index, match.Hours = i, current.hours
			}
			from, to := current.start, current.end
			if other.start.After(from) {
				from = other.start
			}
			if other.end.Before(to) {
				to = other.end
			}
			match.Overlap = from.Format("3:04 pm") + " to " + to.Format("3:04 pm")
			v.RoomMatches = append(v.RoomMatches, match)
		}
		slots = append(slots, slot{i, current})
	}
	if len(v.RoomMatches) == 0 {
		return
	}
	selected, _ := roomHours(v.Items[v.PreviewIndex])
	// An enquiry that did not overlap the original time can block the next gap.
	sort.Slice(slots, func(i, j int) bool { return slots[i].start.Before(slots[j].start) })
	start := selected.start
	duration := selected.end.Sub(start)
	for _, other := range slots {
		if other.index == v.PreviewIndex || other.day != selected.day || !other.end.After(start) {
			continue
		}
		if !other.start.Before(start.Add(duration)) {
			break
		}
		start = other.end
	}
	delta := start.Sub(selected.start)
	if option := selected.shifted(delta); option != "" {
		v.RoomOption = option
		v.RoomShift = int(delta / time.Minute)
	}
}

// Shift all four times together, including setup and pack-up.
func (s roomSlot) shifted(delta time.Duration) string {
	if delta <= 0 || s.end.Add(delta).Day() != s.start.Day() {
		return ""
	}
	hours := func(a, b time.Time) string {
		return a.Add(delta).Format("3:04 pm") + " to " + b.Add(delta).Format("3:04 pm")
	}
	result := hours(s.eventStart, s.eventEnd)
	if s.access != "" {
		result += ", with room access from " + hours(s.start, s.end)
	}
	return result
}

func (v *threadView) draftRoomReply(raw string) {
	if !v.Admin || v.Comment != "" || (v.Request.Status != store.Submitted && v.Request.Status != store.InProgress) {
		return
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes < 1 || minutes >= 24*60 {
		return
	}
	slot, ok := roomHours(v.Request)
	if !ok {
		return
	}
	if option := slot.shifted(time.Duration(minutes) * time.Minute); option != "" {
		v.Comment = "Would " + option + " suit your group on " + slot.day + "? We still need to check the club calendar."
	}
}

// Open the overlapping enquiry with the latest access time, even when new arrivals reorder the inbox.
func (v inboxView) ClashLink() string {
	index := -1
	var latest time.Time
	for i, item := range v.Items {
		if !v.RoomOverlap[item.ID] || i >= len(v.PreviewLinks) {
			continue
		}
		slot, ok := roomHours(item)
		if ok && (index < 0 || slot.start.After(latest)) {
			index, latest = i, slot.start
		}
	}
	if index < 0 {
		return ""
	}
	return v.PreviewLinks[index]
}
