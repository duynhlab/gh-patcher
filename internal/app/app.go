package app

import (
	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/repo"
	"github.com/duynhlab/gh-patcher/internal/worker/patchers"
	"github.com/duynhlab/gh-patcher/pkg/logger"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap/zapcore"
)

func Invoke(invokers ...interface{}) *fx.App {
	conf := config.MustLoad()

	log := logger.MustNamed("app")
	log.Debugf("[config] %+v", conf)

	app := fx.New(
		fx.WithLogger(func() fxevent.Logger {
			l := &fxevent.ZapLogger{
				Logger: log.Unwrap().Desugar(),
			}
			l.UseLogLevel(zapcore.DebugLevel)
			return l
		}),
		fx.StartTimeout(conf.App.StartTimeout),
		fx.StopTimeout(conf.App.StopTimeout),
		fx.Provide(
			// repo
			repo.NewGithubClient,
			// patchers
			patchers.NewApiBranchRulesetPatcher,
			patchers.NewStandardBranchRulesetPatcher,
			patchers.NewReleaseTagRulesetPatcher,
			patchers.NewRemoveAdminCollabsPatcher,
			patchers.NewAddApiCollabsPatcher,
			patchers.NewReviewTeamsPatcher,
		),
		fx.Supply(conf),
		fx.Invoke(invokers...),
	)

	return app
}
