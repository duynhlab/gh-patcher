package repo

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/pkg/logger"
	"github.com/google/go-github/v56/github"
)

type reply struct {
	status int
	body   string
}

// fakeAPI answers "METHOD /path" routes and records every call. A route
// that is not set fails the test, so a test also proves which calls a
// method does not make.
type fakeAPI struct {
	t      *testing.T
	mu     sync.Mutex
	routes map[string]reply
	calls  []string
	bodies map[string]string
}

func newClient(t *testing.T, dryRun bool, routes map[string]reply) (*githubClient, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{t: t, routes: routes, bodies: map[string]string{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client := github.NewClient(srv.Client())
	client.BaseURL, _ = url.Parse(srv.URL + "/")
	return &githubClient{
		client: client,
		conf:   &config.Config{DryRun: dryRun},
		log:    logger.MustNamed("test"),
	}, api
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, key)
	f.bodies[key] = string(body)
	f.mu.Unlock()
	rep, ok := f.routes[key]
	if !ok {
		f.t.Errorf("unexpected call %s", key)
		w.WriteHeader(http.StatusTeapot)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if rep.status == 0 {
		rep.status = http.StatusOK
	}
	w.WriteHeader(rep.status)
	_, _ = w.Write([]byte(rep.body))
}

func (f *fakeAPI) writes() []string {
	var out []string
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET ") {
			out = append(out, c)
		}
	}
	return out
}

var notFound = reply{status: http.StatusNotFound, body: `{"message":"Not Found"}`}

func TestListOrgRepos(t *testing.T) {
	c, _ := newClient(t, false, map[string]reply{
		"GET /orgs/org/repos": {body: `[{"name":"svc"}]`},
	})
	repos, _, err := c.ListOrgRepos(context.Background(), "org", nil)
	if err != nil || len(repos) != 1 || repos[0].GetName() != "svc" {
		t.Fatalf("repos = %v, err = %v", repos, err)
	}

	c, _ = newClient(t, false, map[string]reply{"GET /orgs/org/repos": {status: http.StatusUnauthorized}})
	if _, _, err := c.ListOrgRepos(context.Background(), "org", nil); err == nil {
		t.Fatal("want an error on 401")
	}
}

func TestRemoveAdminCollabs(t *testing.T) {
	routes := func() map[string]reply {
		return map[string]reply{
			"GET /repos/org/svc/collaborators":          {body: `[{"login":"alice"},{"login":"bob"}]`},
			"DELETE /repos/org/svc/collaborators/alice": {status: http.StatusForbidden},
			"DELETE /repos/org/svc/collaborators/bob":   {status: http.StatusNoContent},
		}
	}

	// A failed removal is logged and the next admin is still removed.
	c, api := newClient(t, false, routes())
	if err := c.RemoveAdminCollabs(context.Background(), "org", "svc"); err != nil {
		t.Fatal(err)
	}
	want := []string{"DELETE /repos/org/svc/collaborators/alice", "DELETE /repos/org/svc/collaborators/bob"}
	if !slices.Equal(api.writes(), want) {
		t.Errorf("writes = %v, want %v", api.writes(), want)
	}

	c, api = newClient(t, true, routes())
	if err := c.RemoveAdminCollabs(context.Background(), "org", "svc"); err != nil {
		t.Fatal(err)
	}
	if len(api.writes()) != 0 {
		t.Errorf("dry run wrote %v", api.writes())
	}

	c, _ = newClient(t, false, map[string]reply{"GET /repos/org/svc/collaborators": {status: http.StatusInternalServerError}})
	if err := c.RemoveAdminCollabs(context.Background(), "org", "svc"); err == nil {
		t.Fatal("want an error when listing fails")
	}
}

func TestRemoveAdminCollabsAsksForDirectAdmins(t *testing.T) {
	var query url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	client := github.NewClient(srv.Client())
	client.BaseURL, _ = url.Parse(srv.URL + "/")
	c := &githubClient{client: client, conf: &config.Config{}, log: logger.MustNamed("test")}

	if err := c.RemoveAdminCollabs(context.Background(), "org", "svc"); err != nil {
		t.Fatal(err)
	}
	if query.Get("affiliation") != "direct" || query.Get("permission") != "admin" {
		t.Errorf("query = %v, want affiliation=direct and permission=admin", query)
	}
}

func TestAddCollabTeam(t *testing.T) {
	const put = "PUT /orgs/org/teams/reviewers/repos/org/svc"

	c, api := newClient(t, false, map[string]reply{put: {status: http.StatusNoContent}})
	if err := c.AddCollabTeam(context.Background(), "org", "svc", "reviewers", "push"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(api.bodies[put], `"permission":"push"`) {
		t.Errorf("body = %s, want permission push", api.bodies[put])
	}

	c, api = newClient(t, true, nil)
	if err := c.AddCollabTeam(context.Background(), "org", "svc", "reviewers", "push"); err != nil || len(api.calls) != 0 {
		t.Errorf("dry run: err = %v, calls = %v", err, api.calls)
	}

	c, _ = newClient(t, false, map[string]reply{put: {status: http.StatusNotFound}})
	if err := c.AddCollabTeam(context.Background(), "org", "svc", "reviewers", "push"); err == nil {
		t.Fatal("want an error on 404")
	}
}

func TestSetRepoRuleset(t *testing.T) {
	const list = "GET /repos/org/svc/rulesets"
	tests := []struct {
		name    string
		dryRun  bool
		routes  map[string]reply
		writes  []string
		wantErr bool
	}{
		{
			name: "creates a missing ruleset",
			routes: map[string]reply{
				list:                           {body: `[{"id":3,"name":"other"}]`},
				"POST /repos/org/svc/rulesets": {body: `{"id":9}`},
			},
			writes: []string{"POST /repos/org/svc/rulesets"},
		},
		{
			name: "updates the ruleset with the same name",
			routes: map[string]reply{
				list:                            {body: `[{"id":7,"name":"gh-test"}]`},
				"PUT /repos/org/svc/rulesets/7": {body: `{"id":7}`},
			},
			writes: []string{"PUT /repos/org/svc/rulesets/7"},
		},
		{name: "dry run creates nothing", dryRun: true, routes: map[string]reply{list: {body: `[]`}}},
		{name: "dry run updates nothing", dryRun: true, routes: map[string]reply{list: {body: `[{"id":7,"name":"gh-test"}]`}}},
		{name: "list fails", routes: map[string]reply{list: {status: http.StatusForbidden}}, wantErr: true},
		{
			name:    "create fails",
			routes:  map[string]reply{list: {body: `[]`}, "POST /repos/org/svc/rulesets": {status: http.StatusUnprocessableEntity}},
			writes:  []string{"POST /repos/org/svc/rulesets"},
			wantErr: true,
		},
		{
			name: "update fails",
			routes: map[string]reply{
				list:                            {body: `[{"id":7,"name":"gh-test"}]`},
				"PUT /repos/org/svc/rulesets/7": {status: http.StatusUnprocessableEntity},
			},
			writes:  []string{"PUT /repos/org/svc/rulesets/7"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, api := newClient(t, tt.dryRun, tt.routes)
			err := c.SetRepoRuleset(context.Background(), "org", "svc", &github.Ruleset{Name: "gh-test", Enforcement: "active"})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(api.writes(), tt.writes) {
				t.Errorf("writes = %v, want %v", api.writes(), tt.writes)
			}
		})
	}
}

const (
	contentsPath = "/repos/org/svc/contents/CODEOWNERS"
	headBranch   = "GET /repos/org/svc/branches/hotfix/ghp/main-CODEOWNERS"
)

func fileReply(content string) reply {
	enc := base64.StdEncoding.EncodeToString([]byte(content))
	return reply{body: `{"type":"file","encoding":"base64","sha":"file-sha","content":"` + enc + `"}`}
}

// prRoutes are the calls patchFileViaPR makes when the head branch is new.
func prRoutes(contents reply) map[string]reply {
	return map[string]reply{
		"GET " + contentsPath:              contents,
		"GET /repos/org/svc/branches/main": {body: `{"name":"main","commit":{"sha":"base-sha"}}`},
		headBranch:                         notFound,
		"POST /repos/org/svc/git/refs":     {body: `{"ref":"refs/heads/hotfix/ghp/main-CODEOWNERS","object":{"sha":"base-sha"}}`},
		"PUT " + contentsPath:              {body: `{}`},
		"POST /repos/org/svc/pulls":        {body: `{"number":5}`},
		"PUT /repos/org/svc/pulls/5/merge": {body: `{"merged":true}`},
	}
}

var prWrites = []string{
	"POST /repos/org/svc/git/refs",
	"PUT " + contentsPath,
	"POST /repos/org/svc/pulls",
	"PUT /repos/org/svc/pulls/5/merge",
}

func fileUpdate(t *testing.T, api *fakeAPI) (branch, sha, content string) {
	t.Helper()
	var req struct {
		Branch  string `json:"branch"`
		SHA     string `json:"sha"`
		Content []byte `json:"content"`
	}
	if err := json.Unmarshal([]byte(api.bodies["PUT "+contentsPath]), &req); err != nil {
		t.Fatal(err)
	}
	return req.Branch, req.SHA, string(req.Content)
}

func TestPatchCodeownersCreatesMissingFile(t *testing.T) {
	c, api := newClient(t, false, prRoutes(notFound))
	err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-a"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(api.writes(), prWrites) {
		t.Errorf("writes = %v, want %v", api.writes(), prWrites)
	}
	branch, sha, content := fileUpdate(t, api)
	if branch != "hotfix/ghp/main-CODEOWNERS" || sha != "base-sha" || content != "* @org/team-a\n" {
		t.Errorf("update = branch %q sha %q content %q", branch, sha, content)
	}
}

func TestPatchCodeownersAddsMissingOwner(t *testing.T) {
	c, api := newClient(t, false, prRoutes(fileReply("* @org/team-a\n")))
	err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-a", "@org/team-b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(api.writes(), prWrites) {
		t.Errorf("writes = %v, want %v", api.writes(), prWrites)
	}
	_, sha, content := fileUpdate(t, api)
	if sha != "file-sha" || content != "* @org/team-a @org/team-b\n" {
		t.Errorf("update = sha %q content %q", sha, content)
	}
}

func TestPatchCodeownersReusesHeadBranch(t *testing.T) {
	routes := prRoutes(notFound)
	routes[headBranch] = reply{body: `{"name":"hotfix/ghp/main-CODEOWNERS","commit":{"sha":"head-sha"}}`}
	c, api := newClient(t, false, routes)
	if err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-a"}}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(api.calls, "POST /repos/org/svc/git/refs") {
		t.Error("created a branch that already exists")
	}
	if _, sha, _ := fileUpdate(t, api); sha != "head-sha" {
		t.Errorf("sha = %q, want head-sha", sha)
	}
}

func TestPatchCodeownersNoChange(t *testing.T) {
	c, api := newClient(t, false, map[string]reply{"GET " + contentsPath: fileReply("* @org/team-a @org/team-b\n")})
	if err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-b"}}); err != nil {
		t.Fatal(err)
	}
	if len(api.writes()) != 0 {
		t.Errorf("writes = %v, want none", api.writes())
	}
}

func TestPatchCodeownersDryRun(t *testing.T) {
	c, api := newClient(t, true, map[string]reply{"GET " + contentsPath: notFound})
	if err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-a"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(api.calls, []string{"GET " + contentsPath}) {
		t.Errorf("calls = %v, want only the contents read", api.calls)
	}
}

func TestPatchCodeownersErrors(t *testing.T) {
	failAt := func(key string) map[string]reply {
		r := prRoutes(notFound)
		r[key] = reply{status: http.StatusInternalServerError}
		return r
	}
	tests := map[string]map[string]reply{
		"read contents": {"GET " + contentsPath: {status: http.StatusInternalServerError}},
		"read base":     failAt("GET /repos/org/svc/branches/main"),
		"read head":     failAt(headBranch),
		"create branch": failAt("POST /repos/org/svc/git/refs"),
		"write file":    failAt("PUT " + contentsPath),
		"open PR":       failAt("POST /repos/org/svc/pulls"),
		"merge PR":      failAt("PUT /repos/org/svc/pulls/5/merge"),
		"update existing": func() map[string]reply {
			r := prRoutes(fileReply("* @org/team-a\n"))
			r["PUT "+contentsPath] = reply{status: http.StatusConflict}
			return r
		}(),
	}
	for name, routes := range tests {
		t.Run(name, func(t *testing.T) {
			c, _ := newClient(t, false, routes)
			err := c.PatchCodeowners(context.Background(), "org", "svc", "main", map[string][]string{"*": {"@org/team-b"}})
			if err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestPatchFileViaPRNeedsBranch(t *testing.T) {
	c, api := newClient(t, false, nil)
	err := c.patchFileViaPR(context.Background(), "org", "svc", "CODEOWNERS", &github.RepositoryContentFileOptions{Content: []byte("x")})
	if err == nil || len(api.calls) != 0 {
		t.Errorf("err = %v, calls = %v", err, api.calls)
	}
}

func TestNewGithubClient(t *testing.T) {
	conf := &config.Config{}
	conf.Github.Token = "test-token"
	if NewGithubClient(conf) == nil {
		t.Fatal("nil client")
	}
}
