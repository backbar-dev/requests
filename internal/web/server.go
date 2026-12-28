// Package web holds the app's pages. Routes are registered in one place,
// Routes below, each with its access level; the Caddy snippet in deploy/ is
// generated from the same list (make generate).
package web

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/backbar-dev/circuit/access"
	"github.com/backbar-dev/circuit/assets"
	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/jobs"
	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/router"

	"github.com/backbar-dev/requests/brand"
	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

//go:embed static all:templates
var embedded embed.FS

// AdminRole is the app role that opens the admin pages. It is declared under
// roles in app.yaml, and the gateway's admin pages decide who holds it.
const AdminRole = "admin"

// VolunteerRole opens the assigned maintenance workflow.
const VolunteerRole = "volunteer"

// Deps are what the server is built from. main.go fills every field.
type Deps struct {
	Config config.Config
	Store  *store.Store
	Log    *slog.Logger
	// HTTP is the only client for outside services. It reaches only the
	// hosts listed under outbound in app.yaml (see docs/RECIPES.md).
	HTTP *http.Client
	// Members reads a group's members from the gateway, for work done when
	// nobody is signed in. It answers ErrMembersNotConfigured until the
	// platform owner has enabled it for the app (see docs/RECIPES.md).
	Members *gateway.MembersClient
	// Jobs is the queue for work done outside a request. Register each
	// kind's handler in New, before the app starts (see docs/RECIPES.md).
	Jobs  *jobs.Queue
	Site  Site
	Frame frame.Config
}

// Server holds what the handlers share.
type Server struct {
	clubInbox clubMailCache
	cfg       config.Config
	store     *store.Store
	// own checks which records a person may reach within a page, under
	// records in app.yaml (see docs/RECIPES.md).
	own     *ownership.Policy
	log     *slog.Logger
	http    *http.Client
	members *gateway.MembersClient
	static  *assets.Set
	brand   *assets.Set
	pages   *pages
	site    Site
	frame   frame.Config

	// zone is the app's time zone, TIME_ZONE: dates and times are shown
	// in it and read in it (see "Dates, times and time zones" in
	// docs/RECIPES.md).
	zone *time.Location
}

// Site is what every page shows about the app.
type Site struct {
	// Name is app.yaml's name, which the gateway signs each identity for.
	Name             string
	Title            string
	Organisation     string
	ContactEmail     string
	HealthUnattested bool
	AuthURL          string
	// Backbar accepts a same-origin POST. Only standalone Authelia uses a link.
	SignOutURL         string
	AutheliaSignOutURL string
	AdminRole          string
	// ClubVisit enables South Bay presentation surfaces for the configured app URL.
	ClubVisit bool
	// DataClass is app.yaml's data_class: none, personal or health.
	DataClass string
	// Pack is brand.yaml's pack, the organisation's shared brand, or empty
	// when the app uses its own palette.
	Pack string
	// HeadingFont is the heading font's path under the brand files, for the
	// layout's preload; empty when the headings use the body font.
	HeadingFont string

	// Native is true when brand.yaml names a version 2 pack. Only then does
	// the layout load native.css and native.js and draw the native shell
	// (the small title, the tab bar and the account sheet). With a version
	// 1 pack or the app's own palette, every page renders exactly as it did
	// before version 2 packs existed (testdata/v1/ holds that output).
	Native bool
	// BodyFont is the body font's path under the brand files, for the
	// layout's preload, when a version 2 pack chooses the body face. Empty
	// keeps the version 1 preload of Atkinson Hyperlegible Next.
	BodyFont string
	// The version 2 pack's keyword choices, which native.css reads from
	// attributes on <body>: material (layers, glass, paper or sheet),
	// navigation on wide screens (top or sidebar), texture (none or edge),
	// states (symbols or shapes), units (plain or si) and the masthead
	// (plain, or band to keep the pack's header band in the bar).
	Material, Navigation, Texture, States, Units, Masthead string
}

// New builds the server. Store may be nil when only the route list is
// needed (make generate), since no handler runs then.
func New(d Deps) (*Server, error) {
	if d.Config.PublicURL == config.DemoURL {
		demo, err := d.Store.ForDemo(context.Background())
		if err != nil {
			return nil, err
		}
		d.Store = demo
		d.Site.ClubVisit = true
	}
	staticFS, _ := fs.Sub(embedded, "static")
	static, err := assets.New(staticFS, "/static/")
	if err != nil {
		return nil, err
	}
	brandSet, err := assets.New(brand.Files(), "/brand/")
	if err != nil {
		return nil, err
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	d.Site.AdminRole = AdminRole
	d.Site.SignOutURL = d.Config.SignOutURL
	if d.Site.SignOutURL == "" {
		d.Site.SignOutURL = d.Config.PublicURL + "/_backbar/sign-out"
		if d.Config.StandaloneAuthelia && d.Site.AuthURL != "" {
			d.Site.AutheliaSignOutURL = d.Site.AuthURL + "/logout?rd=" + url.QueryEscape(d.Config.PublicURL+"/")
		}
	}
	s := &Server{cfg: d.Config, store: d.Store, log: d.Log, http: d.HTTP, members: d.Members,
		static: static, brand: brandSet, site: d.Site, frame: d.Frame, zone: d.Config.Zone}
	if s.zone == nil {
		s.zone = time.UTC
	}
	if d.Store != nil {
		s.own = d.Store.Records()
	}
	s.pages, err = parsePages(s)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Routes registers every route. Read it as the app's access policy: each
// line says who may reach a path. Add a route here and run make generate.
func (s *Server) Routes() *router.Router {
	rt := router.New(router.Options{PublicOrigin: s.cfg.PublicURL, App: s.site.Name, Log: s.log, Deny: s.deny,
		AppName: s.site.Title, Busy: s.busy, Frame: s.frame, WordFilterRefused: s.wordRefused})

	rt.Handle("GET /static/", access.Public("stylesheets, scripts and fonts"), s.static.Handler())
	rt.Handle("GET /brand/", access.Public("logo and icons"), s.brand.Handler())
	rt.HandleFunc("GET /{$}", access.Public("the landing page"), s.home)
	rt.HandleFunc("GET /privacy", access.Public("the privacy policy"), s.privacy)
	landing := s.requests
	// The demo operator exposes this read at three fixed same-origin paths.
	// No ordinary installation or generated site has this public route.
	if s.cfg.PublicURL == config.DemoURL && s.store.DemoGeneration() != "" {
		landing = withClubInbox(landing)
		rt.HandleFunc("GET /club-mail.json", access.Public("fictional South Bay demo activity"), s.clubMail)
	}

	rt.HandleFunc("GET /access", access.Public("the access matrix contains policy without club records"), s.permissions)

	rt.HandleFunc("GET /requests", access.Role("user"), landing)
	rt.HandleFunc("GET /requests/new", access.Role("user"), s.newRequest)
	rt.HandleFunc("POST /requests", access.Role("user"), s.demoWrite(s.submit))
	rt.HandleFunc("GET /requests/{id}", access.Role("user"), s.thread)
	rt.HandleFunc("POST /requests/{id}/comments", access.Role("user"), s.demoWrite(s.comment))
	rt.HandleFunc("POST /requests/{id}/progress", access.Role("user"), s.demoWrite(s.progress))
	rt.HandleFunc("POST /requests/{id}/confirm", access.Role("user"), s.demoWrite(s.confirm))

	rt.HandleFunc("GET /admin", access.Role(AdminRole), s.admin)
	rt.HandleFunc("GET /admin/report", access.Role(AdminRole), s.report)
	rt.HandleFunc("GET /admin/history", access.Role(AdminRole), s.history)
	rt.HandleFunc("POST /admin/requests/{id}/triage", access.Role(AdminRole), s.demoWrite(s.triage))
	rt.HandleFunc("GET /admin/requests/{id}/notes", access.Role(AdminRole), s.notes)
	rt.HandleFunc("POST /admin/requests/{id}/notes", access.Role(AdminRole), s.demoWrite(s.saveNote))

	s.devRoutes(rt)

	return rt
}

// Handler is Routes as an http.Handler.
func (s *Server) Handler() http.Handler { return s.Routes() }
