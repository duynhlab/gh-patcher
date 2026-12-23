package patchers

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

var errAPI = errors.New("api failure")

// failingGH fails the calls named by its fields and records the rest.
type failingGH struct {
	repo.GithubClient
	branchErr  error
	rulesetErr error
	teamErr    error
	rulesets   []string
	teams      []string
}

func (f *failingGH) HasBranch(context.Context, string, string, string) (bool, error) {
	return false, f.branchErr
}

func (f *failingGH) SetRepoRuleset(_ context.Context, _, _ string, r *github.Ruleset) error {
	if f.rulesetErr != nil {
		return f.rulesetErr
	}
	f.rulesets = append(f.rulesets, r.Name)
	return nil
}

func (f *failingGH) AddCollabTeam(_ context.Context, _, _, team, _ string) error {
	if f.teamErr != nil {
		return f.teamErr
	}
	f.teams = append(f.teams, team)
	return nil
}

func testRepo() *github.Repository {
	return &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
}

func TestReleaseTagRulesetPatch(t *testing.T) {
	tests := []struct {
		name     string
		disabled bool
		gh       *failingGH
		wantErr  bool
		want     []string
	}{
		{name: "applies the tag ruleset", gh: &failingGH{}, want: []string{ReleaseTagRuleset}},
		{name: "rulesets disabled", disabled: true, gh: &failingGH{}},
		{name: "api failure", gh: &failingGH{rulesetErr: errAPI}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := &config.Config{PatchRulesetDisabled: tt.disabled}
			err := NewReleaseTagRulesetPatcher(conf, tt.gh).Patch(context.Background(), testRepo())
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(tt.gh.rulesets, tt.want) {
				t.Errorf("rulesets = %v, want %v", tt.gh.rulesets, tt.want)
			}
		})
	}
}

func TestStandardBranchRulesetErrors(t *testing.T) {
	tests := []struct {
		name     string
		disabled bool
		gh       *failingGH
		wantErr  error
	}{
		{name: "rulesets disabled", disabled: true, gh: &failingGH{branchErr: errAPI}},
		{name: "dev lookup fails", gh: &failingGH{branchErr: errAPI}, wantErr: errAPI},
		{name: "ruleset write fails", gh: &failingGH{rulesetErr: errAPI}, wantErr: errAPI},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := &config.Config{PatchRulesetDisabled: tt.disabled}
			err := NewStandardBranchRulesetPatcher(conf, tt.gh).Patch(context.Background(), testRepo())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(tt.gh.rulesets) != 0 {
				t.Errorf("rulesets = %v, want none", tt.gh.rulesets)
			}
		})
	}
}

func TestReviewTeamsSkipsBlankAndStopsOnError(t *testing.T) {
	conf := &config.Config{}
	conf.ReviewTeams.Teams = []string{"", "platform-team"}

	ok := &failingGH{}
	if err := NewReviewTeamsPatcher(conf, ok).Patch(context.Background(), testRepo()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ok.teams, []string{"platform-team"}) {
		t.Errorf("teams = %v, want [platform-team]", ok.teams)
	}

	failed := &failingGH{teamErr: errAPI}
	if err := NewReviewTeamsPatcher(conf, failed).Patch(context.Background(), testRepo()); !errors.Is(err, errAPI) {
		t.Errorf("err = %v, want %v", err, errAPI)
	}
}

// The worker logs a failure by patcher name, so each name must be unique.
func TestPatcherNamesAreUnique(t *testing.T) {
	conf := &config.Config{}
	conf.Repo.ApiPattern = ".*"
	apiRuleset, err := NewApiBranchRulesetPatcher(conf, nil)
	if err != nil {
		t.Fatal(err)
	}
	apiCollabs, err := NewAddApiCollabsPatcher(conf, nil)
	if err != nil {
		t.Fatal(err)
	}
	all := []Patcher{
		NewRemoveAdminCollabsPatcher(conf, nil),
		NewStandardBranchRulesetPatcher(conf, nil),
		NewReleaseTagRulesetPatcher(conf, nil),
		apiRuleset,
		apiCollabs,
		NewReviewTeamsPatcher(conf, nil),
	}
	seen := map[string]bool{}
	for _, p := range all {
		if p.Name() == "" || seen[p.Name()] {
			t.Errorf("patcher name %q is empty or repeated", p.Name())
		}
		seen[p.Name()] = true
	}
}
