package patchers

import (
	"context"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

const (
	StandardBranchRuleset = "gh-standard-branch-ruleset"
)

var pullRequestRule = &github.RepositoryRule{
	Type: "pull_request",
	Parameters: mustMarshalParams(map[string]any{
		"required_approving_review_count":   1,
		"require_code_owner_review":         true,
		"require_last_push_approval":        true,
		"required_review_thread_resolution": true,
		"dismiss_stale_reviews_on_push":     true,
	}),
}

func buildStatusCheckRule(contexts []string) *github.RepositoryRule {
	checks := make([]map[string]any, len(contexts))
	for i, ctx := range contexts {
		checks[i] = map[string]any{"context": ctx}
	}
	return &github.RepositoryRule{
		Type: "required_status_checks",
		Parameters: mustMarshalParams(map[string]any{
			"required_status_checks":             checks,
			"strict_required_status_checks_policy": true,
		}),
	}
}

func getStandardBranchRuleset(contexts []string) *github.Ruleset {
	return &github.Ruleset{
		Name:        "gh-standard-branch-ruleset",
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
					"~DEFAULT_BRANCH",
					"refs/heads/main",
					"refs/heads/dev",
				},
			},
		},
		Rules: []*github.RepositoryRule{
			{Type: "non_fast_forward"},
			{Type: "deletion"},
			buildStatusCheckRule(contexts),
			pullRequestRule,
		},
	}
}

type StandardBranchRulesetPatcher struct {
	conf     *config.Config
	rulesets repo.GithubClient
}

func NewStandardBranchRulesetPatcher(
	conf *config.Config,
	rulesets repo.GithubClient,
) *StandardBranchRulesetPatcher {
	return &StandardBranchRulesetPatcher{
		conf:     conf,
		rulesets: rulesets,
	}
}

func (p *StandardBranchRulesetPatcher) Name() string {
	return "standard-branch-ruleset"
}

func (p *StandardBranchRulesetPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchRulesetDisabled {
		return nil
	}
	return p.rulesets.SetRepoRuleset(ctx, repo.GetOwner().GetLogin(), repo.GetName(),
		getStandardBranchRuleset(p.conf.PatchStandardRuleset.StatusCheckContexts))
}
