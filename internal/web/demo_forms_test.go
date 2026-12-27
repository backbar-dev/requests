package web

import (
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestClubWriteFormsCarryCurrentGeneration(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(t, nativeSite, clubDataset(t, visitB, string(seed)))
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.com", Roles: []string{"user", "admin"}}
	const open = "/requests/01KBP000000000000000000001"
	const resolved = "/requests/01KBP000000000000000000003"
	const notes = "/admin" + open + "/notes"
	hx := map[string]string{"HX-Request": "true"}
	check := map[string]string{"HX-Request": "true", "HX-Target": "thread-entries"}

	type formPage struct {
		name, path string
		who        testkit.Identity
		headers    map[string]string
		actions    []string
	}
	pages := []formPage{
		{"clubroom", "/requests", member, nil, []string{"/requests"}},
		{"submission", "/requests/new", member, nil, []string{"/requests"}},
		{"member thread", resolved, member, nil, []string{resolved + "/comments", resolved + "/confirm"}},
		{"committee thread", open, admin, nil, []string{open + "/comments", open + "/progress", "/admin" + open + "/triage"}},
		{"internal notes", notes, admin, nil, []string{notes}},
		{"conversation fragment", resolved, member, hx, []string{resolved + "/comments", resolved + "/confirm"}},
		{"member reply check", resolved, member, check, []string{resolved + "/confirm"}},
		{"committee reply check", open, admin, check, []string{open + "/progress"}},
	}
	if demoMail {
		pages = append(pages,
			formPage{"mail compose", "/requests/new?mail=1", member, nil, []string{"/requests?mail=1"}},
			formPage{"mail reply", open + "?mail=1", member, nil, []string{open + "/comments?mail=1"}},
		)
	}

	forms := regexp.MustCompile(`(?s)<form\b([^>]*)>(.*?)</form>`)
	post := regexp.MustCompile(`\s(method="post"|hx-post=)`)
	action := regexp.MustCompile(`\saction="([^"]+)"`)
	const field = `<input type="hidden" name="demo_generation" value="` + visitB + `">`
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			w := s.request(page.who, http.MethodGet, page.path, nil, page.headers)
			assertResponse(t, w, http.StatusOK, "")
			var actions []string
			for _, form := range forms.FindAllStringSubmatch(w.Body.String(), -1) {
				if !post.MatchString(form[1]) {
					continue
				}
				target := action.FindStringSubmatch(form[1])
				if len(target) != 2 {
					t.Fatalf("write form has no action: %s", form[1])
				}
				if target[1] == s.app.site.SignOutURL {
					continue
				}
				actions = append(actions, target[1])
				if strings.Count(form[2], `name="demo_generation"`) != 1 || !strings.Contains(form[2], field) {
					t.Errorf("form for %s must carry one hidden field with the current demo generation", target[1])
				}
			}
			slices.Sort(actions)
			slices.Sort(page.actions)
			if !slices.Equal(actions, page.actions) {
				t.Errorf("write form actions = %q, want %q", actions, page.actions)
			}
		})
	}
}
