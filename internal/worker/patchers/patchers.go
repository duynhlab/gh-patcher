package patchers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/duynhlab/gh-patcher/internal/util"
	"github.com/google/go-github/v56/github"
)

type Patcher interface {
	Name() string
	Patch(ctx context.Context, repo *github.Repository) error
}

func mustMarshalParams(v any) *json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		log.Fatalf("marshal: %+v / %+v", v, err)
	}
	return util.Ptr(json.RawMessage(b))
}
