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
		name    string
		gh      *failingGH
		wantErr bool
		want    []string
	}{
		{name: "applies the tag ruleset", gh: &failingGH{}, want: []string{ReleaseTagRuleset}},
		{name: "api failure", gh: &failingGH{rulesetErr: errAPI}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewReleaseTagRulesetPatcher(tt.gh).Patch(context.Background(), testRepo(), settings(t))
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
		name    string
		gh      *failingGH
		wantErr error
	}{
		{name: "dev lookup fails", gh: &failingGH{branchErr: errAPI}, wantErr: errAPI},
		{name: "ruleset write fails", gh: &failingGH{rulesetErr: errAPI}, wantErr: errAPI},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewStandardBranchRulesetPatcher(tt.gh).Patch(context.Background(), testRepo(), settings(t))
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
	s := settings(t, "    reviewTeams: [\"\", platform-team]\n")

	ok := &failingGH{}
	if err := NewReviewTeamsPatcher(ok).Patch(context.Background(), testRepo(), s); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ok.teams, []string{"platform-team"}) {
		t.Errorf("teams = %v, want [platform-team]", ok.teams)
	}

	failed := &failingGH{teamErr: errAPI}
	if err := NewReviewTeamsPatcher(failed).Patch(context.Background(), testRepo(), s); !errors.Is(err, errAPI) {
		t.Errorf("err = %v, want %v", err, errAPI)
	}
}

// The worker logs a failure by patcher name and a policy turns a patcher
// off by it, so each name must be unique and known to the policy.
func TestPatcherNamesAreUniqueAndKnown(t *testing.T) {
	all := []Patcher{
		NewRemoveAdminCollabsPatcher(nil),
		NewStandardBranchRulesetPatcher(nil),
		NewReleaseTagRulesetPatcher(nil),
		NewApiBranchRulesetPatcher(nil),
		NewAddApiCollabsPatcher(&config.Config{}, nil),
		NewReviewTeamsPatcher(nil),
	}
	seen := map[string]bool{}
	for _, p := range all {
		if p.Name() == "" || seen[p.Name()] {
			t.Errorf("patcher name %q is empty or repeated", p.Name())
		}
		if !slices.Contains(config.PatcherNames, p.Name()) {
			t.Errorf("patcher %q is not in config.PatcherNames", p.Name())
		}
		seen[p.Name()] = true
	}
}
