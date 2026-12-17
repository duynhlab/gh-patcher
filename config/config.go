package config

import (
	"time"

	"github.com/caarlos0/env/v6"
)

type Config struct {
	App struct {
		StartTimeout time.Duration `env:"APP_START_TIMEOUT" envDefault:"1m"`
		StopTimeout  time.Duration `env:"APP_STOP_TIMEOUT" envDefault:"1m"`
	}
	DryRun          bool `env:"DRY_RUN" envDefault:"true"`
	ContinueOnError bool `env:"CONTINUE_ON_ERROR" envDefault:"true"`
	Github          struct {
		Token string `env:"GITHUB_TOKEN,required"`
		Org   string `env:"GITHUB_ORG" envDefault:"duynhlab"`
	}
	Repo struct {
		Pattern        string        `env:"REPO_PATTERN" envDefault:".*"`
		ApiPattern     string        `env:"REPO_API_PATTERN" envDefault:"my-api-.*"`
		ExcludePattern string        `env:"REPO_EXCLUDE_PATTERN" envDefault:"^$"`
		MinAge         time.Duration `env:"REPO_MIN_AGE" envDefault:"0s"`
		ListPerPage    int           `env:"REPO_LIST_PER_PAGE" envDefault:"100"`
		ListFromPage   int           `env:"REPO_LIST_FROM_PAGE" envDefault:"1"`
		ListToPage     int           `env:"REPO_LIST_TO_PAGE" envDefault:"-1"`
	}
	PatchRulesetDisabled    bool `env:"PATCH_RULESET_DISABLED" envDefault:"false"`
	PatchCodeownersDisabled bool `env:"PATCH_CODEOWNERS_DISABLED" envDefault:"false"`
	PatchCollabsDisabled    bool `env:"PATCH_COLLABS_DISABLED" envDefault:"false"`
	PatchStandardRuleset    struct {
		Disabled            bool     `env:"PATCH_STANDARD_RULESET_DISABLED" envDefault:"false"`
		StatusCheckContexts []string `env:"STATUS_CHECK_CONTEXTS" envDefault:"check / Test" envSeparator:","`
		// Added to the required checks of a repository that has a dev branch.
		DevModelStatusCheckContexts []string `env:"DEV_MODEL_STATUS_CHECK_CONTEXTS" envDefault:"pr-checks / validate-pr" envSeparator:","`
	}
	PatchApiRuleset struct {
		Disabled bool `env:"PATCH_API_RULESET_DISABLED" envDefault:"false"`
	}
	AddApiCollabs struct {
		Disabled bool     `env:"ADD_API_COLLABS_DISABLED" envDefault:"false"`
		Teams    []string `env:"ADD_API_COLLABS_TEAMS" envDefault:"team-a,team-b"`
	}
	// Teams granted on every repository matched by REPO_PATTERN, so a code
	// owner other than the author can approve.
	ReviewTeams struct {
		Disabled   bool     `env:"REVIEW_TEAMS_DISABLED" envDefault:"false"`
		Teams      []string `env:"REVIEW_TEAMS" envSeparator:","`
		Permission string   `env:"REVIEW_TEAM_PERMISSION" envDefault:"push"`
	}
	RemoveAdminCollabs struct {
		Disabled bool `env:"REMOVE_ADMIN_COLLABS_DISABLED" envDefault:"false"`
	}
}

func Load() (*Config, error) {
	var conf Config
	if err := env.Parse(&conf); err != nil {
		return nil, err
	}
	return &conf, nil
}

func MustLoad() *Config {
	conf, err := Load()
	if err != nil {
		panic(err)
	}
	return conf
}
