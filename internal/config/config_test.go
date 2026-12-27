package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://starter.example.org/")
	t.Setenv("TIME_ZONE", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://starter.example.org" || c.AuthURL != "https://auth.example.org" {
		t.Fatalf("%+v", c)
	}
	if c.Zone.String() != "UTC" {
		t.Fatalf("the zone without TIME_ZONE is %v, want UTC", c.Zone)
	}
	t.Setenv("TIME_ZONE", "Australia/Melbourne")
	if c, err := Load(); err != nil || c.Zone.String() != "Australia/Melbourne" {
		t.Fatalf("TIME_ZONE: %v %v", c.Zone, err)
	}
}

func TestDemoRequiresSignedIdentity(t *testing.T) {
	t.Setenv("STANDALONE_PROVIDER", "")
	t.Setenv("SIGN_OUT_URL", "")
	t.Setenv("PUBLIC_URL", DemoURL+"/")
	for _, mode := range []string{"", "off", "warn"} {
		t.Setenv("GATEWAY_ASSERTION", mode)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "GATEWAY_ASSERTION=enforce") {
			t.Errorf("demo with assertion mode %q: %v", mode, err)
		}
	}
	t.Setenv("GATEWAY_ASSERTION", "enforce")
	if cfg, err := Load(); err != nil || cfg.PublicURL != DemoURL {
		t.Fatalf("demo with signed identity: %q, %v", cfg.PublicURL, err)
	}
	// An alternate spelling must not silently start an ordinary installation.
	for _, alias := range []string{DemoURL + ":443", DemoURL + ".", strings.ToUpper(DemoURL)} {
		t.Setenv("PUBLIC_URL", alias)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PUBLIC_URL") {
			t.Errorf("accepted demo alias %q: %v", alias, err)
		}
	}
}

func TestSignOutSettings(t *testing.T) {
	const origin = "https://starter.example.org"
	const action = origin + "/_backbar/sign-out"
	t.Setenv("PUBLIC_URL", origin+"/")
	for _, tc := range []struct{ provider, action, assertion, invalid string }{
		{"", "", "", ""},
		{"", action, "enforce", ""},
		{"authelia", "", "off", ""},
		{"other", "", "", "STANDALONE_PROVIDER"},
		{"", origin + "/logout", "", "SIGN_OUT_URL"},
		{"", "https://auth.example.org/_backbar/sign-out", "", "SIGN_OUT_URL"},
		{"", action + "?next=/", "", "SIGN_OUT_URL"},
		{"authelia", action, "", "SIGN_OUT_URL"},
		{"authelia", "", "warn", "GATEWAY_ASSERTION"},
		{"authelia", "", "enforce", "GATEWAY_ASSERTION"},
	} {
		t.Setenv("STANDALONE_PROVIDER", tc.provider)
		t.Setenv("SIGN_OUT_URL", tc.action)
		t.Setenv("GATEWAY_ASSERTION", tc.assertion)
		cfg, err := Load()
		if tc.invalid != "" {
			if err == nil || !strings.Contains(err.Error(), tc.invalid) {
				t.Errorf("expected %s error for %+v, got %v", tc.invalid, tc, err)
			}
		} else if err != nil || cfg.SignOutURL != tc.action || cfg.StandaloneAuthelia != (tc.provider == "authelia") {
			t.Errorf("wrong profile for %+v: %v", tc, err)
		}
	}
}

func TestZone(t *testing.T) {
	for _, name := range []string{"UTC", "Australia/Melbourne", "Europe/London", " Pacific/Auckland "} {
		if z, err := Zone(name); err != nil || z.String() != strings.TrimSpace(name) {
			t.Errorf("Zone(%q) = %v, %v", name, z, err)
		}
	}
	for _, name := range []string{"", "Local", "Australia/Nowhere", "Melbourne", "AEST", "../../etc/passwd"} {
		if _, err := Zone(name); err == nil {
			t.Errorf("Zone(%q) accepted", name)
		} else if !strings.Contains(err.Error(), "Australia/Melbourne") {
			t.Errorf("Zone(%q): the refusal gives no example: %v", name, err)
		}
	}
}

// Without TIME_ZONE the app runs in UTC and logs exactly one warning, which
// names the setting; with it, the app logs none.
func TestZoneUnsetWarning(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://starter.example.org")
	for _, v := range []string{"", "   "} {
		t.Setenv("TIME_ZONE", v)
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.Zone.String() != "UTC" || !c.ZoneUnset {
			t.Fatalf("TIME_ZONE=%q: zone %v, unset %v", v, c.Zone, c.ZoneUnset)
		}
		if w := c.Warnings(); len(w) != 1 || w[0] != ZoneUnsetWarning || !strings.Contains(w[0], "TIME_ZONE") {
			t.Fatalf("TIME_ZONE=%q: warnings %q", v, w)
		}
	}
	for _, v := range []string{"UTC", "Australia/Melbourne"} {
		t.Setenv("TIME_ZONE", v)
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.ZoneUnset || len(c.Warnings()) != 0 {
			t.Fatalf("TIME_ZONE=%s: unset %v, warnings %q", v, c.ZoneUnset, c.Warnings())
		}
	}
}

func TestRefusals(t *testing.T) {
	cases := map[string]map[string]string{
		"no public url":        {"PUBLIC_URL": ""},
		"placeholder":          {"PUBLIC_URL": "https://x.example.org", "EMAIL_BACKEND": "smtp", "SMTP_HOST": "h", "SMTP_USER": "u", "SMTP_PASS": "CHANGE_ME"},
		"smtp missing":         {"PUBLIC_URL": "https://x.example.org", "EMAIL_BACKEND": "smtp"},
		"bad backend":          {"PUBLIC_URL": "https://x.example.org", "EMAIL_BACKEND": "carrier-pigeon"},
		"bad from":             {"PUBLIC_URL": "http://127.0.0.1:8080", "EMAIL_BACKEND": "log", "EMAIL_FROM": "not an address"},
		"http on a server":     {"PUBLIC_URL": "http://starter.example.org"},
		"path":                 {"PUBLIC_URL": "https://starter.example.org/app"},
		"credentials":          {"PUBLIC_URL": "https://u:p@starter.example.org"},
		"query":                {"PUBLIC_URL": "https://starter.example.org/?x=1"},
		"log mail on a server": {"PUBLIC_URL": "https://starter.example.org", "EMAIL_BACKEND": "log", "EMAIL_FROM": "A <a@example.org>"},
		"unknown zone":         {"PUBLIC_URL": "https://starter.example.org", "TIME_ZONE": "Australia/Nowhere"},
		"server's own zone":    {"PUBLIC_URL": "https://starter.example.org", "TIME_ZONE": "Local"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("accepted")
			} else if name == "placeholder" && !strings.Contains(err.Error(), "SMTP_PASS") {
				t.Fatalf("error does not name the setting: %v", err)
			}
		})
	}
}

func TestLocalDevelopment(t *testing.T) {
	t.Setenv("PUBLIC_URL", "http://127.0.0.1:8080")
	t.Setenv("EMAIL_BACKEND", "log")
	t.Setenv("EMAIL_FROM", "Dev <dev@example.org>")
	if _, err := Load(); err != nil {
		t.Fatalf("local development settings refused: %v", err)
	}
}

func TestDemoResetEvery(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://starter.example.org")
	c, err := Load()
	if err != nil || c.DemoResetEvery != 0 {
		t.Fatalf("unset: %v, %v", c.DemoResetEvery, err)
	}
	t.Setenv("DEMO_RESET_EVERY", "12h")
	if c, err = Load(); err != nil || c.DemoResetEvery != 12*time.Hour {
		t.Fatalf("12h: %v, %v", c.DemoResetEvery, err)
	}
	for _, bad := range []string{"30m", "90m", "169h", "0h", "-12h", "twelve", "12"} {
		t.Setenv("DEMO_RESET_EVERY", bad)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DEMO_RESET_EVERY") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
