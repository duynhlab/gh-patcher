package patchers

import (
	"context"
	"fmt"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/google/go-github/v56/github"
)

// ReviewTeamsPatcher grants the review teams on the repository.
// The rulesets require a code-owner approval from someone other than the
// author; the team, listed in CODEOWNERS, is where that approval comes from.
type ReviewTeamsPatcher struct {
	gh repo.GithubClient
}

func NewReviewTeamsPatcher(gh repo.GithubClient) *ReviewTeamsPatcher {
	return &ReviewTeamsPatcher{gh: gh}
}

func (p *ReviewTeamsPatcher) Name() string {
	return "review-teams"
}

func (p *ReviewTeamsPatcher) Patch(ctx context.Context, repo *github.Repository, s config.RepoSettings) error {
	for _, team := range s.ReviewTeams {
		if team == "" {
			continue
		}
		if err := p.gh.AddCollabTeam(ctx, repo.GetOwner().GetLogin(), repo.GetName(), team, s.ReviewTeamPermission); err != nil {
			return fmt.Errorf("add review team %s / %w", team, err)
		}
	}
	return nil
}
