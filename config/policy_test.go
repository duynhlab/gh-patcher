package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, doc string) *Policy {
	t.Helper()
	p, err := ParsePolicy([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePolicy: %v", err)
	}
	return p
}

func resolve(t *testing.T, p *Policy, name string) RepoSettings {
	t.Helper()
	s, ok := p.Resolve(name)
	if !ok {
		t.Fatalf("%s: not selected", name)
	}
	return s
}

func TestMatchExactGlobAndRegex(t *testing.T) {
	p := parse(t, `
repos:
  - match: ["pkg", "*-service", "re:^api-(v1|v2)$"]
`)
	for _, name := range []string{"pkg", "user-service", "api-v1", "api-v2"} {
		if _, ok := p.Resolve(name); !ok {
			t.Errorf("%s: want selected", name)
		}
	}
	for _, name := range []string{"pkg2", "my-pkg", "service", "user-service-old", "api-v3", "xapi-v1"} {
		if _, ok := p.Resolve(name); ok {
			t.Errorf("%s: want not selected", name)
		}
	}
}

func TestUnmatchedAndExcludedReposAreSkipped(t *testing.T) {
	p := parse(t, `
exclude: ["*-sandbox", "re:^tmp-.*"]
repos:
  - match: ["*"]
`)
	for _, name := range []string{"user-sandbox", "tmp-x"} {
		if _, ok := p.Resolve(name); ok {
			t.Errorf("%s: excluded repository was selected", name)
		}
	}
	if _, ok := p.Resolve("homelab"); !ok {
		t.Error("homelab: want selected")
	}
	empty := parse(t, `repos: []`)
	if _, ok := empty.Resolve("homelab"); ok {
		t.Error("no rule matches, the repository must be skipped")
	}
}

func TestBuiltInDefaults(t *testing.T) {
	s := resolve(t, parse(t, `repos: [{match: ["*"]}]`), "x")
	if !slices.Equal(s.StatusChecks, []string{"check / Test"}) {
		t.Errorf("StatusChecks = %v", s.StatusChecks)
	}
	if !slices.Equal(s.DevModelStatusChecks, []string{"pr-checks / validate-pr"}) {
		t.Errorf("DevModelStatusChecks = %v", s.DevModelStatusChecks)
	}
	if s.ReviewTeamPermission != "push" || s.API || len(s.ReviewTeams) != 0 || len(s.APITeams) != 0 {
		t.Errorf("unexpected defaults: %+v", s)
	}
	for _, name := range PatcherNames {
		if !s.Enabled(name) {
			t.Errorf("%s: want enabled by default", name)
		}
	}
}

// defaults apply first, then every matching rule in file order; a later
// rule replaces the fields it sets and keeps the others.
func TestRulesOverrideInOrder(t *testing.T) {
	p := parse(t, `
defaults:
  statusChecks: ["check / Test"]
  reviewTeams: ["platform-team"]
repos:
  - match: ["*-service"]
    devModelStatusChecks: ["pr-checks / validate-pr", "gitleaks / Gitleaks Scan"]
  - match: ["payment-service"]
    statusChecks: ["check / Test", "check / Integration Test"]
    reviewTeams: []
    patchers:
      remove-admin-collabs: false
`)
	pay := resolve(t, p, "payment-service")
	if !slices.Equal(pay.StatusChecks, []string{"check / Test", "check / Integration Test"}) {
		t.Errorf("payment StatusChecks = %v", pay.StatusChecks)
	}
	if !slices.Equal(pay.DevModelStatusChecks, []string{"pr-checks / validate-pr", "gitleaks / Gitleaks Scan"}) {
		t.Errorf("payment DevModelStatusChecks = %v", pay.DevModelStatusChecks)
	}
	if len(pay.ReviewTeams) != 0 {
		t.Errorf("an empty list must clear the review teams, got %v", pay.ReviewTeams)
	}
	if pay.Enabled("remove-admin-collabs") || !pay.Enabled("review-teams") {
		t.Errorf("patchers = %v", pay.Patchers)
	}

	user := resolve(t, p, "user-service")
	if !slices.Equal(user.StatusChecks, []string{"check / Test"}) || !slices.Equal(user.ReviewTeams, []string{"platform-team"}) {
		t.Errorf("user settings = %+v", user)
	}
	if !user.Enabled("remove-admin-collabs") {
		t.Error("a rule for another repository must not change user-service")
	}
}

func TestAPIRepos(t *testing.T) {
	p := parse(t, `
repos:
  - match: ["re:^api-.*$"]
    api: true
    apiTeams: ["team-a"]
`)
	s := resolve(t, p, "api-orders")
	if !s.API || !slices.Equal(s.APITeams, []string{"team-a"}) {
		t.Errorf("api settings = %+v", s)
	}
}

func TestMinAge(t *testing.T) {
	p := parse(t, "minAge: 72h\nrepos: [{match: [\"*\"]}]\n")
	if p.MinAge != 72*time.Hour {
		t.Errorf("MinAge = %s", p.MinAge)
	}
}

func TestInvalidPolicies(t *testing.T) {
	tests := map[string]struct{ doc, want string }{
		"unknown field":   {"repos: [{match: [\"*\"], statusCheck: [x]}]", "statusCheck"},
		"unknown patcher": {"defaults: {patchers: {review-team: false}}", "review-team"},
		"bad regex":       {"repos: [{match: [\"re:(\"]}]", "re:("},
		"bad glob":        {"repos: [{match: [\"[\"]}]", "["},
		"empty match":     {"repos: [{apiTeams: [a]}]", "match"},
		"empty pattern":   {"exclude: [\"\"]", "empty"},
		"bad permission":  {"defaults: {reviewTeamPermission: owner}", "owner"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ParsePolicy([]byte(tt.doc))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestLoadPolicyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gh-patcher.yaml")
	if err := os.WriteFile(path, []byte(`repos: [{match: ["pkg"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Resolve("pkg"); !ok {
		t.Error("pkg: want selected")
	}
	if _, err := LoadPolicy(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Error("a missing file must fail")
	}
}

// The example and the repository's own policy must stay loadable.
func TestShippedPolicies(t *testing.T) {
	for _, path := range []string{"../examples/gh-patcher.yaml", "../gh-patcher.yaml"} {
		if _, err := LoadPolicy(path); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestLoadReadsEnvAndPolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.yaml")
	if err := os.WriteFile(path, []byte(`repos: [{match: ["pkg"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_TOKEN", "test")
	t.Setenv("CONFIG_FILE", path)
	conf, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !conf.DryRun || conf.Policy == nil {
		t.Fatalf("conf = %+v", conf)
	}
	t.Setenv("CONFIG_FILE", filepath.Join(t.TempDir(), "missing.yaml"))
	if _, err := Load(); err == nil {
		t.Error("a missing policy file must fail Load")
	}
}

// The app logs the config at debug level; the token must never be in it.
func TestConfigNeverPrintsTheToken(t *testing.T) {
	var conf Config
	conf.Github.Token = "ghp_secret_value"
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(format, conf); strings.Contains(out, "ghp_secret_value") {
			t.Errorf("%s prints the token: %s", format, out)
		}
	}
	if conf.Github.Token.Value() != "ghp_secret_value" {
		t.Error("Value must return the token")
	}
}
