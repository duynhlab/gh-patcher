package patchers

import (
	"context"
	"fmt"
	"regexp"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

type AddApiCollabsPatcher struct {
	conf        *config.Config
	gh          repo.GithubClient
	repoPattern *regexp.Regexp
}

func NewAddApiCollabsPatcher(
	conf *config.Config,
	gh repo.GithubClient,
) (*AddApiCollabsPatcher, error) {
	repoPattern, err := util.BuildRegexp(conf.Repo.ApiPattern)
	if err != nil {
		return nil, fmt.Errorf("build repo pattern / %w", err)
	}

	return &AddApiCollabsPatcher{
		conf:        conf,
		gh:          gh,
		repoPattern: repoPattern,
	}, nil
}

func (p *AddApiCollabsPatcher) Name() string {
	return "add-api-collabs"
}

func (p *AddApiCollabsPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.AddApiCollabs.Disabled || !p.repoPattern.MatchString(repo.GetName()) {
		return nil
	}
	if err := p.patchCollabTeam(ctx, repo); err != nil {
		return err
	}
	if err := p.patchCodeowners(ctx, repo); err != nil {
		return err
	}
	return nil
}

func (p *AddApiCollabsPatcher) patchCollabTeam(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchCollabsDisabled {
		return nil
	}
	for _, team := range p.conf.AddApiCollabs.Teams {
		if err := p.gh.AddCollabTeam(ctx, repo.GetOwner().GetLogin(), repo.GetName(), team, "push"); err != nil {
			return fmt.Errorf("add team %s / %w", team, err)
		}
	}

	return nil
}

func (p *AddApiCollabsPatcher) patchCodeowners(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchCodeownersDisabled {
		return nil
	}
	codeowners := make([]string, len(p.conf.AddApiCollabs.Teams))
	for i, team := range p.conf.AddApiCollabs.Teams {
		codeowners[i] = fmt.Sprintf("@%s/%s", p.conf.Github.Org, team)
	}

	err := p.gh.PatchCodeowners(ctx, repo.GetOwner().GetLogin(), repo.GetName(), "main", map[string][]string{"*": codeowners})
	if err != nil {
		return fmt.Errorf("patch codeowners / %w", err)
	}

	return nil
}
