package patchers

import (
	"context"
	"slices"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

const (
	StandardBranchRuleset = "gh-standard-branch-ruleset"
	MainBranchRuleset     = "gh-main-branch-ruleset"
)

// buildPullRequestRule requires a reviewed PR. mergeMethods empty leaves
// the repository's merge settings in charge.
func buildPullRequestRule(mergeMethods []string) *github.RepositoryRule {
	params := map[string]any{
		"required_approving_review_count":   1,
		"require_code_owner_review":         true,
		"require_last_push_approval":        true,
		"required_review_thread_resolution": true,
		"dismiss_stale_reviews_on_push":     true,
	}
	if len(mergeMethods) > 0 {
		params["allowed_merge_methods"] = mergeMethods
	}
	return &github.RepositoryRule{Type: "pull_request", Parameters: mustMarshalParams(params)}
}

func buildStatusCheckRule(contexts []string, strict bool) *github.RepositoryRule {
	checks := make([]map[string]any, len(contexts))
	for i, ctx := range contexts {
		checks[i] = map[string]any{"context": ctx}
	}
	return &github.RepositoryRule{
		Type: "required_status_checks",
		Parameters: mustMarshalParams(map[string]any{
			"required_status_checks":               checks,
			"strict_required_status_checks_policy": strict,
		}),
	}
}

// branchRuleset is the shared shape of the standard and main rulesets: no
// force-push or deletion, a reviewed PR and the required checks.
func branchRuleset(name string, include, exclude []string, contexts []string, strict bool, mergeMethods []string) *github.Ruleset {
	return &github.Ruleset{
		Name:        name,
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
				Include: include,
				Exclude: exclude,
			},
		},
		Rules: []*github.RepositoryRule{
			{Type: "non_fast_forward"},
			{Type: "deletion"},
			buildStatusCheckRule(contexts, strict),
			buildPullRequestRule(mergeMethods),
		},
	}
}

// getStandardBranchRuleset protects the integration branch with strict
// checks: a PR must be up to date with its base before it merges.
//
// In the dev/main model (homelab ADR-091) main is left out of it and gets
// getMainBranchRuleset instead. Each promotion leaves a merge commit on
// main that dev lacks, so a strict main would block every next promotion
// until a main -> dev sync PR merged. Rulesets stack and the strictest
// rule wins, so main must be excluded here, not only added elsewhere.
func getStandardBranchRuleset(contexts []string, hasDev bool) *github.Ruleset {
	if hasDev {
		return branchRuleset(StandardBranchRuleset,
			[]string{"~DEFAULT_BRANCH", "refs/heads/dev"},
			[]string{"refs/heads/main"},
			contexts, true, nil)
	}
	return branchRuleset(StandardBranchRuleset,
		[]string{"~DEFAULT_BRANCH", "refs/heads/main", "refs/heads/dev"},
		[]string{},
		contexts, true, nil)
}

// getMainBranchRuleset protects main in the dev/main model with the same
// rules but loose checks. What strict would guard is covered elsewhere:
// pr-checks fails a promotion while main holds a commit dev lacks, and a
// release tag only promotes the image of the exact tree tested on dev
// (homelab ADR-092).
//
// main accepts merge commits only. A squash promotion would put a commit
// on main that dev never gets, and the next promotion would replay it.
func getMainBranchRuleset(contexts []string) *github.Ruleset {
	return branchRuleset(MainBranchRuleset,
		[]string{"refs/heads/main"},
		[]string{},
		contexts, false, []string{"merge"})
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
	owner, name := repo.GetOwner().GetLogin(), repo.GetName()
	hasDev, err := p.rulesets.HasBranch(ctx, owner, name, "dev")
	if err != nil {
		return err
	}
	contexts := p.conf.PatchStandardRuleset.StatusCheckContexts
	if hasDev {
		// The dev/main rules live in pr-checks; required, they block a
		// merge instead of only turning red.
		contexts = append(slices.Clone(contexts), p.conf.PatchStandardRuleset.DevModelStatusCheckContexts...)
	}
	if err := p.rulesets.SetRepoRuleset(ctx, owner, name, getStandardBranchRuleset(contexts, hasDev)); err != nil {
		return err
	}
	if !hasDev {
		return nil
	}
	return p.rulesets.SetRepoRuleset(ctx, owner, name, getMainBranchRuleset(contexts))
}
