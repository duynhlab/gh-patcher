package patchers

import (
	"context"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

const (
	ReleaseTagRuleset = "gh-release-tag-ruleset"
)

// getReleaseTagRuleset protects release tags: a v* tag can be created but
// not moved or deleted, because a release is the image already promoted
// to that tag (homelab ADR-092). Organization admins may bypass it to
// repair a mis-tag.
func getReleaseTagRuleset() *github.Ruleset {
	return &github.Ruleset{
		Name:        ReleaseTagRuleset,
		Target:      util.Ptr("tag"),
		Enforcement: "active",
		BypassActors: []*github.BypassActor{
			{
				ActorID:    util.Ptr[int64](1),
				ActorType:  util.Ptr("OrganizationAdmin"),
				BypassMode: util.Ptr("always"),
			},
		},
		Conditions: &github.RulesetConditions{
			RefName: &github.RulesetRefConditionParameters{
				Exclude: []string{},
				Include: []string{"refs/tags/v*"},
			},
		},
		Rules: []*github.RepositoryRule{
			{Type: "update"},
			{Type: "deletion"},
		},
	}
}

type ReleaseTagRulesetPatcher struct {
	conf *config.Config
	gh   repo.GithubClient
}

func NewReleaseTagRulesetPatcher(conf *config.Config, gh repo.GithubClient) *ReleaseTagRulesetPatcher {
	return &ReleaseTagRulesetPatcher{conf: conf, gh: gh}
}

func (p *ReleaseTagRulesetPatcher) Name() string {
	return "release-tag-ruleset"
}

func (p *ReleaseTagRulesetPatcher) Patch(ctx context.Context, repo *github.Repository) error {
	if p.conf.PatchRulesetDisabled {
		return nil
	}
	return p.gh.SetRepoRuleset(ctx, repo.GetOwner().GetLogin(), repo.GetName(), getReleaseTagRuleset())
}
