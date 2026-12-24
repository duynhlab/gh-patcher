package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/worker/patchers"
	"github.com/duynhlab/gh-patcher/pkg/logger"
	"github.com/google/go-github/v56/github"
	"go.uber.org/fx"
)

var log = logger.MustNamed("worker")

type worker struct {
	gh       repo.GithubClient
	conf     *config.Config
	patchers []patchers.Patcher
	failed   int
}

func Start(
	lc fx.Lifecycle,
	sd fx.Shutdowner,
	gh repo.GithubClient,
	conf *config.Config,
	apiBranchRulesetPatcher *patchers.ApiBranchRulesetPatcher,
	standardRulesetPatcher *patchers.StandardBranchRulesetPatcher,
	releaseTagRulesetPatcher *patchers.ReleaseTagRulesetPatcher,
	removeAdminCollabPatcher *patchers.RemoveAdminCollabsPatcher,
	apiCollabPatcher *patchers.AddApiCollabsPatcher,
	reviewTeamsPatcher *patchers.ReviewTeamsPatcher,
) error {
	w := &worker{
		gh:   gh,
		conf: conf,
		patchers: []patchers.Patcher{
			removeAdminCollabPatcher,
			standardRulesetPatcher,
			releaseTagRulesetPatcher,
			apiBranchRulesetPatcher,
			apiCollabPatcher,
			reviewTeamsPatcher,
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			go func() {
				// A run that failed must fail the job: a 401 once went
				// unnoticed for seven weeks behind exit code 0 (#31).
				code := 0
				if err := w.start(ctx); err != nil {
					log.Errorf("standard worker start failed: %s", err)
					code = 1
				}
				if w.failed > 0 {
					log.Errorf("%d patch(es) failed", w.failed)
					code = 1
				}
				if err := sd.Shutdown(fx.ExitCode(code)); err != nil {
					log.Errorf("shutdown: %s", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			cancel()
			return nil
		},
	})

	return nil
}

func (w *worker) start(ctx context.Context) error {
	index := 0
	opt := &github.RepositoryListByOrgOptions{
		ListOptions: github.ListOptions{
			PerPage: w.conf.Repo.ListPerPage,
			Page:    w.conf.Repo.ListFromPage,
		},
	}

	for {
		log.Infof("Fetching repositories (page %d)", opt.Page)
		repos, resp, err := w.gh.ListOrgRepos(ctx, w.conf.Github.Org, opt)
		if err != nil {
			return fmt.Errorf("list by org / %w", err)
		}

		for _, repo := range repos {
			index++
			if repo.GetArchived() {
				log.Infof("Skipping archived repository %s (index %d)", repo.GetName(), index)
				continue
			}
			settings, selected := w.conf.Policy.Resolve(repo.GetName())
			if !selected {
				log.Infof("Skipping repository %s: no rule selects it (index %d)", repo.GetName(), index)
				continue
			}
			if w.conf.Policy.MinAge > time.Since(repo.GetCreatedAt().Time) {
				log.Infof("Skipping repository %s created at %s (index %d)", repo.GetName(), repo.GetCreatedAt(), index)
				continue
			}

			log.Infof("Checking repository %s (index %d)", repo.GetName(), index)
			for _, patcher := range w.patchers {
				if !settings.Enabled(patcher.Name()) {
					continue
				}
				if err := patcher.Patch(ctx, repo, settings); err != nil {
					if !w.conf.ContinueOnError {
						return fmt.Errorf("patch %s / %w", patcher.Name(), err)
					}
					w.failed++
					log.Errorf("Failed to patch %s: %s / %+v", patcher.Name(), repo.GetFullName(), err)
				}
			}
		}

		if resp.NextPage == 0 || (w.conf.Repo.ListToPage > 0 && resp.NextPage > w.conf.Repo.ListToPage) {
			break
		}
		opt.Page = resp.NextPage
	}

	log.Infof("Done: %d repositories listed", index)
	return nil
}
