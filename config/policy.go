package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// PatcherNames are the keys of the patchers map in a policy file: the
// patcher names, plus codeowners for the CODEOWNERS pull request that
// add-api-collabs opens.
var PatcherNames = []string{
	"remove-admin-collabs",
	"standard-branch-ruleset",
	"release-tag-ruleset",
	"api-branch-ruleset",
	"add-api-collabs",
	"review-teams",
	"codeowners",
}

var teamPermissions = []string{"pull", "triage", "push", "maintain", "admin"}

// Policy is the policy file: which repositories gh-patcher patches and
// how. A repository is patched when at least one rule matches it and no
// exclude pattern does.
type Policy struct {
	Exclude  []string      `yaml:"exclude"`
	MinAge   time.Duration `yaml:"minAge"`
	Defaults Settings      `yaml:"defaults"`
	Repos    []Rule        `yaml:"repos"`

	exclude []matcher
	rules   []compiledRule
}

// Rule applies its settings to every repository that one of its match
// patterns selects.
type Rule struct {
	Match    []string `yaml:"match"`
	Settings `yaml:",inline"`
}

// Settings are the fields a rule may set. A field left out keeps the value
// from the built-in defaults, the defaults block and earlier rules; a list
// set to [] clears it.
type Settings struct {
	StatusChecks         *[]string       `yaml:"statusChecks"`
	DevModelStatusChecks *[]string       `yaml:"devModelStatusChecks"`
	ReviewTeams          *[]string       `yaml:"reviewTeams"`
	ReviewTeamPermission *string         `yaml:"reviewTeamPermission"`
	API                  *bool           `yaml:"api"`
	APITeams             *[]string       `yaml:"apiTeams"`
	Patchers             map[string]bool `yaml:"patchers"`
}

// RepoSettings are the settings resolved for one repository.
type RepoSettings struct {
	// Required checks of the standard ruleset.
	StatusChecks []string
	// Added to both branch rulesets when the repository has a dev branch.
	DevModelStatusChecks []string
	// Teams granted on the repository, so a code owner other than the
	// author can approve.
	ReviewTeams          []string
	ReviewTeamPermission string
	// API repositories get the API ruleset and the API teams.
	API      bool
	APITeams []string
	Patchers map[string]bool
}

// Enabled reports whether the named patcher runs on the repository.
func (s RepoSettings) Enabled(name string) bool {
	return s.Patchers[name]
}

type compiledRule struct {
	match    []matcher
	settings Settings
}

type matcher func(name string) bool

func builtInSettings() RepoSettings {
	patchers := make(map[string]bool, len(PatcherNames))
	for _, name := range PatcherNames {
		patchers[name] = true
	}
	return RepoSettings{
		StatusChecks:         []string{"check / Test"},
		DevModelStatusChecks: []string{"pr-checks / validate-pr"},
		ReviewTeamPermission: "push",
		Patchers:             patchers,
	}
}

// LoadPolicy reads and validates the policy file at path.
func LoadPolicy(path string) (*Policy, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path is the operator's CONFIG_FILE
	if err != nil {
		return nil, fmt.Errorf("read policy / %w", err)
	}
	p, err := ParsePolicy(data)
	if err != nil {
		return nil, fmt.Errorf("%s / %w", path, err)
	}
	return p, nil
}

// ParsePolicy decodes a policy and rejects unknown fields, unknown
// patchers, invalid patterns and invalid permissions.
func ParsePolicy(data []byte) (*Policy, error) {
	var p Policy
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode policy / %w", err)
	}

	var err error
	if p.exclude, err = compileAll(p.Exclude); err != nil {
		return nil, fmt.Errorf("exclude / %w", err)
	}
	if err := p.Defaults.validate(); err != nil {
		return nil, fmt.Errorf("defaults / %w", err)
	}
	for i, r := range p.Repos {
		if len(r.Match) == 0 {
			return nil, fmt.Errorf("repos[%d] / match is empty", i)
		}
		match, err := compileAll(r.Match)
		if err != nil {
			return nil, fmt.Errorf("repos[%d] / %w", i, err)
		}
		if err := r.validate(); err != nil {
			return nil, fmt.Errorf("repos[%d] / %w", i, err)
		}
		p.rules = append(p.rules, compiledRule{match: match, settings: r.Settings})
	}
	return &p, nil
}

// Resolve returns the settings of the named repository, and false when the
// policy does not select it.
func (p *Policy) Resolve(name string) (RepoSettings, bool) {
	for _, m := range p.exclude {
		if m(name) {
			return RepoSettings{}, false
		}
	}
	s := builtInSettings()
	s.apply(p.Defaults)
	selected := false
	for _, r := range p.rules {
		if slices.ContainsFunc(r.match, func(m matcher) bool { return m(name) }) {
			selected = true
			s.apply(r.settings)
		}
	}
	return s, selected
}

func (s *RepoSettings) apply(o Settings) {
	if o.StatusChecks != nil {
		s.StatusChecks = slices.Clone(*o.StatusChecks)
	}
	if o.DevModelStatusChecks != nil {
		s.DevModelStatusChecks = slices.Clone(*o.DevModelStatusChecks)
	}
	if o.ReviewTeams != nil {
		s.ReviewTeams = slices.Clone(*o.ReviewTeams)
	}
	if o.ReviewTeamPermission != nil {
		s.ReviewTeamPermission = *o.ReviewTeamPermission
	}
	if o.API != nil {
		s.API = *o.API
	}
	if o.APITeams != nil {
		s.APITeams = slices.Clone(*o.APITeams)
	}
	if len(o.Patchers) > 0 {
		s.Patchers = maps.Clone(s.Patchers)
		maps.Copy(s.Patchers, o.Patchers)
	}
}

func (o Settings) validate() error {
	for name := range o.Patchers {
		if !slices.Contains(PatcherNames, name) {
			return fmt.Errorf("unknown patcher %q (known: %s)", name, strings.Join(PatcherNames, ", "))
		}
	}
	if o.ReviewTeamPermission != nil && !slices.Contains(teamPermissions, *o.ReviewTeamPermission) {
		return fmt.Errorf("reviewTeamPermission %q is not one of %s", *o.ReviewTeamPermission, strings.Join(teamPermissions, ", "))
	}
	return nil
}

func compileAll(patterns []string) ([]matcher, error) {
	out := make([]matcher, 0, len(patterns))
	for _, pattern := range patterns {
		m, err := compile(pattern)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// compile turns a pattern into a matcher: "re:<regexp>" is a regular
// expression that must match the whole name; anything else is a glob
// (path.Match: *, ?, [a-z]), which is an exact name when it has no
// wildcard.
func compile(pattern string) (matcher, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, errors.New("empty pattern")
	}
	if expr, ok := strings.CutPrefix(pattern, "re:"); ok {
		rx, err := regexp.Compile(`^(?:` + expr + `)$`)
		if err != nil {
			return nil, fmt.Errorf("pattern %q / %w", pattern, err)
		}
		return rx.MatchString, nil
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, fmt.Errorf("pattern %q / %w", pattern, err)
	}
	return func(name string) bool {
		ok, _ := path.Match(pattern, name)
		return ok
	}, nil
}
