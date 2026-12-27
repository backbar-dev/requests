// Package config reads the app's settings from the environment. The app
// refuses to start if a required setting is missing, or still holds the
// CHANGE_ME placeholder copied from .env.example.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/wallclock"
)

const demoHost = "requests.demo.backbar.run"

// DemoURL identifies the shared South Bay installation and its disposable data.
const DemoURL = "https://" + demoHost

// Config is every setting the app reads.
type Config struct {
	// ListenAddr is where the container listens. Caddy is the only client.
	ListenAddr string
	// PublicURL is the app's address as browsers see it. Writes from any
	// other origin are refused, and links in email are built from it.
	PublicURL string
	// SignOutURL is the same-origin form action supplied by Backbar.
	SignOutURL string
	// Only the standalone Compose profile chooses Authelia's sign-out link.
	StandaloneAuthelia bool
	// AuthURL is the standalone gateway's address.
	AuthURL string
	// SQLitePath is the live database; SnapshotPath is the copy the
	// backup reads.
	SQLitePath   string
	SnapshotPath string

	// EmailBackend is "off", "log" or "smtp".
	EmailBackend string
	EmailFrom    mail.Address
	SMTPHost     string
	SMTPUser     string
	SMTPPass     string

	// MembersURL and MembersToken reach the gateway's members endpoint, for
	// an app that lists groups under members in app.yaml.
	MembersURL   string
	MembersToken string

	// Zone is the time zone in which the app shows dates and times and
	// reads the ones people type, from TIME_ZONE, such as
	// Australia/Melbourne. It is UTC when TIME_ZONE is not set, and
	// ZoneUnset then says so, for the warning the app logs at start-up.
	Zone      *time.Location
	ZoneUnset bool

	// DemoResetEvery is how often the shared demonstration's records are
	// replaced with the fictional club records, from DEMO_RESET_EVERY, such
	// as 12h. Zero, when the setting is absent, never resets.
	DemoResetEvery time.Duration
}

const placeholder = "CHANGE_ME"

// Load reads the environment.
func Load() (Config, error) {
	provider := env("STANDALONE_PROVIDER", "")
	c := Config{
		ListenAddr:         env("LISTEN_ADDR", ":8080"),
		PublicURL:          strings.TrimRight(env("PUBLIC_URL", ""), "/"),
		AuthURL:            strings.TrimRight(env("AUTH_URL", ""), "/"),
		SignOutURL:         env("SIGN_OUT_URL", ""),
		StandaloneAuthelia: provider == "authelia",
		SQLitePath:         env("SQLITE_PATH", "/data/app.db"),
		SnapshotPath:       env("SNAPSHOT_PATH", "/data/snapshot/app.db"),
		EmailBackend:       env("EMAIL_BACKEND", "off"),
		SMTPHost:           env("SMTP_HOST", ""),
		SMTPUser:           env("SMTP_USER", ""),
		SMTPPass:           env("SMTP_PASS", ""),
		MembersURL:         env("GATEWAY_MEMBERS_URL", ""),
		MembersToken:       env("GATEWAY_MEMBERS_TOKEN", ""),
	}
	var errs []error
	c.ZoneUnset = env("TIME_ZONE", "") == ""
	zone, err := Zone(env("TIME_ZONE", "UTC"))
	if err != nil {
		errs = append(errs, err)
	}
	c.Zone = zone
	for _, k := range []string{"PUBLIC_URL", "AUTH_URL", "SMTP_HOST", "SMTP_USER", "SMTP_PASS", "EMAIL_FROM", "GATEWAY_MEMBERS_URL", "GATEWAY_MEMBERS_TOKEN"} {
		if strings.Contains(os.Getenv(k), placeholder) {
			errs = append(errs, fmt.Errorf("%s still holds the %s placeholder from .env.example", k, placeholder))
		}
	}
	u, err := url.Parse(c.PublicURL)
	local := err == nil && isLocalHost(u.Hostname())
	switch {
	case c.PublicURL == "" || err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "":
		errs = append(errs, errors.New("PUBLIC_URL must be the app's address alone, such as https://starter.example.org, with no path, query or credentials"))
	case u.Scheme != "https" && !(u.Scheme == "http" && local):
		errs = append(errs, errors.New("PUBLIC_URL must use https; plain http is allowed only for 127.0.0.1 or localhost while developing"))
	case strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), demoHost) && c.PublicURL != DemoURL:
		errs = append(errs, errors.New("set PUBLIC_URL to "+DemoURL+" for the shared demo"))
	case c.AuthURL == "":
		// The gateway lives at auth.<the server's domain>.
		host := u.Hostname()
		if i := strings.Index(host, "."); i > 0 {
			c.AuthURL = u.Scheme + "://auth." + host[i+1:]
		}
	}
	if c.PublicURL == DemoURL && os.Getenv("GATEWAY_ASSERTION") != "enforce" {
		errs = append(errs, errors.New("the shared demo requires GATEWAY_ASSERTION=enforce"))
	}
	if c.SignOutURL != "" && c.SignOutURL != c.PublicURL+"/_backbar/sign-out" {
		errs = append(errs, errors.New("SIGN_OUT_URL must be PUBLIC_URL followed by /_backbar/sign-out"))
	}
	switch {
	case provider != "" && !c.StandaloneAuthelia:
		errs = append(errs, errors.New("STANDALONE_PROVIDER must be empty or authelia"))
	case c.StandaloneAuthelia:
		if c.SignOutURL != "" {
			errs = append(errs, errors.New("STANDALONE_PROVIDER cannot be combined with SIGN_OUT_URL"))
		}
		switch strings.ToLower(env("GATEWAY_ASSERTION", "")) {
		case "warn", "enforce":
			errs = append(errs, errors.New("STANDALONE_PROVIDER cannot be combined with GATEWAY_ASSERTION set to warn or enforce"))
		}
	}
	switch c.EmailBackend {
	case "log":
		// The log back end prints whole messages, so on a server they would
		// reach the shipped logs.
		if !local {
			errs = append(errs, errors.New("EMAIL_BACKEND=log prints every message to the log and is allowed only while developing; use off or smtp"))
		}
	case "off":
	case "smtp":
		if c.SMTPHost == "" || c.SMTPUser == "" || c.SMTPPass == "" {
			errs = append(errs, errors.New("EMAIL_BACKEND=smtp needs SMTP_HOST, SMTP_USER and SMTP_PASS"))
		}
	default:
		errs = append(errs, fmt.Errorf("EMAIL_BACKEND must be off, log or smtp, not %q", c.EmailBackend))
	}
	if v := env("DEMO_RESET_EVERY", ""); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Hour || d > 7*24*time.Hour || d%time.Hour != 0 {
			errs = append(errs, errors.New("DEMO_RESET_EVERY must be a whole number of hours from 1h to 168h, such as 12h"))
		} else {
			c.DemoResetEvery = d
		}
	}
	if c.EmailBackend != "off" {
		a, err := mail.ParseAddress(env("EMAIL_FROM", ""))
		if err != nil {
			errs = append(errs, errors.New("EMAIL_FROM must be an address, such as Requests <starter@example.org>"))
		} else {
			c.EmailFrom = *a
		}
	}
	return c, errors.Join(errs...)
}

// Zone reads a time zone's name, such as Australia/Melbourne, from the
// zone database the kit embeds. scripts/init.sh checks the zone it is
// given with it too, through the -check-zone flag.
func Zone(name string) (*time.Location, error) {
	zone, err := wallclock.Zone(name)
	if err != nil {
		return nil, errors.New("TIME_ZONE must name a time zone, such as Australia/Melbourne or UTC")
	}
	return zone, nil
}

// Warnings are the settings the app logs at start-up because they were
// left to their defaults where the author should choose.
func (c Config) Warnings() []string {
	var w []string
	if c.ZoneUnset {
		w = append(w, ZoneUnsetWarning)
	}
	return w
}

// ZoneUnsetWarning is logged at start-up when TIME_ZONE is not set.
const ZoneUnsetWarning = "TIME_ZONE is not set, so the app shows and reads dates and times in UTC. The platform owner can set TIME_ZONE in the app's settings on the server, such as Australia/Melbourne."

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

// isLocalHost reports whether the app is running on the developer's machine.
func isLocalHost(h string) bool {
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}
