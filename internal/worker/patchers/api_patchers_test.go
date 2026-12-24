package patchers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

// apiGH records the API patchers' calls and fails the ones it is told to.
type apiGH struct {
	repo.GithubClient
	failRuleset, failTeam, failOwners, failRemove bool

	rulesets []*github.Ruleset
	teams    []string
	owners   map[string][]string
	removed  int
}

func (f *apiGH) SetRepoRuleset(_ context.Context, _, _ string, r *github.Ruleset) error {
	if f.failRuleset {
		return errAPI
	}
	f.rulesets = append(f.rulesets, r)
	return nil
}

func (f *apiGH) AddCollabTeam(_ context.Context, _, _, team, permission string) error {
	if f.failTeam {
		return errAPI
	}
	f.teams = append(f.teams, team+":"+permission)
	return nil
}

func (f *apiGH) PatchCodeowners(_ context.Context, _, _, branch string, owners map[string][]string) error {
	if f.failOwners {
		return errAPI
	}
	if branch != "main" {
		return errors.New("codeowners must go to main")
	}
	f.owners = owners
	return nil
}

func (f *apiGH) RemoveAdminCollabs(context.Context, string, string) error {
	if f.failRemove {
		return errAPI
	}
	f.removed++
	return nil
}

func apiRepo(name string) *github.Repository {
	return &github.Repository{Name: util.Ptr(name), Owner: &github.User{Login: util.Ptr("org")}}
}

func apiConfig() *config.Config {
	conf := &config.Config{}
	conf.Github.Org = "org"
	return conf
}

// apiSettings are the settings of an API repository with every patcher on.
func apiSettings() config.RepoSettings {
	s := settings(nil)
	s.API = true
	s.APITeams = []string{"team-a", "team-b"}
	return s
}

func TestApiBranchRulesetRequiresThreeApprovals(t *testing.T) {
	r := getApiBranchRuleset()
	if r.Name != ApiBranchRuleset {
		t.Errorf("name = %q, want %q", r.Name, ApiBranchRuleset)
	}
	if inc := r.Conditions.RefName.Include; !slices.Equal(inc, []string{"refs/heads/main"}) {
		t.Errorf("include = %v, want [refs/heads/main]", inc)
	}
	var p struct {
		Approvals int `json:"required_approving_review_count"`
	}
	if err := json.Unmarshal(*r.Rules[0].Parameters, &p); err != nil {
		t.Fatal(err)
	}
	if r.Rules[0].Type != "pull_request" || p.Approvals != 3 {
		t.Errorf("rule = %s with %d approvals, want pull_request with 3", r.Rules[0].Type, p.Approvals)
	}
}

func TestApiBranchRulesetPatch(t *testing.T) {
	tests := []struct {
		name    string
		api     bool
		gh      *apiGH
		want    int
		wantErr bool
	}{
		{name: "api repository", api: true, gh: &apiGH{}, want: 1},
		{name: "other repository", gh: &apiGH{}},
		{name: "api failure", api: true, gh: &apiGH{failRuleset: true}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apiSettings()
			s.API = tt.api
			err := NewApiBranchRulesetPatcher(tt.gh).Patch(context.Background(), apiRepo("api-orders"), s)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if len(tt.gh.rulesets) != tt.want {
				t.Errorf("rulesets = %d, want %d", len(tt.gh.rulesets), tt.want)
			}
		})
	}
}

func TestAddApiCollabsPatch(t *testing.T) {
	bothTeams := []string{"team-a:push", "team-b:push"}
	codeowners := map[string][]string{"*": {"@org/team-a", "@org/team-b"}}
	tests := []struct {
		name       string
		mutate     func(*config.RepoSettings)
		gh         *apiGH
		wantTeams  []string
		wantOwners map[string][]string
		wantErr    bool
	}{
		{name: "api repository", gh: &apiGH{}, wantTeams: bothTeams, wantOwners: codeowners},
		{name: "other repository", mutate: func(s *config.RepoSettings) { s.API = false }, gh: &apiGH{}},
		{name: "codeowners disabled", mutate: func(s *config.RepoSettings) { s.Patchers["codeowners"] = false }, gh: &apiGH{}, wantTeams: bothTeams},
		{name: "team fails", gh: &apiGH{failTeam: true}, wantErr: true},
		{name: "codeowners fails", gh: &apiGH{failOwners: true}, wantTeams: bothTeams, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apiSettings()
			if tt.mutate != nil {
				tt.mutate(&s)
			}
			err := NewAddApiCollabsPatcher(apiConfig(), tt.gh).Patch(context.Background(), apiRepo("api-orders"), s)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, errAPI) {
				t.Errorf("err = %v, want it to wrap %v", err, errAPI)
			}
			if !slices.Equal(tt.gh.teams, tt.wantTeams) {
				t.Errorf("teams = %v, want %v", tt.gh.teams, tt.wantTeams)
			}
			if !slices.Equal(tt.gh.owners["*"], tt.wantOwners["*"]) {
				t.Errorf("codeowners = %v, want %v", tt.gh.owners, tt.wantOwners)
			}
		})
	}
}

func TestRemoveAdminCollabsPatch(t *testing.T) {
	tests := []struct {
		name    string
		gh      *apiGH
		want    int
		wantErr bool
	}{
		{name: "removes", gh: &apiGH{}, want: 1},
		{name: "api failure", gh: &apiGH{failRemove: true}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewRemoveAdminCollabsPatcher(tt.gh).Patch(context.Background(), apiRepo("svc"), settings(nil))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.gh.removed != tt.want {
				t.Errorf("removed = %d, want %d", tt.gh.removed, tt.want)
			}
		})
	}
}
