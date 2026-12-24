package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v6"
)

// Config is the runtime configuration from the environment. What to patch
// and how lives in the policy file that ConfigFile names.
type Config struct {
	App struct {
		StartTimeout time.Duration `env:"APP_START_TIMEOUT" envDefault:"1m"`
		StopTimeout  time.Duration `env:"APP_STOP_TIMEOUT" envDefault:"1m"`
	}
	DryRun          bool   `env:"DRY_RUN" envDefault:"true"`
	ContinueOnError bool   `env:"CONTINUE_ON_ERROR" envDefault:"true"`
	ConfigFile      string `env:"CONFIG_FILE" envDefault:"gh-patcher.yaml"`
	Github          struct {
		Token Secret `env:"GITHUB_TOKEN,required"`
		Org   string `env:"GITHUB_ORG" envDefault:"duynhlab"`
	}
	Repo struct {
		ListPerPage  int `env:"REPO_LIST_PER_PAGE" envDefault:"100"`
		ListFromPage int `env:"REPO_LIST_FROM_PAGE" envDefault:"1"`
		ListToPage   int `env:"REPO_LIST_TO_PAGE" envDefault:"-1"`
	}
	Policy *Policy `env:"-"`
}

// Load reads the environment, then the policy file it names.
func Load() (*Config, error) {
	var conf Config
	if err := env.Parse(&conf); err != nil {
		return nil, err
	}
	policy, err := LoadPolicy(conf.ConfigFile)
	if err != nil {
		return nil, fmt.Errorf("load policy / %w", err)
	}
	conf.Policy = policy
	return &conf, nil
}

func MustLoad() *Config {
	conf, err := Load()
	if err != nil {
		panic(err)
	}
	return conf
}

// Secret is a value that prints as [redacted] in any fmt verb, so logging
// the config never leaks it. Value returns the secret itself.
type Secret string

func (s Secret) Value() string { return string(s) }

func (Secret) String() string { return "[redacted]" }

func (Secret) GoString() string { return `"[redacted]"` }
