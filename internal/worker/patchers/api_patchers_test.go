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
	conf.Repo.ApiPattern = "api-.*"
	conf.AddApiCollabs.Teams = []string{"team-a", "team-b"}
	return conf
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
		repo    string
		mutate  func(*config.Config)
		gh      *apiGH
		want    int
		wantErr bool
	}{
		{name: "api repository", repo: "api-orders", gh: &apiGH{}, want: 1},
		{name: "other repository", repo: "orders", gh: &apiGH{}},
		{name: "all rulesets disabled", repo: "api-orders", mutate: func(c *config.Config) { c.PatchRulesetDisabled = true }, gh: &apiGH{}},
		{name: "api ruleset disabled", repo: "api-orders", mutate: func(c *config.Config) { c.PatchApiRuleset.Disabled = true }, gh: &apiGH{}},
		{name: "api failure", repo: "api-orders", gh: &apiGH{failRuleset: true}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := apiConfig()
			if tt.mutate != nil {
				tt.mutate(conf)
			}
			p, err := NewApiBranchRulesetPatcher(conf, tt.gh)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Patch(context.Background(), apiRepo(tt.repo)); (err != nil) != tt.wantErr {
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
		repo       string
		mutate     func(*config.Config)
		gh         *apiGH
		wantTeams  []string
		wantOwners map[string][]string
		wantErr    bool
	}{
		{name: "api repository", repo: "api-orders", gh: &apiGH{}, wantTeams: bothTeams, wantOwners: codeowners},
		{name: "other repository", repo: "orders", gh: &apiGH{}},
		{name: "patcher disabled", repo: "api-orders", mutate: func(c *config.Config) { c.AddApiCollabs.Disabled = true }, gh: &apiGH{}},
		{name: "collaborators disabled", repo: "api-orders", mutate: func(c *config.Config) { c.PatchCollabsDisabled = true }, gh: &apiGH{}, wantOwners: codeowners},
		{name: "codeowners disabled", repo: "api-orders", mutate: func(c *config.Config) { c.PatchCodeownersDisabled = true }, gh: &apiGH{}, wantTeams: bothTeams},
		{name: "team fails", repo: "api-orders", gh: &apiGH{failTeam: true}, wantErr: true},
		{name: "codeowners fails", repo: "api-orders", gh: &apiGH{failOwners: true}, wantTeams: bothTeams, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := apiConfig()
			if tt.mutate != nil {
				tt.mutate(conf)
			}
			p, err := NewAddApiCollabsPatcher(conf, tt.gh)
			if err != nil {
				t.Fatal(err)
			}
			err = p.Patch(context.Background(), apiRepo(tt.repo))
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

func TestApiPatchersRejectBadPattern(t *testing.T) {
	conf := apiConfig()
	conf.Repo.ApiPattern = "("
	if _, err := NewApiBranchRulesetPatcher(conf, nil); err == nil {
		t.Error("api ruleset patcher accepted a bad pattern")
	}
	if _, err := NewAddApiCollabsPatcher(conf, nil); err == nil {
		t.Error("api collabs patcher accepted a bad pattern")
	}
}

func TestRemoveAdminCollabsPatch(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*config.Config)
		gh      *apiGH
		want    int
		wantErr bool
	}{
		{name: "removes", gh: &apiGH{}, want: 1},
		{name: "collaborators disabled", mutate: func(c *config.Config) { c.PatchCollabsDisabled = true }, gh: &apiGH{}},
		{name: "patcher disabled", mutate: func(c *config.Config) { c.RemoveAdminCollabs.Disabled = true }, gh: &apiGH{}},
		{name: "api failure", gh: &apiGH{failRemove: true}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := apiConfig()
			if tt.mutate != nil {
				tt.mutate(conf)
			}
			err := NewRemoveAdminCollabsPatcher(conf, tt.gh).Patch(context.Background(), apiRepo("svc"))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.gh.removed != tt.want {
				t.Errorf("removed = %d, want %d", tt.gh.removed, tt.want)
			}
		})
	}
}
