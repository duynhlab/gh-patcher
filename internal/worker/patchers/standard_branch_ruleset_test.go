package patchers

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

type fakeGH struct {
	repo.GithubClient
	hasDev bool
	set    map[string]*github.Ruleset
}

func (f *fakeGH) HasBranch(_ context.Context, _, _, branch string) (bool, error) {
	return branch == "dev" && f.hasDev, nil
}

func (f *fakeGH) SetRepoRuleset(_ context.Context, _, _ string, r *github.Ruleset) error {
	f.set[r.Name] = r
	return nil
}

func strictOf(t *testing.T, r *github.Ruleset) bool {
	t.Helper()
	for _, rule := range r.Rules {
		if rule.Type != "required_status_checks" {
			continue
		}
		var p struct {
			Strict bool `json:"strict_required_status_checks_policy"`
		}
		if err := json.Unmarshal(*rule.Parameters, &p); err != nil {
			t.Fatal(err)
		}
		return p.Strict
	}
	t.Fatalf("%s has no required_status_checks rule", r.Name)
	return false
}

func patch(t *testing.T, hasDev bool) map[string]*github.Ruleset {
	t.Helper()
	conf := &config.Config{}
	conf.PatchStandardRuleset.StatusCheckContexts = []string{"check / Test"}
	f := &fakeGH{hasDev: hasDev, set: map[string]*github.Ruleset{}}
	repoObj := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	if err := NewStandardBranchRulesetPatcher(conf, f).Patch(context.Background(), repoObj); err != nil {
		t.Fatal(err)
	}
	return f.set
}

// Without dev, main is the trunk: one strict ruleset covers it.
func TestStandardRulesetTrunkRepo(t *testing.T) {
	set := patch(t, false)
	if _, ok := set[MainBranchRuleset]; ok {
		t.Fatal("trunk repo must not get the loose main ruleset")
	}
	std := set[StandardBranchRuleset]
	if !slices.Contains(std.Conditions.RefName.Include, "refs/heads/main") {
		t.Errorf("include = %v, want main", std.Conditions.RefName.Include)
	}
	if !strictOf(t, std) {
		t.Error("trunk main must be strict")
	}
}

// With dev (ADR-091), dev stays strict and main is loose. main must be
// excluded from the strict ruleset: rulesets stack and the strictest wins.
func TestStandardRulesetDevMainRepo(t *testing.T) {
	set := patch(t, true)
	std, main := set[StandardBranchRuleset], set[MainBranchRuleset]
	if std == nil || main == nil {
		t.Fatalf("want both rulesets, got %v", set)
	}
	if !strictOf(t, std) {
		t.Error("dev must stay strict")
	}
	if slices.Contains(std.Conditions.RefName.Include, "refs/heads/main") ||
		!slices.Contains(std.Conditions.RefName.Exclude, "refs/heads/main") {
		t.Errorf("standard ruleset must exclude main: %+v", std.Conditions.RefName)
	}
	if strictOf(t, main) {
		t.Error("main must not be strict in the dev/main model")
	}
	if got := main.Conditions.RefName.Include; !slices.Equal(got, []string{"refs/heads/main"}) {
		t.Errorf("main ruleset include = %v", got)
	}
	for _, r := range []*github.Ruleset{std, main} {
		var types []string
		for _, rule := range r.Rules {
			types = append(types, rule.Type)
		}
		for _, want := range []string{"non_fast_forward", "deletion", "pull_request"} {
			if !slices.Contains(types, want) {
				t.Errorf("%s misses %s", r.Name, want)
			}
		}
	}
}

func ruleParams(t *testing.T, r *github.Ruleset, typ string) map[string]any {
	t.Helper()
	for _, rule := range r.Rules {
		if rule.Type != typ {
			continue
		}
		var p map[string]any
		if err := json.Unmarshal(*rule.Parameters, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Fatalf("%s has no %s rule", r.Name, typ)
	return nil
}

func contextsOf(t *testing.T, r *github.Ruleset) []string {
	t.Helper()
	checks, ok := ruleParams(t, r, "required_status_checks")["required_status_checks"].([]any)
	if !ok {
		t.Fatalf("%s: required_status_checks is not a list", r.Name)
	}
	var out []string
	for _, c := range checks {
		check, ok := c.(map[string]any)
		if !ok {
			t.Fatalf("%s: status check %v is not an object", r.Name, c)
		}
		name, ok := check["context"].(string)
		if !ok {
			t.Fatalf("%s: status check %v has no context", r.Name, c)
		}
		out = append(out, name)
	}
	return out
}

func patchWith(t *testing.T, hasDev bool, devModel []string) map[string]*github.Ruleset {
	t.Helper()
	conf := &config.Config{}
	conf.PatchStandardRuleset.StatusCheckContexts = []string{"check / Test"}
	conf.PatchStandardRuleset.DevModelStatusCheckContexts = devModel
	f := &fakeGH{hasDev: hasDev, set: map[string]*github.Ruleset{}}
	repoObj := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	if err := NewStandardBranchRulesetPatcher(conf, f).Patch(context.Background(), repoObj); err != nil {
		t.Fatal(err)
	}
	return f.set
}

// In the dev/main model the pr-checks rules must block a merge, so their
// check is required on dev and main; a trunk repo (pkg) does not run it.
func TestDevModelRequiredChecks(t *testing.T) {
	devModel := []string{"pr-checks / validate-pr", "gitleaks / Gitleaks Scan"}
	want := []string{"check / Test", "pr-checks / validate-pr", "gitleaks / Gitleaks Scan"}
	set := patchWith(t, true, devModel)
	for _, name := range []string{StandardBranchRuleset, MainBranchRuleset} {
		if got := contextsOf(t, set[name]); !slices.Equal(got, want) {
			t.Errorf("%s contexts = %v, want %v", name, got, want)
		}
	}
	trunk := patchWith(t, false, devModel)
	if got := contextsOf(t, trunk[StandardBranchRuleset]); !slices.Equal(got, []string{"check / Test"}) {
		t.Errorf("trunk contexts = %v, want only check / Test", got)
	}
}

// main takes merge commits only; dev keeps the repository's merge methods.
func TestMainAllowsOnlyMergeCommits(t *testing.T) {
	set := patchWith(t, true, nil)
	got := ruleParams(t, set[MainBranchRuleset], "pull_request")["allowed_merge_methods"]
	if !slices.Equal(toStrings(got), []string{"merge"}) {
		t.Errorf("main allowed_merge_methods = %v, want [merge]", got)
	}
	if _, ok := ruleParams(t, set[StandardBranchRuleset], "pull_request")["allowed_merge_methods"]; ok {
		t.Error("dev must not restrict merge methods")
	}
}

func toStrings(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
}
