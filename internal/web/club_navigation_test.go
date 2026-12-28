package web

import (
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestClubNavigationUsesConfiguredPublicURL(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}

	club := newServer(t, site, clubDataset(t, visitA))
	page := requestAt(t, club, member, "https://requests.demo.backbar.run/requests")
	assertResponse(t, page, 200, `href="https://southbay.backbar.run/handbook/" rel="noreferrer">Front desk</a>`)
	assertResponse(t, page, 200, `<span>Front desk</span>`)
	assertResponse(t, page, 200, "Everyone can see what you enter. Use fictional details only. The demo resets every 12 hours.")
	assertResponse(t, page, 200, `id="compose-dialog"`)
	assertResponse(t, page, 200, `hx-select="#request-form"`)
	assertResponse(t, page, 200, `id="hire"`)
	assertResponse(t, page, 200, `href="/static/room.css`)
	assertAbsent(t, page, "drawer.css", "drawer.js", "Social Convenor")
	assertResponse(t, page, 200, "This request does not reserve the room.")
	assertAbsent(t, page, "Read the club handbook", "/about/clubhouse/")
	assertResponse(t, page, 200, `href="https://bookings.demo.backbar.run/bookings" rel="noreferrer"`)
	assertResponse(t, page, 200, `href="https://register.demo.backbar.run/assets" rel="noreferrer"`)

	page = requestAt(t, club, member, "https://requests.demo.backbar.run/requests?hire=setup")
	assertResponse(t, page, 200, `name="start" type="time" value="11:00"`)
	assertResponse(t, page, 200, `name="arrive" type="time" value="10:15"`)
	assertResponse(t, page, 200, "Everyone can see this enquiry. Use fictional details only.")

	assertResponse(t, page, 200, `class="masthead-name" href="/requests"`)

	page = requestAt(t, club, member, "https://requests.demo.backbar.run/access")
	assertResponse(t, page, 200, `<a href="/requests">Open requests</a>`)
	assertAbsent(t, page, "Sign in to see your requests", `href="/">Return to the home page`)

	page = requestAt(t, club, member, "https://requests.demo.backbar.run/requests/01KBP000000000000000000099")
	assertResponse(t, page, 404, `href="/requests">Return to your requests`)
	assertAbsent(t, page, `href="/">Return to the home page`)

	page = requestAt(t, club, member, "https://requests.demo.backbar.run/requests/new?example=trolley")
	assertResponse(t, page, 200, `value="Seized wheel on launching trolley SBSC-TRL-003"`)
	assertResponse(t, page, 200, `href="https://register.demo.backbar.run/assets/SBSC-TRL-003" target="_blank" rel="noreferrer">Inspect trolley 3 in Register (new tab)</a>`)

	other := newServer(t, site)
	page = requestAt(t, other, member, "https://requests.demo.backbar.run/requests?club=1")
	assertResponse(t, page, 200, `href="/requests" aria-current="page">Requests</a>`)
	assertResponse(t, page, 200, `<span>Home</span>`)
	assertAbsent(t, page, `https://southbay.backbar.run/handbook/`, "Front desk", "compose-dialog", "The demo resets every 12 hours.")
	assertAbsent(t, page, "Read the club handbook", "/about/clubhouse/")
	assertAbsent(t, page, "register.demo.backbar.run", "hire=morning", "hire=setup")
	assertResponse(t, page, 200, "The Social Convenor checks availability.")
	page = requestAt(t, other, member, "https://requests.demo.backbar.run/requests/new?example=trolley")
	assertAbsent(t, page, "register.demo.backbar.run", "Inspect trolley 3 in Register")
	page = requestAt(t, other, member, "https://requests.demo.backbar.run/access")
	assertResponse(t, page, 200, "Sign in to see your requests")
	assertResponse(t, page, 200, `href="/">Return to the home page`)

	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	page = requestAt(t, club, admin, "https://requests.demo.backbar.run/admin")
	assertResponse(t, page, 200, "Request inbox")
	assertResponse(t, page, 200, `href="https://register.demo.backbar.run/assets"`)
	assertResponse(t, page, 200, `href="https://bookings.demo.backbar.run/bookings"`)
	assertResponse(t, page, 200, `<span>Front desk</span>`)
	assertAbsent(t, page, ">Administration</a>", "hire=morning", "hire=setup", "/admin/history")
	page = requestAt(t, club, admin, "https://requests.demo.backbar.run/")
	assertAbsent(t, page, "register.demo.backbar.run/assets/")
	page = requestAt(t, club, admin, "https://requests.demo.backbar.run/requests/new?example=trolley")
	assertAbsent(t, page, "register.demo.backbar.run/assets/", "Inspect trolley 3 in Register")
	page = requestAt(t, club, admin, "https://requests.demo.backbar.run/access")
	assertResponse(t, page, 200, `href="/requests">Open requests`)
	page = requestAt(t, club, admin, "https://requests.demo.backbar.run/requests/01KBP000000000000000000099")
	assertResponse(t, page, 404, `href="/admin">Return to inbox`)
	assertAbsent(t, page, `href="/requests">Return to your requests`)

	volunteer := testkit.Identity{Email: "volunteer@example.invalid", Roles: []string{"user", "volunteer"}}
	page = requestAt(t, club, volunteer, "https://requests.demo.backbar.run/requests")
	assertResponse(t, page, 200, `rel="noreferrer">Front desk</a>`)
	assertResponse(t, page, 200, "<span>Front desk</span>")
	assertAbsent(t, page, "bookings.demo.backbar.run", "register.demo.backbar.run", "data-club-tabs")

	guest := testkit.Identity{}
	page = requestAt(t, other, guest, "https://requests.demo.backbar.run/")
	assertResponse(t, page, 200, "Sign in to see requests")
	page = requestAt(t, club, guest, "https://requests.demo.backbar.run/")
	assertResponse(t, page, 200, `href="/requests">Open requests`)
	assertAbsent(t, page, "Sign in to see requests", "Open the example request", "register.demo.backbar.run")
	page = requestAt(t, club, guest, "https://requests.demo.backbar.run/requests")
	assertResponse(t, page, 401, "On the home page, choose “Open requests” to try again.")
	assertAbsent(t, page, "sign in from there")
	page = requestAt(t, club, guest, "https://requests.demo.backbar.run/access")
	assertResponse(t, page, 200, `href="/requests">Open requests`)
}

func TestSeededTrolleyThreadLinksToRegisterOnlyForClubVisit(t *testing.T) {
	testkit.SkipInMutationRun(t)
	seed, err := os.ReadFile("../../cmd/seed/testdata/requests.sql")
	if err != nil {
		t.Fatal(err)
	}
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	member := testkit.Identity{Email: "member@example.com", Roles: []string{"user"}}
	const trolley = "/requests/01KBP000000000000000000001"
	const room = "/requests/01KBP000000000000000000002"
	const registerLink = `href="https://register.demo.backbar.run/assets/SBSC-TRL-003" rel="noreferrer">Inspect trolley 3 in Register</a>`

	club := newServer(t, site, clubDataset(t, visitA, string(seed)))
	page := requestAt(t, club, member, clubURL+trolley)
	assertResponse(t, page, 200, "Wheel seized on launching trolley 3")
	assertResponse(t, page, 200, registerLink)
	assertAbsent(t, page, "The committee will review this request.")
	page = requestAt(t, club, member, clubURL+trolley+"?example=gear")
	assertResponse(t, page, 200, "Back to the gear checklist")
	assertResponse(t, page, 200, `href="https://register.demo.backbar.run/assets/SBSC-TRL-003?via=kit"`)

	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	page = requestAt(t, club, admin, clubURL+trolley+"?example=gear")
	assertResponse(t, page, 200, "Back to the gear checklist")
	assertResponse(t, page, 200, `href="https://register.demo.backbar.run/assets/SBSC-TRL-003?via=kit"`)

	page = requestAt(t, club, member, clubURL+room)
	assertResponse(t, page, 200, "A room for the junior sailing briefing")
	assertAbsent(t, page, registerLink)

	ordinary := newServer(t, site, clubDataset(t, visitA, string(seed)), func(d *Deps) {
		d.Config.PublicURL = origin
	})
	page = requestAt(t, ordinary, member, origin+trolley)
	assertResponse(t, page, 200, "The committee will review this request.")
	assertResponse(t, page, 200, "Wheel seized on launching trolley 3")
	assertAbsent(t, page, registerLink)
}

func TestClubMemberRequestTopicsPresetOnlyFixedFields(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	club := newServer(t, site, clubDataset(t, visitA))
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}

	for _, tc := range []struct {
		example, title, resource string
	}{
		{"gear", "Missing dinghy gear", "dinghy"},
		{"race", "Race day at Brannock Point", ""},
		{"outing", "My sailing plan", ""},
	} {
		page := requestAt(t, club, member, "https://requests.demo.backbar.run/requests/new?example="+tc.example+"&title=untrusted&body=untrusted")
		assertResponse(t, page, 200, `value="`+tc.title+`"`)
		assertResponse(t, page, 200, `<option value="general" selected>`)
		assertResponse(t, page, 200, `<textarea id="description"`)
		assertResponse(t, page, 200, `action="/requests?example=`+tc.example+`"`)
		assertAbsent(t, page, "untrusted", "data-unsent")
		if tc.resource == "" {
			assertResponse(t, page, 200, `<option value="" selected>`)
		} else {
			assertResponse(t, page, 200, `<option value="`+tc.resource+`" selected>`)
		}
	}
}

func TestClubMemberOutingContextSuggestsOnlyValidWeekendSession(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	club := newServer(t, site, clubDataset(t, visitA))
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}

	check := func(query, subject string) {
		t.Helper()
		page := requestAt(t, club, member, "https://requests.demo.backbar.run/requests/new?"+query)
		assertResponse(t, page, 200, `value="`+subject+`"`)
		assertResponse(t, page, 200, `action="/requests?example=outing"`)
		assertAbsent(t, page, "Untrusted purpose", "untrusted-id")
	}

	check("example=outing&day=2027-01-16&session=Morning&purpose=Untrusted+purpose&id=untrusted-id",
		"Sailing plan for Saturday 16 January, morning")
	check("example=outing&day=2027-01-17&session=Afternoon",
		"Sailing plan for Sunday 17 January, afternoon")

	for _, query := range []string{
		"example=outing&day=2027-01-16&day=2027-01-17&session=Morning",
		"example=outing&day=2027-01-16&session=Morning&session=Afternoon",
		"example=outing&day=not-a-date&session=Morning",
		"example=outing&day=2027-01-18&session=Morning",
		"example=outing&day=2027-01-16&session=Evening",
		"example=outing&session=Morning",
		"example=outing&day=2027-01-16",
	} {
		check(query, "My sailing plan")
	}
}

func TestClubTasksAfterSwitchingToCommittee(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	club := newServer(t, site, clubDataset(t, visitA))
	admin := testkit.Identity{Email: "committee@example.invalid", Roles: []string{"user", "admin"}}
	const base = "https://requests.demo.backbar.run/requests"
	for example, arrive := range map[string]string{"morning": "", "setup": "10:15"} {
		page := requestAt(t, club, admin, base+"?hire="+example)
		for _, want := range []string{`id="clubroom"`, `id="hire"`, `href="/static/room.css`, `name="arrive" type="time" value="` + arrive + `"`, `href="/requests">Inbox`} {
			assertResponse(t, page, 200, want)
		}
		assertAbsent(t, page, "drawer.css", "drawer.js", "Social Convenor")
	}
	for _, q := range []string{"", "?hire=unknown", "?hire=setup&hire=morning"} {
		page := requestAt(t, club, admin, base+q)
		assertResponse(t, page, 200, "Request inbox")
		assertAbsent(t, page, `id="hire"`)
	}
	page := requestAt(t, newServer(t, site), admin, base+"?hire=setup")
	assertResponse(t, page, 200, "Request inbox")
	assertAbsent(t, page, `id="hire"`)
	page = requestAt(t, club, admin, base+"/new?example=gear")
	assertResponse(t, page, 200, `value="Missing dinghy gear"`)
	assertResponse(t, page, 200, "Back to the gear checklist")
}

func TestClubMemberRequestTopicIgnoresOtherContextsAndValues(t *testing.T) {
	site := Site{Title: "Requests", Pack: "chartroom", Native: true}
	club := newServer(t, site, clubDataset(t, visitA))
	ordinary := newServer(t, site)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "admin@example.invalid", Roles: []string{"user", "admin"}}
	volunteer := testkit.Identity{Email: "volunteer@example.invalid", Roles: []string{"user", "volunteer"}}

	for _, tc := range []struct {
		server *testServer
		who    testkit.Identity
		query  string
	}{
		{ordinary, member, "example=gear"},
		{club, admin, "example=gear&example=race"},
		{club, volunteer, "example=gear"},
		{club, member, "example=gear&example=race"},
		{club, member, "example=unknown"},
		{club, member, "example=gear&from=compose"},
	} {
		page := requestAt(t, tc.server, tc.who, "https://requests.demo.backbar.run/requests/new?"+tc.query)
		assertAbsent(t, page, `value="Missing dinghy gear"`, `value="Race day at Brannock Point"`, `value="My sailing plan"`)
	}
}

func TestRaceEnquiryKeepsEditsAndWayBack(t *testing.T) {
	testkit.SkipInMutationRun(t)
	t.Setenv("WORD_FILTER", "on")
	club := newServer(t, nativeSite, clubDataset(t, visitA))
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	same := map[string]string{"Origin": clubURL}
	draft := url.Values{"demo_generation": {visitA}, "title": {"Check the Sunday start"}, "category": {"general"}}
	const action = "/requests?example=race"
	const back = `href="https://southbay.backbar.run/racing/regatta-2027/" rel="noreferrer"`
	invalid := club.request(member, "POST", action, draft, same)
	assertResponse(t, invalid, 422, `value="Check the Sunday start"`)
	assertResponse(t, invalid, 422, back)
	assertResponse(t, invalid, 422, `id="request-form" data-unsent`)
	assertResponse(t, invalid, 422, `action="`+action+`"`)
	// A refused draft can be corrected without losing its original task.
	draft.Set("body", "shit <sample>")
	refused := club.request(member, "POST", action, draft, same)
	assertResponse(t, refused, 422, "shit &lt;sample&gt;")
	assertResponse(t, refused, 422, back)
	assertResponse(t, refused, 422, `action="`+action+`"`)

	draft.Set("body", "Can we arrive at ten?")
	saved := club.request(member, "POST", action, draft, same)
	assertResponse(t, saved, 303, "")
	loc := saved.Header().Get("Location")
	if !strings.HasPrefix(loc, "/requests/") || !strings.HasSuffix(loc, "?example=race&saved=submitted") {
		t.Fatalf("wrong conversation URL %q", loc)
	}
	thread := requestAt(t, club, member, clubURL+loc)
	assertResponse(t, thread, 200, "Check the Sunday start")
	assertResponse(t, thread, 200, back)
	assertAbsent(t, thread, "data-return-row")

	// An explicit separate draft has unsent text even before the next edit.
	draft.Set("draft", "separate")
	draft.Set("body", "What time can the second boat start?")
	separate := club.request(member, "POST", action, draft, same)
	assertResponse(t, separate, 200, `id="request-form" data-unsent`)
	assertResponse(t, separate, 200, draft.Get("body"))
	assertResponse(t, separate, 200, back)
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
