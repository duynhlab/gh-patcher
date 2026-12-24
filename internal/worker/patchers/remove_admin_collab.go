package patchers

import (
	"context"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/google/go-github/v56/github"
)

type RemoveAdminCollabsPatcher struct {
	collabs repo.GithubClient
}

func NewRemoveAdminCollabsPatcher(collabs repo.GithubClient) *RemoveAdminCollabsPatcher {
	return &RemoveAdminCollabsPatcher{collabs: collabs}
}

func (p *RemoveAdminCollabsPatcher) Name() string {
	return "remove-admin-collabs"
}

func (p *RemoveAdminCollabsPatcher) Patch(ctx context.Context, repo *github.Repository, _ config.RepoSettings) error {
	return p.collabs.RemoveAdminCollabs(ctx, repo.GetOwner().GetLogin(), repo.GetName())
}
