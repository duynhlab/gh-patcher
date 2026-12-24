package worker

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/duynhlab/gh-patcher/internal/worker/patchers"
	"github.com/google/go-github/v56/github"
	"go.uber.org/fx"
)

// fakeGH serves two pages of repositories and records which repositories
// got a ruleset. A repository named in failOn fails every ruleset call.
type fakeGH struct {
	listErr error
	failOn  string
	patched []string
}

func (f *fakeGH) ListOrgRepos(_ context.Context, _ string, opt *github.RepositoryListByOrgOptions) ([]*github.Repository, *github.Response, error) {
	if f.listErr != nil {
		return nil, nil, f.listErr
	}
	old := &github.Timestamp{Time: time.Now().Add(-time.Hour)}
	mk := func(name string, archived bool) *github.Repository {
		return &github.Repository{
			Name:      util.Ptr(name),
			Archived:  util.Ptr(archived),
			CreatedAt: old,
			Owner:     &github.User{Login: util.Ptr("org")},
		}
	}
	if opt.Page == 1 {
		return []*github.Repository{mk("svc-a", false), mk("svc-old", true), mk("sandbox", false)},
			&github.Response{NextPage: 2}, nil
	}
	return []*github.Repository{mk("svc-b", false), mk("other", false)}, &github.Response{}, nil
}

func (f *fakeGH) RemoveAdminCollabs(context.Context, string, string) error { return nil }

func (f *fakeGH) AddCollabTeam(context.Context, string, string, string, string) error { return nil }

func (f *fakeGH) PatchCodeowners(context.Context, string, string, string, map[string][]string) error {
	return nil
}

func (f *fakeGH) SetRepoRuleset(_ context.Context, _, name string, r *github.Ruleset) error {
	if name == f.failOn {
		return errors.New("forbidden")
	}
	if r.Name == patchers.ReleaseTagRuleset {
		f.patched = append(f.patched, name)
	}
	return nil
}

func (f *fakeGH) HasBranch(context.Context, string, string, string) (bool, error) { return false, nil }

var _ repo.GithubClient = (*fakeGH)(nil)

func testConfig(t *testing.T, policy string) *config.Config {
	t.Helper()
	conf := &config.Config{ContinueOnError: true}
	p, err := config.ParsePolicy([]byte(policy))
	if err != nil {
		t.Fatal(err)
	}
	conf.Policy = p
	conf.Repo.ListPerPage = 3
	conf.Repo.ListFromPage = 1
	return conf
}

// run starts the worker the way the CLI does and returns the exit code it
// shuts the application down with.
func run(t *testing.T, conf *config.Config, gh *fakeGH) int {
	t.Helper()
	app := fx.New(
		fx.NopLogger,
		fx.Supply(conf),
		fx.Provide(
			func() repo.GithubClient { return gh },
			patchers.NewApiBranchRulesetPatcher,
			patchers.NewStandardBranchRulesetPatcher,
			patchers.NewReleaseTagRulesetPatcher,
			patchers.NewRemoveAdminCollabsPatcher,
			patchers.NewAddApiCollabsPatcher,
			patchers.NewReviewTeamsPatcher,
		),
		fx.Invoke(Start),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	var sig fx.ShutdownSignal
	select {
	case sig = <-app.Wait():
	case <-ctx.Done():
		t.Fatal("worker did not shut the application down")
	}
	if err := app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	return sig.ExitCode
}

const testPolicy = `
exclude: ["sandbox"]
repos:
  - match: ["svc-*", "sandbox"]
`

func TestWorkerPatchesMatchedRepos(t *testing.T) {
	gh := &fakeGH{}
	if code := run(t, testConfig(t, testPolicy), gh); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	// svc-old is archived, sandbox is excluded, other does not match.
	if want := []string{"svc-a", "svc-b"}; !slices.Equal(gh.patched, want) {
		t.Errorf("patched = %v, want %v", gh.patched, want)
	}
}

// A failed patch must fail the job even when the run continues past it.
func TestWorkerExitCode(t *testing.T) {
	tests := []struct {
		name            string
		gh              *fakeGH
		continueOnError bool
		wantPatched     []string
	}{
		{name: "list fails", gh: &fakeGH{listErr: errors.New("401")}, continueOnError: true},
		{name: "patch fails and run continues", gh: &fakeGH{failOn: "svc-a"}, continueOnError: true, wantPatched: []string{"svc-b"}},
		{name: "patch fails and run stops", gh: &fakeGH{failOn: "svc-a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := testConfig(t, testPolicy)
			conf.ContinueOnError = tt.continueOnError
			if code := run(t, conf, tt.gh); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !slices.Equal(tt.gh.patched, tt.wantPatched) {
				t.Errorf("patched = %v, want %v", tt.gh.patched, tt.wantPatched)
			}
		})
	}
}

// A rule can turn a patcher off for the repositories it matches.
func TestWorkerSkipsDisabledPatcher(t *testing.T) {
	gh := &fakeGH{}
	conf := testConfig(t, testPolicy+`
  - match: ["svc-b"]
    patchers:
      release-tag-ruleset: false
`)
	if code := run(t, conf, gh); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if want := []string{"svc-a"}; !slices.Equal(gh.patched, want) {
		t.Errorf("patched = %v, want %v", gh.patched, want)
	}
}
