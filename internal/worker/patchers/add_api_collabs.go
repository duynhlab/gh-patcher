package patchers

import (
	"context"
	"fmt"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/google/go-github/v56/github"
)

// AddApiCollabsPatcher grants the API teams on an API repository and opens
// a CODEOWNERS pull request that names them.
type AddApiCollabsPatcher struct {
	conf *config.Config
	gh   repo.GithubClient
}

func NewAddApiCollabsPatcher(conf *config.Config, gh repo.GithubClient) *AddApiCollabsPatcher {
	return &AddApiCollabsPatcher{conf: conf, gh: gh}
}

func (p *AddApiCollabsPatcher) Name() string {
	return "add-api-collabs"
}

func (p *AddApiCollabsPatcher) Patch(ctx context.Context, repo *github.Repository, s config.RepoSettings) error {
	if !s.API {
		return nil
	}
	for _, team := range s.APITeams {
		if err := p.gh.AddCollabTeam(ctx, repo.GetOwner().GetLogin(), repo.GetName(), team, "push"); err != nil {
			return fmt.Errorf("add team %s / %w", team, err)
		}
	}
	if !s.Enabled("codeowners") {
		return nil
	}
	codeowners := make([]string, len(s.APITeams))
	for i, team := range s.APITeams {
		codeowners[i] = fmt.Sprintf("@%s/%s", p.conf.Github.Org, team)
	}
	err := p.gh.PatchCodeowners(ctx, repo.GetOwner().GetLogin(), repo.GetName(), "main", map[string][]string{"*": codeowners})
	if err != nil {
		return fmt.Errorf("patch codeowners / %w", err)
	}
	return nil
}
