package web

import (
	"bytes"
	"compress/gzip"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/backbar-dev/requests/brand"
)

// nativeSite is an app's settings before the pack's choices are added.
var nativeSite = Site{Title: "Requests", Organisation: "Org", ContactEmail: "help@example.org", AuthURL: "https://auth.example.org", DataClass: "none", Pack: "example", HeadingFont: "fonts/pack/Figtree-Variable.woff2"}

// With a version 2 pack, the layout opts in to the native structure: the
// stylesheet and script, the pack's choices on <body>, the small title, the
// tab bar and the account sheet. Signed out, there is no tab bar.
func TestNativeShell(t *testing.T) {
	site := nativeSite
	site.Pack, site.Native, site.BodyFont = "sailcloth", true, "fonts/pack/AtkinsonHyperlegibleNext-Variable.woff2"
	site.Material, site.Navigation, site.Texture, site.States, site.Units, site.Masthead = "layers", "top", "none", "symbols", "plain", "plain"
	h := newServer(t, site)
	body := get(h, "/requests", "ann@example.org", "user").Body.String()
	for _, want := range []string{
		`/static/native.min.css?v=`, `/static/js/native.js?v=`,
		`class="layout layout--pack native" data-material="layers" data-nav="top" data-texture="none" data-states="symbols" data-masthead="plain"`,
		`<p class="bar-title" aria-hidden="true">My requests</p>`,
		`<nav class="tabbar" aria-label="Sections">`, `href="/requests" aria-current="page"`,
		`popovertarget="account"`, `<div class="sheet" id="account" popover`,
		`href="/brand/fonts/pack/AtkinsonHyperlegibleNext-Variable.woff2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the native shell lacks %q", want)
		}
	}
	if strings.Contains(body, "/static/app.css") {
		t.Error("the native shell loads app.css as well as the bundle")
	}
	if strings.Contains(body, "fonts/atkinson-hyperlegible-next.woff2") {
		t.Error("the native shell still preloads the version 1 body font")
	}
	guest := get(h, "/", "", "").Body.String()
	if strings.Contains(guest, "Sign out") {
		t.Error("a signed-out page offers sign-out")
	}
	if strings.Contains(guest, `class="tabbar"`) {
		t.Error("a signed-out page shows the tab bar")
	}
}

func TestNativeSignOut(t *testing.T) {
	site := nativeSite
	site.Native = true
	form := `<form method="post" action="` + origin + `/_backbar/sign-out"`
	link := `href="` + site.AuthURL + "/logout?rd=" + url.QueryEscape(origin+"/") + `"`
	for _, mode := range []struct{ name, want, reject string }{
		{"backbar", form, link},
		{"authelia", link, form},
	} {
		t.Run(mode.name, func(t *testing.T) {
			s := newServer(t, site, func(d *Deps) { d.Config.StandaloneAuthelia = mode.name == "authelia" })
			for _, page := range []struct{ path, roles string }{{"/requests", "user"}, {"/admin", "user,admin"}} {
				body := get(s, page.path, "ann@example.org", page.roles).Body.String()
				menu, sheet, _ := strings.Cut(body, `id="account"`)
				for area, html := range map[string]string{"masthead": menu, "account": sheet} {
					if !strings.Contains(html, mode.want) || strings.Contains(html, mode.reject) || strings.Count(html, "Sign out") != 1 {
						t.Errorf("%s %s: expected one sign-out via %s", page.path, area, mode.want)
					}
				}
			}
		})
	}
}

// A version 2 pack with masthead: band keeps its header band in the bar,
// and native.css draws the band, the motif and the line only then.
func TestNativeMastheadBand(t *testing.T) {
	site := nativeSite
	site.Pack, site.Native = "acme", true
	site.Material, site.Navigation, site.Texture, site.States, site.Units, site.Masthead = "paper", "top", "edge", "symbols", "plain", "band"
	body := get(newServer(t, site), "/requests", "ann@example.org", "user").Body.String()
	if !strings.Contains(body, `data-masthead="band"`) {
		t.Error("the layout does not mark the band masthead")
	}
	css, err := embedded.ReadFile("static/native.min.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`[data-masthead="band"] .masthead{`, `background: var(--brand-band)`} {
		if !strings.Contains(string(css), want) {
			t.Errorf("native.min.css lacks %q", want)
		}
	}
}

func TestPercent(t *testing.T) {
	if got := percent(61, "si"); got != "61 %" {
		t.Errorf("si: %q", got)
	}
	if got := percent(61.5, "plain"); got != "61.5%" {
		t.Errorf("plain: %q", got)
	}
}

// TestNativeWeight estimates page bodies, excluding transport headers.
// A browser trace is needed for dynamic loads, cache misses and timing.
func TestNativeWeight(t *testing.T) {
	b, err := brand.Load()
	if err != nil {
		t.Fatal(err)
	}
	site := nativeSite
	site.Native, site.Pack = true, "chartroom"
	site.HeadingFont, site.BodyFont = b.HeadingFont(), b.BodyFont()
	h := newServer(t, site)
	for _, page := range []struct{ path, roles string }{
		{"/requests", "user"},
		{"/admin", "user,admin"},
	} {
		t.Run(page.path, func(t *testing.T) {
			resp := get(h, page.path, "ann@example.org", page.roles)
			if resp.Code != 200 {
				t.Fatalf("page returned %d", resp.Code)
			}
			html := resp.Body.Bytes()
			warm := compressedSize(t, html)
			cold, own := warm, 0
			// Match the local assets emitted by layout.html and SVG use tags.
			// Each versioned URL counts once even when several rows use it.
			refs := regexp.MustCompile(`<(?:link|script|img|use)\b[^>]*?\s(?:href|src)="(/(?:static|brand)/[^"#]+)`)
			seen := make(map[string]bool)
			for _, m := range refs.FindAllSubmatch(html, -1) {
				url := string(m[1])
				if seen[url] {
					continue
				}
				seen[url] = true
				r := get(h, url, "", "")
				if r.Code != 200 || r.Body.Len() == 0 {
					t.Fatalf("missing asset %s (HTTP %d)", url, r.Code)
				}
				path, _, _ := strings.Cut(url, "?")
				n := r.Body.Len()
				code := strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".js")
				if code || strings.HasSuffix(path, ".svg") {
					n = compressedSize(t, r.Body.Bytes())
				}
				if code && !strings.Contains(path, "/vendor/") {
					own += n
				}
				cold += n
			}
			if own == 0 {
				t.Fatal("no application styles or scripts measured")
			}
			reportWeight(t, "application CSS and JS", own, 100)
			reportWeight(t, "initial page", cold, 300)
			reportWeight(t, "cached navigation (HTML only)", warm, 25)
		})
	}
}

func compressedSize(t *testing.T, data []byte) int {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Len()
}

func reportWeight(t *testing.T, label string, size, targetKiB int) {
	t.Helper()
	note := ""
	if size > targetKiB*1024 {
		note = " (investigate the increase)"
	}
	t.Logf("%s %.1f KiB, advisory target %d KiB%s", label, float64(size)/1024, targetKiB, note)
}
