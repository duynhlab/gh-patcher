package patchers

import (
	"context"
	"fmt"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/google/go-github/v56/github"
)

// ReviewTeamsPatcher grants the review teams on every matched repository.
// The rulesets require a code-owner approval from someone other than the
// author; the team, listed in CODEOWNERS, is where that approval comes from.
type ReviewTeamsPatcher struct {
	conf *config.Config
	gh   repo.GithubClient
}

func NewReviewTeamsPatcher(conf *config.Config, gh repo.GithubClient) *ReviewTeamsPatcher {
	return &ReviewTeamsPatcher{conf: conf, gh: gh}
}

func (p *ReviewTeamsPatcher) Name() string {
	return "review-teams"
}

func (p *ReviewTeamsPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchCollabsDisabled || p.conf.ReviewTeams.Disabled {
		return nil
	}
	for _, team := range p.conf.ReviewTeams.Teams {
		if team == "" {
			continue
		}
		if err := p.gh.AddCollabTeam(ctx, repo.GetOwner().GetLogin(), repo.GetName(), team, p.conf.ReviewTeams.Permission); err != nil {
			return fmt.Errorf("add review team %s / %w", team, err)
		}
	}
	return nil
}
