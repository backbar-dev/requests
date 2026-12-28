package web

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/requests/internal/store"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "home.html", s.site.Title, nil)
}

func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "privacy.html", "Privacy", nil)
}

func (s *Server) permissions(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "access.html", "Who can see requests", nil)
}

func identity(r *http.Request) gateway.Identity {
	id, _ := gateway.From(r.Context())
	return id
}

func volunteerView(id gateway.Identity) bool {
	return id.HasRole(VolunteerRole) && !id.HasRole(AdminRole)
}

type roomMatch struct {
	Index          int
	Hours, Overlap string
}

type inboxView struct {
	CommentCounts                      map[string]int
	RoomPreview                        bool
	RoomOverlap                        map[string]bool
	RoomMatches                        []roomMatch
	RoomShift                          int
	RoomOption                         string
	RoomAttempt, HireExample           string
	PreviewIndex                       int
	PreviewLinks                       []string
	PreviewChosen                      bool
	CompareLink                        string
	Cues                               map[string]string
	Origin, Missing                    string
	SendOrigin, Latest                 string
	Heading, Lead, Prefix, Next, Empty string
	Items                              []store.Request
	Admin, Submit                      bool
}

func (s *Server) requests(w http.ResponseWriter, r *http.Request) {
	if s.store.DemoGeneration() != "" && r.URL.Query().Get("visit") == "ended" {
		s.visitEnded(w, r, http.StatusOK)
		return
	}
	id := identity(r)
	after, ok := pagination(w, r)
	if !ok {
		return
	}
	v := inboxView{Heading: "My requests", Lead: "Follow the requests you have sent to the club.",
		Prefix: "/requests/", Empty: "You have not sent a request yet.", Submit: true}
	v.prepareHire(r)
	if volunteerView(id) {
		v.Heading, v.Lead = "Assigned maintenance", "Follow the maintenance requests assigned to you."
		v.Empty = "There are no maintenance requests assigned to you."
	}
	if id.HasRole(AdminRole) {
		// Follow a Front desk invitation even after the visitor switches
		// accounts. Opening the editable example never creates an enquiry.
		if s.site.ClubVisit && v.HireExample != "" && len(r.URL.Query()["hire"]) == 1 {
			s.render(w, r, http.StatusOK, "room.html", "Hire the clubroom", v.RoomForm())
			return
		}
		s.adminInbox(w, r, false)
		return
	}
	scope, err := s.own.Visible(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	page, err := s.store.ListRequests(r.Context(), scope, after, false)
	if err == nil && len(page.Requests) != 0 && s.site.ClubVisit && !volunteerView(id) {
		comments, readErr := s.own.Visible(r.Context(), store.Comments)
		if readErr != nil {
			s.refuse(w, r, readErr)
			return
		}
		v.CommentCounts, err = s.store.CommentCounts(r.Context(), comments, page)
	}
	s.renderInbox(w, r, v, page, err)
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	s.adminInbox(w, r, false)
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	s.adminInbox(w, r, true)
}

func (s *Server) adminInbox(w http.ResponseWriter, r *http.Request, report bool) {
	after, ok := pagination(w, r)
	if !ok {
		return
	}
	scope, err := s.own.Visible(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	v := adminInboxView(report)
	page, err := s.store.ListRequests(r.Context(), scope, after, report)
	s.renderInbox(w, r, v, page, err)
}

func adminInboxView(report bool) inboxView {
	v := inboxView{Heading: "Request inbox", Lead: "Review, assign and follow up requests from club members.",
		Prefix: "/requests/", Empty: "There are no requests yet.", Admin: true}
	if report {
		v.Heading, v.Lead = "Unresolved requests", "Review requests that are submitted or in progress."
		v.Empty = "There are no unresolved requests."
	}
	return v
}

func pagination(w http.ResponseWriter, r *http.Request) (store.Cursor, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return store.Cursor{}, true
	}
	stamp, id, ok := strings.Cut(raw, "/")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if !ok || err != nil || !queueID(id) {
		http.Error(w, "The page link is invalid. Please return to the first page.", http.StatusBadRequest)
		return store.Cursor{}, false
	}
	return store.Cursor{Updated: at, ID: id}, true
}

func (s *Server) renderInbox(w http.ResponseWriter, r *http.Request, v inboxView, p store.Page, err error) {
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	v.Items = p.Requests
	s.queueLinks(r, &v)
	if v.Admin && s.site.Pack == "chartroom" && r.URL.Path != "/admin/report" && v.Missing == "" {
		v.preparePreview(r)
	}
	if p.Next.ID != "" {
		next := url.Values{"before": {p.Next.Updated.Format(time.RFC3339Nano) + "/" + p.Next.ID}}
		if s.site.Pack == "chartroom" && r.URL.Path == "/requests" && comparing(r) {
			next.Set("compare", "1")
		}
		v.Next = r.URL.Path + "?" + next.Encode()
	}
	if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "queue-results" {
		s.renderPartial(w, r, http.StatusOK, "queue-results", v)
		return
	}
	s.render(w, r, http.StatusOK, "inbox.html", v.Heading, v)
}

// The inspector follows the same row as the return link. Only select
// from the rendered page, keeping its cursor without fetching another record.
func (v *inboxView) preparePreview(r *http.Request) {
	q := r.URL.Query()
	links := url.Values{}
	if cursor := q.Get("before"); cursor != "" {
		links.Set("before", cursor)
	}
	for i, row := range v.Items {
		links.Set("returning", row.ID)
		v.PreviewLinks = append(v.PreviewLinks, r.URL.Path+"?"+links.Encode()+"#preview")
		if len(q["returning"]) == 1 && q.Get("returning") == row.ID {
			v.PreviewIndex = i
			v.PreviewChosen = true
		}
	}
	v.compareRoomHours()
}

type roomForm struct {
	Attempt, Day, Start, Finish, Guests, Galley, Arrive, Leave, Error string
}

// Each example opens an editable form. Only the normal submit creates a record.
func (v *inboxView) prepareHire(r *http.Request) {
	v.RoomAttempt = rand.Text()
	switch r.URL.Query().Get("hire") {
	case "morning", "setup":
		v.HireExample = r.URL.Query().Get("hire")
	}
}

func (v inboxView) RoomForm() roomForm {
	return v.roomExample(time.Now())
}

// Only a new enquiry gets sample values. Validation returns the posted form.
func (v inboxView) roomExample(now time.Time) roomForm {
	room := roomForm{Attempt: v.RoomAttempt, Guests: "24", Galley: "yes", Start: "09:00", Finish: "10:30"}
	if v.HireExample == "setup" {
		room.Start, room.Finish, room.Arrive = "11:00", "12:00", "10:15"
		room.Guests, room.Galley = "16", "no"
	}
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		return room
	}
	day := now.In(zone).AddDate(0, 0, 7)
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, 1)
	}
	room.Day = day.Format(time.DateOnly)
	return room
}

func prepareRoom(r *http.Request, v *submissionView, now time.Time) roomForm {
	room := roomForm{Attempt: v.Attempt,
		Day: r.PostFormValue("day"), Start: r.PostFormValue("start"), Finish: r.PostFormValue("finish"),
		Arrive: r.PostFormValue("arrive"), Leave: r.PostFormValue("leave"),
		Guests: r.PostFormValue("guests"), Galley: r.PostFormValue("galley")}
	v.Category, v.Resource = "administration", "clubroom"
	v.Title, v.Body, room.Error = roomRequest(room, now)
	return room
}

type submissionView struct {
	Task            *clubTopic
	Origin, Back    string
	AttemptConflict bool
	SeparateDraft   bool
	Letter          string
	store.Submission
	Error, ErrorField, Notice string
}

func (v *submissionView) setError(err error) bool {
	var sentence store.Sentence
	if !errors.As(err, &sentence) {
		return false
	}
	v.Error = sentence.Error()
	switch {
	case errors.Is(err, store.ErrAttemptChanged):
		v.AttemptConflict = true
	case errors.Is(err, store.ErrTitle):
		v.ErrorField = "subject"
	case errors.Is(err, store.ErrDescription):
		v.ErrorField = "description"
	case errors.Is(err, store.ErrCategory):
		v.ErrorField = "category"
	case errors.Is(err, store.ErrResource):
		v.ErrorField = "resource"
	}
	return true
}

func (s *Server) newRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	v := newSubmission(r)
	s.composeLinks(r, &v)
	if task := v.Task; task != nil {
		v.Title, v.Category, v.Resource = task.subject, "general", task.resource
	}
	s.render(w, r, http.StatusOK, "submit.html", "Send a request", v)
}

const shedTitle = "Loose latch on the boat shed door"

func newSubmission(r *http.Request) submissionView {
	v := submissionView{Submission: store.Submission{Attempt: rand.Text(), Category: "maintenance"}, Notice: notice(r.URL.Query().Get("saved"))}
	if r.URL.Query().Get("example") == "trolley" {
		v.Title = "Seized wheel on launching trolley SBSC-TRL-003"
		v.Body = "The wheel on trolley SBSC-TRL-003 no longer turns freely. Please check it before the next working bee."
		v.Resource = "ramp"
	}
	if demoMail && r.URL.Query().Get("example") == "shed" && r.URL.Query().Get("mail") != "1" {
		v.Title = shedTitle
		v.Resource = "boat_shed"
		v.Body = "The latch on the side door came loose during Saturday’s working bee. The door swings open in the wind. Can someone refit it before next weekend?"
	}
	return v
}

// Prefer the most recently updated matching open example on this page.
// An edited title is a separate request. This shortcut never merges records.
func (v inboxView) ShedRequest() string {
	for _, row := range v.Items {
		if row.Title == shedTitle && row.Resource == "boat_shed" && row.Category == "maintenance" && row.Status != store.Closed {
			return row.ID
		}
	}
	return ""
}

const separateDraftNotice = "Your edits are in a new draft. Nothing has been sent from it."

var attemptFormat = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

// Starting a separate draft never writes a request. Only the following
// explicit send uses the fresh attempt, including any validation retries.
func (v submissionView) separateDraft() submissionView {
	draft := submissionView{Submission: v.Submission, Letter: v.Letter, Origin: v.Origin, Back: v.Back, Task: v.Task}
	draft.Attempt = rand.Text()
	draft.SeparateDraft = true
	draft.Notice = separateDraftNotice
	return draft
}

// A form opened before the update can still arrive without a key.
func submittedAttempt(r *http.Request) (string, bool) {
	values, present := r.PostForm["attempt"]
	if !present {
		return "", true
	}
	if len(values) != 1 || !attemptFormat.MatchString(values[0]) {
		return "", false
	}
	return values[0], true
}

func submittedDraft(r *http.Request) (submissionView, bool) {
	v := submissionView{Submission: store.Submission{
		Title: r.PostFormValue("title"), Body: r.PostFormValue("body"),
		Category: r.PostFormValue("category"), Resource: r.PostFormValue("resource"),
	}}
	attempt, ok := submittedAttempt(r)
	if !ok {
		return submissionView{}, false
	}
	v.Attempt = attempt
	if v.Attempt == "" {
		v.Attempt = rand.Text()
	}
	return v, true
}

func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.Create(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	v, ok := submittedDraft(r)
	if !ok {
		http.Error(w, "Open a new request form and try again.", http.StatusBadRequest)
		return
	}
	mail := demoMail && r.URL.Query().Get("mail") == "1"
	if !mail {
		s.composeLinks(r, &v)
	}
	if r.PostFormValue("draft") == "separate" {
		if mail {
			v.Letter = r.PostFormValue("letter")
		}
		s.render(w, r, http.StatusOK, "submit.html", "Send a request", v.separateDraft())
		return
	}
	if !mail && r.PostFormValue("room") == "clubroom" {
		room := prepareRoom(r, &v, time.Now())
		if room.Error != "" {
			s.render(w, r, http.StatusUnprocessableEntity, "room.html", "Check event details", room)
			return
		}
	}
	if mail {
		v.Category = "general"
		v.Resource = ""
		if raw := r.PostFormValue("letter"); strings.TrimSpace(raw) != "" {
			v.Letter = raw
			var parseErr error
			v.Title, v.Body, parseErr = readLetter(raw)
			if parseErr != nil {
				v.Error = parseErr.Error()
				s.render(w, r, http.StatusUnprocessableEntity, "submit.html", "Write email", v)
				return
			}
		}
	}
	item, err := s.store.AddRequest(r.Context(), grant, identity(r).Display(), v.Submission)
	switch {
	case v.setError(err):
		status := http.StatusUnprocessableEntity
		if v.AttemptConflict {
			status = http.StatusConflict
		}
		s.render(w, r, status, "submit.html", "Send a request", v)
	case err != nil:
		s.refuse(w, r, err)
	default:
		prefix := "/requests/"
		if volunteerView(identity(r)) {
			http.Redirect(w, r, "/requests/new?saved=submitted", http.StatusSeeOther)
			return
		}
		if mail {
			http.Redirect(w, r, prefix+item.ID+"?mail=1", http.StatusSeeOther)
			return
		}
		target := prefix + item.ID + "?saved=submitted"
		if v.Origin != "" {
			target = s.savedPath(r, prefix+item.ID, "submitted")
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	}
}

type threadView struct {
	Task                                               *clubTopic
	FromOlder                                          bool
	Origin                                             string
	Report                                             bool
	Request                                            store.Request
	Timeline                                           []store.Entry
	Triage                                             store.Triage
	Action, Back, Notice, Comment, Error, InternalNote string
	CommentAttempt                                     string
	CommentConflict                                    bool
	Admin, Progress, Confirm, Notes, Earlier           bool
}

// FollowUpStart separates comments made after the latest resolution.
// A truncated timeline may no longer contain the change itself.
func (v threadView) FollowUpStart() int {
	if v.Request.Status == store.Resolved {
		for i := len(v.Timeline) - 1; i >= 0; i-- {
			if status := v.Timeline[i].Status; status != "" {
				if status == store.Resolved {
					return i + 1
				}
				break
			}
		}
	}
	return len(v.Timeline)
}

// FollowUpPreview reads the same bounded conversation as the thread.
// A missing resolution is inconclusive, even when comments are visible.
type followUpPreview struct {
	Known  bool
	Latest *store.Entry
}

func (v threadView) FollowUpPreview() followUpPreview {
	start := v.FollowUpStart()
	if v.Request.Status != store.Resolved || start == 0 || v.Timeline[start-1].Status != store.Resolved {
		return followUpPreview{}
	}
	preview := followUpPreview{Known: true}
	if start < len(v.Timeline) {
		preview.Latest = commentExcerpt(v.Timeline[len(v.Timeline)-1])
	}
	return preview
}

func commentExcerpt(entry store.Entry) *store.Entry {
	if text := []rune(entry.Body); len(text) > 180 {
		entry.Body = string(text[:180]) + "…"
	}
	return &entry
}

func (v threadView) InboxReply() followUpPreview {
	if v.Request.Status != store.InProgress && v.Request.Status != store.Submitted {
		return v.FollowUpPreview()
	}
	start := v.roundStart()
	if entry := v.latestCommentFrom(start); entry != nil {
		return followUpPreview{Known: true, Latest: commentExcerpt(*entry)}
	}
	return followUpPreview{Known: start > 0 || !v.Earlier}
}

// Fold only completed rounds. Keep all messages after the previous
// resolution visible, including the comment that prompted another visit.
func (v threadView) CurrentRound() int {
	if !v.Confirm || v.Progress {
		return 0
	}
	return v.roundStart()
}

// The committee sees the full timeline, but its inbox preview needs the
// same boundary as the member's review of a second round of work.
func (v threadView) roundStart() int {
	for i := len(v.Timeline) - 1; i >= 0; i-- {
		if v.Timeline[i].Status == store.InProgress {
			for j := i - 1; j >= 0; j-- {
				if v.Timeline[j].Status == store.Resolved {
					return j + 1
				}
			}
			break
		}
	}
	return 0
}

// LatestRoundComment skips status changes and comments folded into earlier work.
func (v threadView) LatestRoundComment() *store.Entry {
	return v.latestCommentFrom(v.CurrentRound())
}

func (v threadView) latestCommentFrom(start int) *store.Entry {
	for i := len(v.Timeline) - 1; i >= start; i-- {
		if v.Timeline[i].Status == "" {
			return &v.Timeline[i]
		}
	}
	return nil
}

type threadInput struct {
	Error, Comment, Note, Notice string
	CommentAttempt               string
	CommentConflict              bool
	Triage                       *store.Triage
}

func (s *Server) thread(w http.ResponseWriter, r *http.Request) {
	s.renderThread(w, r, http.StatusOK, false, threadInput{})
}

func (s *Server) notes(w http.ResponseWriter, r *http.Request) {
	s.renderThread(w, r, http.StatusOK, true, threadInput{})
}

func (v *threadView) transitionConflict() {
	v.Error = "This status change is no longer available. Check the current status above."
	if v.Request.Status == store.Closed {
		v.Error = "This request is already closed. No further confirmation is needed."
	}
}

func (s *Server) renderThread(w http.ResponseWriter, r *http.Request, code int, notes bool, input threadInput) {
	id := identity(r)
	grant, err := s.own.Check(r.Context(), store.Requests, r.PathValue("id"), ownership.Read)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	item, err := s.store.Request(r.Context(), grant)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	entries, earlier, err := s.timeline(r, grant, notes)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	// Seed references can reappear after the shared demo resets. Check
	// the notice against this account's visible conversation, including the
	// exact reply when the reader followed a comment link.
	if s.site.ClubVisit && !notes && r.Method == http.MethodGet && r.URL.Query().Has("notice") &&
		!matchesClubNotice(r.URL.Query(), item, entries) {
		w.Header().Set("Cache-Control", "private, no-store")
		s.render(w, r, http.StatusOK, "visit-ended.html", "Message unavailable", "That message is no longer in this conversation.")
		return
	}
	admin := id.HasRole(AdminRole)
	v := threadView{
		Request: item, Timeline: entries, Earlier: earlier, Error: input.Error, Comment: input.Comment, InternalNote: input.Note,
		CommentAttempt: input.CommentAttempt, CommentConflict: input.CommentConflict,
		Admin: admin, Progress: (admin || volunteerView(id)) && item.Status != store.Closed,
		Confirm: item.AuthorEmail == id.Email && item.Status == store.Resolved,
		Notes:   notes, Action: "/requests/" + item.ID, Back: "/requests",
		Triage: store.Triage{Category: item.Category, Priority: item.Priority, Assignee: item.Assignee},
	}
	if admin {
		v.Back = "/admin"
		if r.Method == http.MethodGet && !notes && r.Header.Get("HX-Request") == "" {
			v.draftRoomReply(r.URL.Query().Get("shift"))
		}
	}

	if v.CommentAttempt == "" && !notes {
		v.CommentAttempt = rand.Text()
	}
	if code == http.StatusConflict {
		v.transitionConflict()
	}
	s.queueReturn(r, &v)
	if input.Triage != nil {
		v.Triage = *input.Triage
	}
	if code == http.StatusOK {
		v.Notice = input.Notice
		if v.Notice == "" {
			saved := r.URL.Query().Get("saved")
			v.Notice = notice(saved)
			if saved == "confirmed" && v.RoomEnquiry() {
				v.Notice = "You have closed the enquiry."
			}
		}
	}
	if !notes && r.Header.Get("HX-Request") == "true" {
		partial := "conversation"
		if r.Method == http.MethodGet && v.Admin && r.URL.Query().Get("followup") == "1" {
			partial = "follow-up-preview"
		} else if r.Header.Get("HX-Target") == "thread-entries" && r.Method == http.MethodGet {
			partial = "checked-entries"
		}
		s.renderPartial(w, r, code, partial, v)
		return
	}
	s.render(w, r, code, "thread.html", item.Title, v)
}

func (s *Server) timeline(r *http.Request, parent ownership.Grant, notes bool) ([]store.Entry, bool, error) {
	if notes {
		scope, err := s.own.VisibleUnder(r.Context(), store.Notes, parent)
		if err != nil {
			return nil, false, err
		}
		entries, err := s.store.InternalNotes(r.Context(), scope)
		return entries, false, err
	}
	comments, err := s.own.VisibleUnder(r.Context(), store.Comments, parent)
	if err != nil {
		return nil, false, err
	}
	changes, err := s.own.VisibleUnder(r.Context(), store.Changes, parent)
	if err != nil {
		return nil, false, err
	}
	return s.store.Thread(r.Context(), comments, changes)
}

func (s *Server) comment(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	grant, err := s.own.CreateUnder(r.Context(), store.Comments, r.PathValue("id"))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	body := r.PostFormValue("body")
	attempt, ok := submittedAttempt(r)
	if !ok {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	switch {
	case r.PostFormValue("draft") == "separate":
		s.renderThread(w, r, http.StatusOK, false, threadInput{Comment: body,
			Notice: separateDraftNotice})
		return
	case attempt == "":
		// Keep the unkeyed path for forms opened on an older release.
		err = s.store.AddComment(r.Context(), grant, s.commentByline(id), body)
	default:
		_, err = s.store.AddCommentOnce(r.Context(), grant, s.commentByline(id), body, attempt)
	}
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, false, threadInput{
			Error: sentence.Error(), Comment: body, CommentAttempt: attempt,
			CommentConflict: errors.Is(err, store.ErrAttemptChanged),
		})
	case err != nil:
		s.refuse(w, r, err)
	case r.Header.Get("HX-Request") == "true":
		s.renderThread(w, r, http.StatusOK, false, threadInput{Notice: notice("comment")})
	default:
		if demoMail && r.URL.Query().Get("mail") == "1" {
			http.Redirect(w, r, "/requests/"+url.PathEscape(r.PathValue("id"))+"?mail=1", http.StatusSeeOther)
			return
		}
		s.threadRedirect(w, r, "comment")
	}
}

func (s *Server) saveNote(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.CreateUnder(r.Context(), store.Notes, r.PathValue("id"))
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	body := r.PostFormValue("body")
	err = s.store.AddNote(r.Context(), grant, identity(r).Display(), body)
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, true, threadInput{Error: sentence.Error(), Note: body})
	case err != nil:
		s.refuse(w, r, err)
	default:
		http.Redirect(w, r, s.savedPath(r, "/admin/requests/"+url.PathEscape(r.PathValue("id"))+"/notes", "note"), http.StatusSeeOther)
	}
}

func submittedTriage(r *http.Request) store.Triage {
	return store.Triage{Category: r.PostFormValue("category"), Priority: r.PostFormValue("priority"), Assignee: r.PostFormValue("assignee")}
}

func (s *Server) triage(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.Check(r.Context(), store.Requests, r.PathValue("id"), ownership.Edit)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	in := submittedTriage(r)
	err = s.store.SetTriage(r.Context(), grant, in)
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, false, threadInput{Error: sentence.Error(), Triage: &in})
	case err != nil:
		s.refuse(w, r, err)
	default:
		s.threadRedirect(w, r, "triage")
	}
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if !id.HasRole(AdminRole) && !id.HasRole(VolunteerRole) {
		s.notFound(w, r)
		return
	}
	grant, err := s.own.Check(r.Context(), store.Requests, r.PathValue("id"), ownership.Edit)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	_, err = s.store.Progress(r.Context(), grant, id.Display(), r.PostFormValue("status"))
	s.statusResult(w, r, err, "status")
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	grant, err := s.own.Check(r.Context(), store.Requests, r.PathValue("id"), ownership.EditOwn)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	err = s.store.Confirm(r.Context(), grant, id.Display())
	if volunteerView(id) {
		var sentence store.Sentence
		switch {
		case errors.Is(err, store.ErrTransition):
			http.Error(w, "This status change is no longer available.", http.StatusConflict)
		case errors.As(err, &sentence):
			http.Error(w, sentence.Error(), http.StatusUnprocessableEntity)
		case err != nil:
			s.refuse(w, r, err)
		default:
			http.Redirect(w, r, "/requests/new?saved=confirmed", http.StatusSeeOther)
		}
		return
	}
	s.statusResult(w, r, err, "confirmed")
}

func (s *Server) statusResult(w http.ResponseWriter, r *http.Request, err error, saved string) {
	var sentence store.Sentence
	switch {
	case errors.Is(err, store.ErrTransition):
		s.renderThread(w, r, http.StatusConflict, false, threadInput{})
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, false, threadInput{Error: sentence.Error()})
	case err != nil:
		s.refuse(w, r, err)
	default:
		s.threadRedirect(w, r, saved)
	}
}

func (s *Server) threadRedirect(w http.ResponseWriter, r *http.Request, saved string) {
	http.Redirect(w, r, s.savedPath(r, "/requests/"+url.PathEscape(r.PathValue("id")), saved), http.StatusSeeOther)
}

func notice(key string) string {
	return map[string]string{
		"submitted": "Your request has been sent.",
		"comment":   "Your comment has been added.",
		"note":      "Your internal note has been saved.",
		"status":    "The status has been updated.",
		"triage":    "The request details have been updated.",
		"confirmed": "You have confirmed the resolution and closed the request.",
	}[key]
}

func (s *Server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrVisitEnded) {
		s.visitEnded(w, r, http.StatusConflict)
		return
	}
	if errors.Is(err, ownership.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.fail(w, r, err)
}
