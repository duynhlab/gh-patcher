package patchers

import (
	"context"
	"slices"
	"testing"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

type teamGH struct {
	repo.GithubClient
	added []string
}

func (f *teamGH) AddCollabTeam(_ context.Context, _, _, team, permission string) error {
	f.added = append(f.added, team+":"+permission)
	return nil
}

func TestReviewTeamsGranted(t *testing.T) {
	conf := &config.Config{}
	conf.ReviewTeams.Teams = []string{"platform-team"}
	conf.ReviewTeams.Permission = "push"
	f := &teamGH{}
	r := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	if err := NewReviewTeamsPatcher(conf, f).Patch(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.added, []string{"platform-team:push"}) {
		t.Errorf("added = %v", f.added)
	}
}

func TestReviewTeamsDisabledOrEmpty(t *testing.T) {
	r := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	for _, conf := range []*config.Config{{}, func() *config.Config {
		c := &config.Config{}
		c.ReviewTeams.Teams = []string{"platform-team"}
		c.ReviewTeams.Disabled = true
		return c
	}()} {
		f := &teamGH{}
		if err := NewReviewTeamsPatcher(conf, f).Patch(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		if len(f.added) != 0 {
			t.Errorf("added = %v, want none", f.added)
		}
	}
}
