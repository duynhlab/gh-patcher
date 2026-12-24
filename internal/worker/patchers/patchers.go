package patchers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

// Patcher brings one aspect of a repository in line with its settings.
// The worker calls Patch only when the settings enable the patcher.
type Patcher interface {
	Name() string
	Patch(ctx context.Context, repo *github.Repository, s config.RepoSettings) error
}

func mustMarshalParams(v any) *json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		log.Fatalf("marshal: %+v / %+v", v, err)
	}
	return util.Ptr(json.RawMessage(b))
}
