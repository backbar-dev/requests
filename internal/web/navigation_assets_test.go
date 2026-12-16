package web

import (
	"strings"
	"testing"
)

func TestNavigationAssets(t *testing.T) {
	for _, tc := range []struct {
		name, page     string
		data           any
		native, alpine bool
	}{
		{"native inbox", "inbox.html", inboxView{}, true, false},
		{"native submission", "submit.html", submissionView{}, true, true},
		{"classic inbox", "inbox.html", inboxView{}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := New(Deps{Site: Site{Native: tc.native}})
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			v := view{Site: s.site, SignedIn: true, Role: "Member", Data: tc.data}
			if err := s.pages.byName[tc.page].ExecuteTemplate(&out, "layout", v); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			app := strings.Index(html, "/js/app.js?")
			alpine := strings.Index(html, "/js/vendor/alpine-csp.min.js?")
			if (app >= 0) != tc.alpine || (alpine >= 0) != tc.alpine || app > alpine {
				t.Fatal("unexpected Alpine assets or load order")
			}
			if strings.Contains(html, `class="tabbar"`) != tc.native || strings.Contains(html, `class="menu-button"`) == tc.native || strings.Contains(html, `x-data="menu"`) == tc.native {
				t.Fatal("unexpected navigation controls")
			}
		})
	}
}
