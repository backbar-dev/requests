package web

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
)

const clubURL = "https://requests.demo.backbar.run"
const visitA = "348e3fc4806df2a233ab07d41caae1da"
const visitB = "03ccc5233eb52f62a0f77a29ba24e052"

func clubDataset(t *testing.T, generation string, seed ...string) func(*Deps) {
	t.Helper()
	return func(d *Deps) {
		d.Config.PublicURL = clubURL
		db, err := sqlitex.Open(d.Store.Path())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec("CREATE TABLE demo_generation (id INTEGER PRIMARY KEY CHECK(id = 1), value TEXT NOT NULL)"); err != nil {
			t.Fatal(err)
		}
		for _, statement := range seed {
			if _, err := db.ExecContext(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = db.Exec("INSERT INTO demo_generation VALUES (1, ?)", generation); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClubNeedsPreparedDataset(t *testing.T) {
	s := newServer(t, nativeSite)
	d := Deps{Store: s.Store, Site: nativeSite}
	d.Config.PublicURL = clubURL
	if _, err := New(d); err == nil {
		t.Fatal("unseeded demo started")
	}
	clubDataset(t, "invalid")(&d)
	if _, err := New(d); err == nil {
		t.Fatal("malformed demo generation accepted")
	}
	ordinary := requestAt(t, s, testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}, clubURL+"/requests/new?demo_generation="+visitA)
	assertResponse(t, ordinary, 200, `id="request-form"`)
	assertAbsent(t, ordinary, "demo_generation", "Everyone can see what you enter.")
}

func TestClubWriteRoutes(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	s := newServer(t, nativeSite, clubDataset(t, visitB))
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	same := map[string]string{"Origin": clubURL}
	stale := url.Values{"demo_generation": {visitA}, "body": {"Discard this draft."}}
	// Exercise the registered table, so a new write route must be guarded too.
	writes := 0
	for _, route := range s.app.Routes().Routes() {
		switch route.Method {
		case "GET", "HEAD", "OPTIONS":
			continue
		}
		writes++
		who := member
		who.Roles = []string{route.Level.RoleName()}
		path := strings.ReplaceAll(route.Path, "{id}", "01KAAAAAAAAAAAAAAAAAAAAAAA")
		t.Run(route.Pattern, func(t *testing.T) {
			w := s.request(who, route.Method, path, stale, same)
			assertResponse(t, w, 409, "Your change was not saved.")
			assertAbsent(t, w, stale.Get("body"))
		})
	}
	if writes != 6 {
		t.Fatalf("check the new set of %d write routes", writes)
	}
	assertResponse(t, s.request(member, "POST", "/requests", stale, map[string]string{"Origin": "https://other.example.invalid"}), 403, "")
	assertResponse(t, s.request(member, "POST", "/admin/requests/1/notes", stale, same), 403, "")
	for _, values := range [][]string{nil, {visitB, visitB}, {visitA}} {
		refused := s.request(member, "POST", "/requests?demo_generation="+visitB, url.Values{
			"demo_generation": values, "body": {"shit from an old visit"},
		}, same)
		assertResponse(t, refused, 409, `href="/requests/new"`)
		assertAbsent(t, refused, "shit from an old visit", visitB)
	}
}

func TestClubReplyAcrossReset(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	const thread = "/requests/01KBP000000000000000000001"
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	same := map[string]string{"Origin": clubURL}
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Each reset seeds the same trolley request and a different generation.
	visit := func(generation string) (*testServer, url.Values) {
		t.Helper()
		s := newServer(t, nativeSite, clubDataset(t, generation, string(seed)))
		page := requestAt(t, s, member, clubURL+thread)
		assertResponse(t, page, 200, "Wheel seized on launching trolley 3")
		fields := regexp.MustCompile(`(?s)<form action="[^"]+/comments[^"]*".*?name="demo_generation" value="([^"]+)".*?name="attempt" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
		if len(fields) != 3 || fields[1] != generation {
			t.Fatal("missing the current generation or reply attempt")
		}
		return s, url.Values{"demo_generation": {fields[1]}, "attempt": {fields[2]}, "body": {"Has the wheel been checked?"}}
	}
	_, held := visit(visitA)
	fresh, reply := visit(visitB)
	stale := fresh.request(member, "POST", thread+"/comments", held, map[string]string{"Origin": clubURL, "HX-Request": "true"})
	assertResponse(t, stale, 409, "Your change was not saved.")
	assertAbsent(t, stale, held.Get("body"))
	if stale.Header().Get("HX-Redirect") != "/requests?visit=ended" {
		t.Fatal("old enhanced form did not leave the thread")
	}
	recovery := requestAt(t, fresh, member, clubURL+stale.Header().Get("HX-Redirect"))
	assertResponse(t, recovery, 200, `href="/requests/new"`)
	assertAbsent(t, recovery, held.Get("body"), held.Get("attempt"))
	assertAbsent(t, requestAt(t, fresh, member, clubURL+thread), held.Get("body"))
	for range 2 {
		assertResponse(t, fresh.request(member, "POST", thread+"/comments", reply, same), 303, "")
	}
	current := requestAt(t, fresh, member, clubURL+thread)
	if strings.Count(current.Body.String(), reply.Get("body")) != 1 {
		t.Fatal("expected one fresh reply after retry")
	}

	// A serving copy left running while the data changes must also stop.
	db, err := sqlitex.Open(fresh.Store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE demo_generation SET value = ? WHERE id = 1", visitA); err != nil {
		t.Fatal(err)
	}
	changed := fresh.request(member, "POST", thread+"/comments", url.Values{"demo_generation": {visitB}, "body": {"An obsolete process."}}, same)
	assertResponse(t, changed, 409, "Your change was not saved.")
	assertAbsent(t, requestAt(t, fresh, member, clubURL+thread), "An obsolete process.")
}
