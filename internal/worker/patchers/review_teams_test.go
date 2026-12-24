package patchers

import (
	"context"
	"slices"
	"testing"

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
	s := settings(t, "    reviewTeams: [platform-team]\n    reviewTeamPermission: maintain\n")
	f := &teamGH{}
	r := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	if err := NewReviewTeamsPatcher(f).Patch(context.Background(), r, s); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.added, []string{"platform-team:maintain"}) {
		t.Errorf("added = %v", f.added)
	}
}

func TestReviewTeamsEmpty(t *testing.T) {
	r := &github.Repository{Name: util.Ptr("svc"), Owner: &github.User{Login: util.Ptr("org")}}
	f := &teamGH{}
	if err := NewReviewTeamsPatcher(f).Patch(context.Background(), r, settings(t)); err != nil {
		t.Fatal(err)
	}
	if len(f.added) != 0 {
		t.Errorf("added = %v, want none", f.added)
	}
}
