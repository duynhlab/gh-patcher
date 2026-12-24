package patchers

import (
	"testing"

	"github.com/duynhlab/gh-patcher/config"
)

// settings resolves a one-rule policy for a repository named "svc"; extra
// is YAML merged into that rule.
func settings(t *testing.T, extra ...string) config.RepoSettings {
	doc := "repos:\n  - match: [\"*\"]\n"
	for _, e := range extra {
		doc += e
	}
	p, err := config.ParsePolicy([]byte(doc))
	if err != nil {
		if t != nil {
			t.Fatal(err)
		}
		panic(err)
	}
	s, _ := p.Resolve("svc")
	return s
}
