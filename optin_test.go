package app

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The kit's demonstration capabilities (teams, the coordinator's
// internal listener, email to a captured inbox, noticeboard events and being
// shown inside the Front desk) are each off until an app opts in. These
// tests hold the template to that: an app made from it that uses none of
// them starts, deploys and renders exactly as one made before they existed.
//
// An app that opts in to a capability removes its settings from offByDefault
// below, and its app.yaml keys from TestAppYAMLDeclaresNoCapability, in the
// same change as the recipe's other steps (docs/RECIPES.md).

// offByDefault are the settings the capabilities read. The server bundle's
// .env.example names each one, commented out, so that the platform owner can
// see it exists, and nothing sets any of them by default.

const (
	envExample  = "deploy/apps/requests/.env.example"
	composeFile = "deploy/apps/requests/docker-compose.yml"
	caddyFile   = "deploy/apps/requests/requests.caddy"
)

// TestComposePublishesNothing checks that the app's compose file publishes
// no port, joins no network of its own and sets no capability setting. Caddy
// reaches the app on the proxy network the server generates, and the server
// adds the internal networks the coordinator, the captured inbox and the
// noticeboard need; the internal listener is never published.
func TestComposePublishesNothing(t *testing.T) {
	b, err := os.ReadFile(composeFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
		Networks any                       `yaml:"networks"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Services) == 0 {
		t.Fatalf("%s declares no services", composeFile)
	}
	if doc.Networks != nil {
		t.Errorf("%s declares networks; the server generates every network the app joins", composeFile)
	}
	capabilityNames := []string{"GATEWAY_SENDS_TEAM", "GATEWAY_SENDS_TENANT", "KIT_TEAM_TOKEN", "KIT_TENANT_TOKEN", "KIT_INTERNAL_ADDR",
		"MAIL_TRANSPORT", "MAIL_CAPTURE_ADDR", "MAIL_CAPTURE_DOMAIN", "EVENTS_URL", "EVENTS_TOKEN", "FRAME_ANCESTOR", "BUILT_URL"}
	for name, svc := range doc.Services {
		for _, key := range []string{"ports", "networks", "network_mode", "extra_hosts"} {
			if _, ok := svc[key]; ok {
				t.Errorf("%s: service %s sets %s; the server decides how the app is reached", composeFile, name, key)
			}
		}
		for _, k := range environmentNames(svc["environment"]) {
			for _, off := range capabilityNames {
				if k == off {
					t.Errorf("%s: service %s sets %s in environment; capability settings belong in .env", composeFile, name, k)
				}
			}
		}
		if files := envFiles(svc["env_file"]); len(files) != 1 || files[0] != "./.env" {
			t.Errorf("%s: service %s reads settings from %v; it reads ./.env only, which the deploy writes", composeFile, name, files)
		}
	}
	// The same names must not reach the file in any other form, such as a
	// command line or a label.
	for _, off := range capabilityNames {
		if regexp.MustCompile(`(?m)^[^#]*\b` + off + `\b`).Match(b) {
			t.Errorf("%s names %s outside a comment", composeFile, off)
		}
	}
}

// environmentNames lists the names a service's environment sets, in either
// of compose's forms: a map, or a list of NAME=value.
func environmentNames(v any) []string {
	var out []string
	switch e := v.(type) {
	case map[string]any:
		for k := range e {
			out = append(out, k)
		}
	case []any:
		for _, item := range e {
			if s, ok := item.(string); ok {
				name, _, _ := strings.Cut(s, "=")
				out = append(out, strings.TrimSpace(name))
			}
		}
	}
	return out
}

// envFiles lists the paths a service's env_file names, in any of compose's
// forms: a string, a list of strings, or a list of {path, required}.
func envFiles(v any) []string {
	var out []string
	switch e := v.(type) {
	case string:
		out = append(out, e)
	case []any:
		for _, item := range e {
			switch f := item.(type) {
			case string:
				out = append(out, f)
			case map[string]any:
				if p, ok := f["path"].(string); ok {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func TestRequestsDeclaresWorkspaceFiles(t *testing.T) {
	m, err := Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if !m.TeamFiles() {
		t.Error("Requests must use separate files for visitor workspaces")
	}
	for _, r := range m.Records {
		if r.Team != "" || r.Baseline || r.AppScope() {
			t.Errorf("record %s must be written in its own workspace file", r.Table)
		}
	}
}

// TestCaddyReachesNoInternalPath checks that the generated Caddy snippet
// names neither the coordinator's paths nor its listener, so the internal
// listener stays off the proxy.
func TestCaddyReachesNoInternalPath(t *testing.T) {
	b, err := os.ReadFile(caddyFile)
	if os.IsNotExist(err) {
		t.Skip("the app has no website, so it has no snippet")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"/_kit", ":8081"} {
		if strings.Contains(string(b), s) {
			t.Errorf("%s names %s; the coordinator's listener is reached only on the server's internal network", caddyFile, s)
		}
	}
}
