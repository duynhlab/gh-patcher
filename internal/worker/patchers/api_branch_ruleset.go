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

const (
	ApiBranchRuleset = "gh-api-branch-ruleset"
)

var apiPullRequestRule = &github.RepositoryRule{
	Type: "pull_request",
	Parameters: mustMarshalParams(map[string]any{
		"required_approving_review_count":   3,
		"dismiss_stale_reviews_on_push":     false,
		"require_code_owner_review":         false,
		"require_last_push_approval":        false,
		"required_review_thread_resolution": false,
	}),
}

func getApiBranchRuleset() *github.Ruleset {
	return &github.Ruleset{
		Name:        "gh-api-branch-ruleset",
		Target:      util.Ptr("branch"),
		Enforcement: "active",
		BypassActors: []*github.BypassActor{
			{
				ActorID:    util.Ptr[int64](1),
				ActorType:  util.Ptr("OrganizationAdmin"),
				BypassMode: util.Ptr("pull_request"),
			},
			{
				ActorID:    util.Ptr[int64](5),
				ActorType:  util.Ptr("RepositoryRole"),
				BypassMode: util.Ptr("pull_request"),
			},
		},
		Conditions: &github.RulesetConditions{
			RefName: &github.RulesetRefConditionParameters{
				Exclude: []string{},
				Include: []string{
					"refs/heads/main",
				},
			},
		},
		Rules: []*github.RepositoryRule{
			apiPullRequestRule,
		},
	}
}

type ApiBranchRulesetPatcher struct {
	conf        *config.Config
	gh          repo.GithubClient
	repoPattern *regexp.Regexp
}

func NewApiBranchRulesetPatcher(conf *config.Config, gh repo.GithubClient) (*ApiBranchRulesetPatcher, error) {
	repoPattern, err := util.BuildRegexp(conf.Repo.ApiPattern)
	if err != nil {
		return nil, fmt.Errorf("build repo pattern / %w", err)
	}

	return &ApiBranchRulesetPatcher{
		conf:        conf,
		gh:          gh,
		repoPattern: repoPattern,
	}, nil
}

func (p *ApiBranchRulesetPatcher) Name() string {
	return "api-branch-ruleset"
}

func (p *ApiBranchRulesetPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchRulesetDisabled ||
		p.conf.PatchApiRuleset.Disabled ||
		!p.repoPattern.MatchString(repo.GetName()) {
		return nil
	}

	return p.gh.SetRepoRuleset(ctx, repo.GetOwner().GetLogin(), repo.GetName(), getApiBranchRuleset())
}
