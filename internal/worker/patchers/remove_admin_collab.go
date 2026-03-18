package patchers

import (
	"context"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/google/go-github/v56/github"
)

type RemoveAdminCollabsPatcher struct {
	conf    *config.Config
	collabs repo.GithubClient
}

func NewRemoveAdminCollabsPatcher(
	conf *config.Config,
	collabs repo.GithubClient,
) *RemoveAdminCollabsPatcher {
	return &RemoveAdminCollabsPatcher{
		conf:    conf,
		collabs: collabs,
	}
}

func (p *RemoveAdminCollabsPatcher) Name() string {
	return "remove-admin-collabs"
}

func (p *RemoveAdminCollabsPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchCollabsDisabled || p.conf.RemoveAdminCollabs.Disabled {
		return nil
	}
	return p.collabs.RemoveAdminCollabs(ctx, repo.GetOwner().GetLogin(), repo.GetName())
}
