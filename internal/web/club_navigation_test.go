package web

import (
	"net/http/httptest"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestClubNavigationUsesConfiguredPublicURL(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}

	club := newServer(t, site, func(d *Deps) {
		d.Config.PublicURL = "https://requests.backbar.run"
	})
	page := requestAt(t, club, member, "https://requests.backbar.run/requests")
	assertResponse(t, page, 200, `href="https://southbay.backbar.run/handbook/" rel="noreferrer">Front desk</a>`)
	assertResponse(t, page, 200, `<span>Front desk</span>`)
	assertResponse(t, page, 200, "Everything you enter is visible to other visitors.")
	assertResponse(t, page, 200, `id="compose-dialog"`)
	assertResponse(t, page, 200, `hx-select="#request-form"`)

	other := newServer(t, site)
	page = requestAt(t, other, member, "https://requests.backbar.run/requests?club=1")
	assertResponse(t, page, 200, `href="/requests" aria-current="page">Requests</a>`)
	assertResponse(t, page, 200, `<span>Home</span>`)
	assertAbsent(t, page, `https://southbay.backbar.run/handbook/`, "Front desk", "compose-dialog", "The demo resets every 12 hours.")

	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	page = requestAt(t, club, admin, "https://requests.backbar.run/admin")
	assertResponse(t, page, 200, "Request inbox")
	assertAbsent(t, page, "Front desk")
}

func requestAt(t *testing.T, s *testServer, who testkit.Identity, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", target, nil)
	who.Sign(r)
	s.signer.Sign(r)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
