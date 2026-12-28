package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/frame"
	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/testkit"
	"github.com/backbar-dev/requests/brand"
)

func TestDemoSwitchHeader(t *testing.T) {
	t.Setenv(frame.EnvAncestor, "")
	t.Setenv(frame.EnvBuiltURL, "")
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch")
	cfg, err := frame.FromEnv("https://requests.example.com", "requests")
	if err != nil {
		t.Fatal(err)
	}
	b, err := brand.Load()
	if err != nil {
		t.Fatal(err)
	}
	site := Site{Title: "Requests", Organisation: "South Bay Sailing Club", Pack: b.Pack.Name, HeadingFont: b.HeadingFont()}
	if bp, ok := b.PackV2(); ok {
		site.Native = true
		site.BodyFont = b.BodyFont()
		site.Material = bp.Material
		site.Navigation = bp.Navigation
		site.Texture = bp.Texture
		site.States = bp.States
		site.Masthead = bp.Masthead
	}
	srv, err := New(Deps{Site: site, Frame: cfg})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, role, target, label string
		admin                     bool
	}{
		{"/requests", "Member", "admin", "Switch to administrator", false},
		{"/admin", "Administrator", "member", "Switch to member", true},
	} {
		id := gateway.Identity{Email: "member@example.com", Name: "Alex Lee", Roles: []string{"user"}}
		if tc.admin {
			id.Email = "admin@example.com"
			id.Roles = append(id.Roles, AdminRole)
		}
		r := httptest.NewRequest("GET", tc.path, nil)
		r = r.WithContext(gateway.WithIdentity(r.Context(), id))
		for _, enabled := range []bool{true, false} {
			srv.frame = frame.Config{}
			if enabled {
				srv.frame = cfg
			}
			v := srv.newView(r, "Requests", inboxView{Heading: "Requests", Admin: tc.admin, Submit: !tc.admin})
			var out strings.Builder
			if err := srv.pages.byName["inbox.html"].ExecuteTemplate(&out, "layout", v); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if strings.Contains(html, "data-visit=") {
				t.Fatal("ordinary installation offered a conversation return")
			}
			if !enabled {
				if strings.Contains(html, "demo-switch") {
					t.Fatal("unexpected role switch without a destination")
				}
				continue
			}
			link := "https://demo.example.com/demo/switch?as=" + tc.target
			if strings.Count(html, `class="demo-switch"`) != 1 || !strings.Contains(html, link) || !strings.Contains(html, tc.label) || !strings.Contains(html, "Signed in as <strong>"+tc.role+"</strong>") || !strings.Contains(html, "roles.css") {
				t.Errorf("%s missing role or switch to %s", tc.path, tc.target)
			}
		}
	}
}

func TestClubConversationSwitch(t *testing.T) {
	t.Setenv(frame.EnvSwitchAdminRole, "")
	t.Setenv(frame.EnvSwitchURL, "https://demo.example.com/demo/switch?rd=https%3A%2F%2Frequests.demo.backbar.run%2Frequests")
	cfg, err := frame.FromEnv(clubURL, "requests")
	if err != nil {
		t.Fatal(err)
	}
	club := newServer(t, nativeSite, clubDataset(t, visitA), func(d *Deps) { d.Frame = cfg })
	who := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	page := requestAt(t, club, who, clubURL+"/requests")
	assertResponse(t, page, 200, `data-visit="`+visitA+`" data-account="Member"`)
	assertResponse(t, page, 200, `as=admin&amp;rd=https%3A%2F%2Frequests.demo.backbar.run%2Frequests"`)
	who.Roles = []string{"user", AdminRole}
	page = requestAt(t, club, who, clubURL+"/requests")
	assertResponse(t, page, 200, `data-visit="`+visitA+`" data-account="Administrator"`)
	assertResponse(t, page, 200, `as=member&amp;rd=https%3A%2F%2Frequests.demo.backbar.run%2Frequests"`)
}
