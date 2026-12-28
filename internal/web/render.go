package web

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/secure"
	"github.com/backbar-dev/requests/internal/store"
)

// pages holds one parsed template set per page. Files starting with "_" are
// partials: parsed into every page, and renderable on their own for htmx.
type pages struct {
	byName map[string]*template.Template
}

func parsePages(s *Server) (*pages, error) {
	funcs := template.FuncMap{
		"asset":          s.static.URL,
		"demoGeneration": s.store.DemoGeneration,
		"brand":          s.brand.URL,
		"date":           func(t time.Time) string { return t.In(s.zone).Format("2 January 2006, 3:04 pm") },
		"label":          label,
		"categories":     func() []string { return store.Categories },
		"priorities":     func() []string { return store.Priorities },
		"resources":      func() []string { return store.Resources },
		"pct":            func(n float64) string { return percent(n, s.site.Units) },
	}
	all, err := fs.Glob(embedded, "templates/*.html")
	if err != nil {
		return nil, err
	}
	var partials []string
	for _, f := range all {
		if strings.HasPrefix(path.Base(f), "_") || path.Base(f) == "layout.html" {
			partials = append(partials, f)
		}
	}
	p := &pages{byName: map[string]*template.Template{}}
	for _, f := range all {
		base := path.Base(f)
		if strings.HasPrefix(base, "_") || base == "layout.html" {
			continue
		}
		t, err := template.New(base).Funcs(funcs).ParseFS(embedded, append([]string{f}, partials...)...)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", base, err)
		}
		p.byName[base] = t
	}
	partialSet, err := template.New("partials").Funcs(funcs).ParseFS(embedded, partials...)
	if err != nil {
		return nil, err
	}
	p.byName["_partials"] = partialSet
	return p, nil
}

// view is what every page receives.
type view struct {
	Mail, DemoMail bool
	Site           Site
	Identity       gateway.Identity
	SignedIn       bool
	Nonce          string
	FrameTag       any
	SwitchLink     any // Rendered by Circuit, like FrameTag.
	BuiltURL       string
	Role           string
	// Path is the request's path, so the menu can mark the current page.
	Path  string
	Title string
	Data  any
}

// The member list loads the ordinary submission form into a native dialog.
// Both paths need the same Alpine behaviour when a send is interrupted.
func (v view) RequestDialog() bool {
	queue, ok := v.Data.(inboxView)
	return ok && queue.Submit && v.Site.ClubVisit && v.Site.Native && v.Site.Pack == "chartroom" && v.Role == "Member" && !v.Mail
}

func (v view) NeedsAlpine() bool {
	_, submission := v.Data.(submissionView)
	return submission || !v.Site.Native || v.RequestDialog()
}

func (s *Server) newView(r *http.Request, title string, data any) view {
	id, ok := gateway.From(r.Context())
	role := "Member"
	if id.HasRole(AdminRole) {
		role = "Administrator"
	} else if id.HasRole(VolunteerRole) {
		role = "Volunteer"
	}
	return view{DemoMail: demoMail, Mail: demoMail && r.URL.Query().Get("mail") == "1", Site: s.site, Identity: id, SignedIn: ok && id.Email != "", FrameTag: s.frame.Tag(r.Context()), BuiltURL: s.frame.BuiltURL(), SwitchLink: s.frame.SwitchLink(id), Role: role, Nonce: secure.Nonce(r.Context()), Path: r.URL.Path, Title: title, Data: data}
}

// render writes a whole page through layout.html.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, page, title string, data any) {
	t, ok := s.pages.byName[page]
	if !ok {
		s.fail(w, r, fmt.Errorf("no page %s", page))
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", s.newView(r, title, data)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// renderPartial writes one partial, for an htmx response. A refused form
// answers 422: htmx (configured in layout.html) still shows the partial, with
// its error, but reports the request as failed, so the form keeps its text.
func (s *Server) renderPartial(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var buf bytes.Buffer
	if err := s.pages.byName["_partials"].ExecuteTemplate(&buf, name, s.newView(r, "", data)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// fail logs the error and shows a plain error page. The error itself is
// never shown to the reader.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if s.log != nil {
		s.log.Error("handler failed", "route", r.Pattern, "err", err)
	}
	http.Error(w, "Something went wrong on our side. Please try again in a moment.", http.StatusInternalServerError)
}

// notFound answers a page or record that does not exist, or that the person
// may not reach, with the same 404 page.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	v := deniedView{
		Heading: "This page could not be found",
		Body:    "This request may be unavailable or you may not have permission to open it.",
	}
	s.render(w, r, http.StatusNotFound, "error.html", v.Heading, v)
}

type deniedView struct {
	Heading string
	Body    string
}

// busy is the router's page for a request it turned away because the app
// was answering as many requests as it can. The router has already set the
// status, Retry-After and no-store. The page must not touch the database.
func (s *Server) busy(w http.ResponseWriter, r *http.Request, message string) {
	v := deniedView{
		Heading: s.site.Title + " is busy at the moment",
		Body:    message,
	}
	s.render(w, r, http.StatusServiceUnavailable, "error.html", v.Heading, v)
}

// deny is the router's refusal page.
func (s *Server) deny(w http.ResponseWriter, r *http.Request, status int) {
	v := deniedView{
		Heading: "You do not have access to this page",
		Body:    "If you need access, you can contact " + s.site.ContactEmail + ".",
	}
	if status == http.StatusUnauthorized && s.site.ClubVisit {
		v = deniedView{
			Heading: "We couldn’t open this page",
			Body:    "On the home page, choose “Open requests” to try again.",
		}
	} else if status == http.StatusUnauthorized {
		v = deniedView{
			Heading: "Sign-in is required",
			Body:    "This page will be available only after you have signed in. Please return to the home page and sign in from there.",
		}
	} else if s.site.ClubVisit {
		v.Body = ""
	}
	s.render(w, r, status, "error.html", v.Heading, v)
}

// percent writes a share as the app's pack says: "61%" in member prose,
// and "61 %" with a narrow no-break space (the SI Brochure's spacing) in an
// operator pack (units: si).
func percent(n float64, units string) string {
	v := strconv.FormatFloat(n, 'f', -1, 64)
	if units == "si" {
		return v + "\u202f%"
	}
	return v + "%"
}
