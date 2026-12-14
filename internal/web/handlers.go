package web

import (
	"encoding/csv"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/uppertoe/vps-app-kit/events"
	"github.com/uppertoe/vps-app-kit/gateway"
	"github.com/uppertoe/vps-app-kit/ownership"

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

type inboxView struct {
	Heading, Lead, Prefix, Next, Empty string
	Items                              []store.Request
	Admin, Submit                      bool
}

func (s *Server) requests(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	after, ok := pagination(w, r)
	if !ok {
		return
	}
	v := inboxView{Heading: "My requests", Lead: "Follow the requests you have sent to the club.",
		Prefix: "/requests/", Empty: "You have not sent a request yet.", Submit: true}
	if volunteerView(id) {
		v.Heading, v.Lead = "Assigned maintenance", "Follow the maintenance requests assigned to you."
		v.Empty = "There are no maintenance requests assigned to you."
	}
	if id.HasRole(AdminRole) {
		s.adminInbox(w, r, false)
		return
	}
	scope, err := s.own.Visible(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	page, err := s.store.ListRequests(r.Context(), scope, after, false)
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
	v := inboxView{Heading: "Request inbox", Lead: "Review, assign and follow up requests from club members.",
		Prefix: "/requests/", Empty: "There are no requests in this workspace yet.", Admin: true}
	if report {
		v.Heading, v.Lead = "Unresolved requests", "Review requests that are submitted or in progress."
		v.Empty = "There are no unresolved requests."
	}
	page, err := s.store.ListRequests(r.Context(), scope, after, report)
	s.renderInbox(w, r, v, page, err)
}

func pagination(w http.ResponseWriter, r *http.Request) (store.Cursor, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return store.Cursor{}, true
	}
	stamp, id, ok := strings.Cut(raw, "/")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if !ok || err != nil || len(id) != 26 || strings.Trim(id, "0123456789ABCDEFGHJKMNPQRSTVWXYZ") != "" {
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
	if p.Next.ID != "" {
		v.Next = r.URL.Path + "?" + url.Values{"before": {p.Next.Updated.Format(time.RFC3339Nano) + "/" + p.Next.ID}}.Encode()
	}
	s.render(w, r, http.StatusOK, "inbox.html", v.Heading, v)
}

type submissionView struct {
	store.Submission
	Error, Notice string
}

func (s *Server) newRequest(w http.ResponseWriter, r *http.Request) {
	v := submissionView{Submission: store.Submission{Category: "maintenance"}, Notice: notice(r.URL.Query().Get("saved"))}
	if r.URL.Query().Get("example") == "trolley" {
		v.Title = "Seized wheel on launching trolley SBSC-TRL-003"
		v.Body = "The wheel on trolley SBSC-TRL-003 no longer turns freely. Please check it before the next working bee."
		v.Resource = "ramp"
	}
	s.render(w, r, http.StatusOK, "submit.html", "Send a request", v)
}

func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.Create(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	v := submissionView{Submission: store.Submission{
		Title: r.PostFormValue("title"), Body: r.PostFormValue("body"),
		Category: r.PostFormValue("category"), Resource: r.PostFormValue("resource"),
	}}
	item, err := s.store.AddRequest(r.Context(), grant, identity(r).Display(), v.Submission)
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		v.Error = sentence.Error()
		s.render(w, r, http.StatusUnprocessableEntity, "submit.html", "Send a request", v)
	case err != nil:
		s.refuse(w, r, err)
	default:
		s.noticeboard(r, events.RequestSubmitted, item.Resource)
		prefix := "/requests/"
		if volunteerView(identity(r)) {
			http.Redirect(w, r, "/requests/new?saved=submitted", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, prefix+item.ID+"?saved=submitted", http.StatusSeeOther)
	}
}

type threadView struct {
	Request                                            store.Request
	Timeline                                           []store.Entry
	Triage                                             store.Triage
	Action, Back, Notice, Comment, Error, InternalNote string
	Admin, Progress, Confirm, Notes                    bool
}

type threadInput struct {
	Error, Comment, Note, Notice string
	Triage                       *store.Triage
}

func (s *Server) thread(w http.ResponseWriter, r *http.Request) {
	s.renderThread(w, r, http.StatusOK, false, threadInput{})
}

func (s *Server) notes(w http.ResponseWriter, r *http.Request) {
	s.renderThread(w, r, http.StatusOK, true, threadInput{})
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
	entries, err := s.timeline(r, grant, notes)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	admin := id.HasRole(AdminRole)
	v := threadView{
		Request: item, Timeline: entries, Error: input.Error, Comment: input.Comment, InternalNote: input.Note,
		Admin: admin, Progress: (admin || volunteerView(id)) && item.Status != store.Closed,
		Confirm: item.AuthorEmail == id.Email && item.Status == store.Resolved,
		Notes:   notes, Action: "/requests/" + item.ID, Back: "/requests",
		Triage: store.Triage{Category: item.Category, Priority: item.Priority, Assignee: item.Assignee},
	}
	if admin {
		v.Back = "/admin"
	}

	if input.Triage != nil {
		v.Triage = *input.Triage
	}
	if code == http.StatusOK {
		v.Notice = input.Notice
		if v.Notice == "" {
			v.Notice = notice(r.URL.Query().Get("saved"))
		}
	}
	if !notes && r.Header.Get("HX-Request") == "true" {
		s.renderPartial(w, r, code, "conversation", v)
		return
	}
	s.render(w, r, code, "thread.html", item.Title, v)
}

func (s *Server) timeline(r *http.Request, parent ownership.Grant, notes bool) ([]store.Entry, error) {
	if notes {
		scope, err := s.own.VisibleUnder(r.Context(), store.Notes, parent)
		if err != nil {
			return nil, err
		}
		return s.store.InternalNotes(r.Context(), scope)
	}
	comments, err := s.own.VisibleUnder(r.Context(), store.Comments, parent)
	if err != nil {
		return nil, err
	}
	changes, err := s.own.VisibleUnder(r.Context(), store.Changes, parent)
	if err != nil {
		return nil, err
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
	err = s.store.AddComment(r.Context(), grant, id.Display(), body)
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, false, threadInput{Error: sentence.Error(), Comment: body})
	case err != nil:
		s.refuse(w, r, err)
	case r.Header.Get("HX-Request") == "true":
		s.renderThread(w, r, http.StatusOK, false, threadInput{Notice: notice("comment")})
	default:
		threadRedirect(w, r, "comment")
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
		http.Redirect(w, r, "/admin/requests/"+url.PathEscape(r.PathValue("id"))+"/notes?saved=note", http.StatusSeeOther)
	}
}

func (s *Server) triage(w http.ResponseWriter, r *http.Request) {
	grant, err := s.own.Check(r.Context(), store.Requests, r.PathValue("id"), ownership.Edit)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	in := store.Triage{Category: r.PostFormValue("category"), Priority: r.PostFormValue("priority"), Assignee: r.PostFormValue("assignee")}
	err = s.store.SetTriage(r.Context(), grant, in)
	var sentence store.Sentence
	switch {
	case errors.As(err, &sentence):
		s.renderThread(w, r, http.StatusUnprocessableEntity, false, threadInput{Error: sentence.Error(), Triage: &in})
	case err != nil:
		s.refuse(w, r, err)
	default:
		threadRedirect(w, r, "triage")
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
	item, err := s.store.Progress(r.Context(), grant, id.Display(), r.PostFormValue("status"))
	if err == nil && item.Status == store.Resolved {
		s.noticeboard(r, events.RequestResolved, item.Resource)
	}
	s.statusResult(w, r, err, "status")
}

// The noticeboard is best-effort. Enqueue only after the team-file
// transaction commits, using its stored catalogue key. A notice failure
// does not change the outcome of the saved request.
func (s *Server) noticeboard(r *http.Request, name events.Name, resource string) {
	if s.events == nil {
		return
	}
	if err := s.events.EmitFor(r.Context(), name, resource); err != nil {
		s.log.Warn("noticeboard event could not be queued", "event", name.String(), "err", err)
	}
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
		switch {
		case errors.Is(err, store.ErrTransition):
			http.Error(w, "This status change is no longer available.", http.StatusConflict)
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
	switch {
	case errors.Is(err, store.ErrTransition):
		s.renderThread(w, r, http.StatusConflict, false,
			threadInput{Error: "This status change is no longer available. Check the current status below."})
	case err != nil:
		s.refuse(w, r, err)
	default:
		threadRedirect(w, r, saved)
	}
}

func threadRedirect(w http.ResponseWriter, r *http.Request, saved string) {
	http.Redirect(w, r, "/requests/"+url.PathEscape(r.PathValue("id"))+"?saved="+saved, http.StatusSeeOther)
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

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	scope, err := s.own.Visible(r.Context(), store.Requests)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="unresolved-requests.csv"`)
	out := csv.NewWriter(w)
	if err := out.Write([]string{"Request", "Category", "Priority", "Status", "Updated time"}); err != nil {
		s.log.Error("export header could not be written", "route", r.Pattern, "err", err)
		return
	}
	err = s.store.ExportUnresolved(r.Context(), scope, func(item store.Request) error {
		return out.Write([]string{csvText(item.Title), label(item.Category), label(item.Priority),
			label(item.Status), item.Updated.In(s.zone).Format("2006-01-02 15:04 MST")})
	})
	out.Flush()
	if err = errors.Join(err, out.Error()); err != nil {
		s.log.Error("export could not be completed", "route", r.Pattern, "err", err)
	}
}

// csvText prevents spreadsheet software treating visitor text as a formula.
func csvText(value string) string {
	head := strings.TrimLeftFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff' })
	if head != "" && strings.ContainsRune("=+-@", rune(head[0])) {
		return "'" + value
	}
	return value
}

func (s *Server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ownership.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.fail(w, r, err)
}
