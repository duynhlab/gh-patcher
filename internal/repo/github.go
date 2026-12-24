package repo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/duynhlab/gh-patcher/config"
	"github.com/duynhlab/gh-patcher/pkg/logger"
	"github.com/google/go-github/v56/github"
	"golang.org/x/oauth2"
)

type GithubClient interface {
	ListOrgRepos(ctx context.Context, owner string, options *github.RepositoryListByOrgOptions) ([]*github.Repository, *github.Response, error)
	RemoveAdminCollabs(ctx context.Context, owner, repo string) error
	AddCollabTeam(ctx context.Context, owner, repo, team, permission string) error
	PatchCodeowners(ctx context.Context, owner, repo, branch string, codeowners map[string][]string) error
	SetRepoRuleset(ctx context.Context, owner, repo string, ruleset *github.Ruleset) error
	HasBranch(ctx context.Context, owner, repo, branch string) (bool, error)
}

type githubClient struct {
	client *github.Client
	conf   *config.Config
	log    *logger.Logger
}

func NewGithubClient(conf *config.Config) GithubClient {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ghClient := github.NewClient(oauth2.NewClient(ctx, oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: conf.Github.Token.Value()},
	)))

	return &githubClient{
		client: ghClient,
		conf:   conf,
		log:    logger.MustNamed("collab"),
	}
}

func (c *githubClient) ListOrgRepos(ctx context.Context, owner string, options *github.RepositoryListByOrgOptions) ([]*github.Repository, *github.Response, error) {
	repos, resp, err := c.client.Repositories.ListByOrg(ctx, owner, options)
	if err != nil {
		return nil, resp, fmt.Errorf("list by org / %w", err)
	}
	return repos, resp, nil
}

func (c *githubClient) RemoveAdminCollabs(ctx context.Context, owner string, repo string) error {
	opt := &github.ListCollaboratorsOptions{
		Affiliation: "direct",
		Permission:  "admin",
		ListOptions: github.ListOptions{
			PerPage: 100,
			Page:    1,
		},
	}

	for {
		list, resp, err := c.listCollaborators(ctx, owner, repo, opt)
		if err != nil {
			return fmt.Errorf("list collaborators / %w", err)
		}
		for _, collab := range list {
			if err := c.removeCollab(ctx, owner, repo, collab.GetLogin()); err != nil {
				c.log.Errorf("Failed to remove collaborator %s from repository %s: %v", collab.GetLogin(), repo, err)
				continue
			}
		}

		if resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}

	return nil
}

func (c *githubClient) listCollaborators(ctx context.Context, owner, repo string, opt *github.ListCollaboratorsOptions) ([]*github.User, *github.Response, error) {
	// can apply caching here to reduce API calls
	collabs, resp, err := c.client.Repositories.ListCollaborators(ctx, owner, repo, opt)
	if err != nil {
		return nil, resp, fmt.Errorf("list collaborators / %w", err)
	}
	return collabs, resp, nil
}

func (c *githubClient) AddCollabTeam(ctx context.Context, owner, repo, team, permission string) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Add team %s to repository %s", team, repo)
		return nil
	}
	_, err := c.client.Teams.AddTeamRepoBySlug(ctx, owner, team, owner, repo, &github.TeamAddTeamRepoOptions{
		Permission: permission,
	})
	if err != nil {
		return fmt.Errorf("failed to add team: %w", err)
	}

	c.log.Infof("Added team %s to repository %s", team, repo)
	return nil
}

func (c *githubClient) removeCollab(ctx context.Context, owner, repo, collabName string) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Remove collaborator %s from repository %s", collabName, repo)
		return nil
	}
	_, err := c.client.Repositories.RemoveCollaborator(ctx, owner, repo, collabName)
	if err != nil {
		return fmt.Errorf("failed to remove: %w", err)
	}

	c.log.Infof("Removed collaborator %s from repository %s", collabName, repo)
	return nil
}

func (c *githubClient) getAllRepoRulesets(ctx context.Context, owner, repo string) ([]*github.Ruleset, error) {
	// can apply caching here to reduce API calls
	rulesets, _, err := c.client.Repositories.GetAllRulesets(ctx, owner, repo, false)
	if err != nil {
		return nil, fmt.Errorf("get all rulesets / %w", err)
	}
	return rulesets, nil
}

func (c *githubClient) getRepoRulesetByName(ctx context.Context, owner, repo, rulesetName string) (*github.Ruleset, error) {
	rulesets, err := c.getAllRepoRulesets(ctx, owner, repo)
	if err != nil {
		return nil, fmt.Errorf("get all rulesets / %w", err)
	}

	for _, r := range rulesets {
		if r.Name == rulesetName {
			return r, nil
		}
	}
	return nil, nil
}

func (c *githubClient) SetRepoRuleset(ctx context.Context, owner, repo string, ruleset *github.Ruleset) error {
	r, err := c.getRepoRulesetByName(ctx, owner, repo, ruleset.Name)
	if err != nil {
		return fmt.Errorf("get ruleset by name / %w", err)
	}
	if r == nil {
		return c.createRepoRuleset(ctx, owner, repo, ruleset)
	}
	ruleset.ID = r.ID // can optimize here by checking if their contents are different
	return c.updateRepoRuleset(ctx, owner, repo, ruleset)
}

func (c *githubClient) createRepoRuleset(ctx context.Context, owner, repo string, ruleset *github.Ruleset) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Create ruleset %s in repository %s", ruleset.Name, repo)
		return nil
	}
	_, _, err := c.client.Repositories.CreateRuleset(ctx, owner, repo, ruleset)
	if err != nil {
		return fmt.Errorf("create ruleset: %s / %w", ruleset.Name, err)
	}

	c.log.Infof("Created ruleset %s in repository %s", ruleset.Name, repo)
	return nil
}

func (c *githubClient) updateRepoRuleset(ctx context.Context, owner, repo string, ruleset *github.Ruleset) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Update ruleset %s in repository %s", ruleset.Name, repo)
		return nil
	}
	_, _, err := c.client.Repositories.UpdateRuleset(ctx, owner, repo, ruleset.GetID(), ruleset)
	if err != nil {
		return fmt.Errorf("update ruleset / %w", err)
	}
	c.log.Infof("Updated ruleset %s in repository %s", ruleset.Name, repo)
	return nil
}

func (c *githubClient) PatchCodeowners(ctx context.Context, owner, repo, branch string, codeowners map[string][]string) error {
	// get existing codeowner file
	// if not exist, create new codeowner file
	fileContent, _, _, err := c.client.Repositories.GetContents(ctx, owner, repo, "CODEOWNERS", &github.RepositoryContentGetOptions{
		Ref: branch,
	})
	if err != nil {
		// check if err is not found
		var v *github.ErrorResponse
		if errors.As(err, &v) && v.Response.StatusCode == 404 {
			return c.createCodeowners(ctx, owner, repo, branch, codeowners)
		}
		return fmt.Errorf("get contents / %w", err)
	}
	content, err := fileContent.GetContent()
	if err != nil {
		return fmt.Errorf("get content / %w", err)
	}
	currentCodeowners := parseRawCodeownerFile(content)
	missingCodeowners := getMissingCodeowners(currentCodeowners, codeowners)
	if len(missingCodeowners) == 0 {
		c.log.Infof("No missing codeowners in repository %s", repo)
		return nil
	}
	c.log.Infof("Missing codeowners in repository %s: %+v", repo, missingCodeowners)

	newCodeowners := fillCodeowners(content, missingCodeowners)
	if err := c.updateCodeowners(ctx, owner, repo, branch, fileContent.GetSHA(), newCodeowners); err != nil {
		return fmt.Errorf("update codeowners / %w", err)
	}
	return nil
}

func (c *githubClient) patchFile(ctx context.Context, owner, repo, filePath string, file *github.RepositoryContentFileOptions) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Patch file %s in repository %s (%s):\n%s", filePath, repo, file.GetBranch(), file.Content)
		return nil
	}
	_, _, err := c.client.Repositories.UpdateFile(ctx, owner, repo, filePath, file)
	if err != nil {
		return fmt.Errorf("update file %s in %s (%s) / %w", filePath, repo, file.GetBranch(), err)
	}
	c.log.Infof("Patched file %s in repository %s (%s):\n%s", filePath, repo, file.GetBranch(), file.Content)
	return nil
}

func (c *githubClient) updateCodeowners(ctx context.Context, owner, repo, branch string, sha string, content string) error {
	err := c.patchFileViaPR(ctx, owner, repo, "CODEOWNERS", &github.RepositoryContentFileOptions{
		Message: github.String("[ghp] Update CODEOWNERS [skip ci]"),
		Branch:  github.String(branch),
		SHA:     github.String(sha),
		Content: []byte(content),
	})
	if err != nil {
		return fmt.Errorf("patch file via pr / %w\n> CODEOWNERS\n%s", err, content)
	}

	c.log.Infof("Updated CODEOWNERS in repository %s", repo)
	return nil
}

func (c *githubClient) createCodeowners(ctx context.Context, owner, repo, branch string, codeowners map[string][]string) error {
	var content string
	for pattern, owners := range codeowners {
		content += fmt.Sprintf("%s %s\n", pattern, strings.Join(owners, " "))
	}

	err := c.patchFileViaPR(ctx, owner, repo, "CODEOWNERS", &github.RepositoryContentFileOptions{
		Message: github.String("[ghp] Create CODEOWNERS [skip ci]"),
		Branch:  github.String(branch),
		Content: []byte(content),
	})
	if err != nil {
		return fmt.Errorf("create codeowners / %w", err)
	}

	c.log.Infof("Created CODEOWNERS in repository %s: %+v", repo, codeowners)
	return nil
}

// as of now, github can delete head branch if we patch file to base branch directly
// but patch file via PR will not delete head branch
func (c *githubClient) patchFileViaPR(ctx context.Context, owner, repo, filePath string, file *github.RepositoryContentFileOptions) error {
	if file.Branch == nil {
		return fmt.Errorf("branch is required")
	}
	baseBranch := *file.Branch
	headBranch := fmt.Sprintf("hotfix/ghp/%s-%s", baseBranch, filePath)

	// create file in new branch
	sha, _, err := c.createBranch(ctx, owner, repo, baseBranch, headBranch)
	if err != nil {
		return fmt.Errorf("create branch %s from %s / %w", headBranch, baseBranch, err)
	}

	newFile := &github.RepositoryContentFileOptions{
		Message: file.Message,
		Content: file.Content,
		Branch:  github.String(headBranch),
		SHA:     file.SHA,
	}
	if newFile.SHA == nil {
		newFile.SHA = github.String(sha)
	}
	if err := c.patchFile(ctx, owner, repo, filePath, newFile); err != nil {
		return fmt.Errorf("patch file / %w", err)
	}

	// create and merge pr
	number, err := c.createPR(ctx, owner, repo, &github.NewPullRequest{
		Title: github.String(fmt.Sprintf("[ghp] Patch %s", filePath)),
		Head:  github.String(headBranch),
		Base:  github.String(baseBranch),
		Body:  github.String("This PR is automatically created by [ghp]"),
	})
	if err != nil {
		return fmt.Errorf("create PR / %w", err)
	}

	if err := c.mergePR(ctx, owner, repo, number, "by [ghp] [skip ci]", nil); err != nil {
		return fmt.Errorf("merge PR / %w", err)
	}
	return nil
}

func (c *githubClient) createPR(ctx context.Context, owner, repo string, req *github.NewPullRequest) (int, error) {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Create PR #0 in repository %s from %s to %s", repo, req.GetHead(), req.GetBase())
		return 0, nil
	}
	pr, _, err := c.client.PullRequests.Create(ctx, owner, repo, req)
	if err != nil {
		return 0, fmt.Errorf("create PR / %w", err)
	}
	c.log.Infof("Created PR #%d in repository %s from %s to %s", pr.GetNumber(), repo, req.GetHead(), req.GetBase())
	return pr.GetNumber(), nil
}

func (c *githubClient) mergePR(ctx context.Context, owner, repo string, number int, msg string, opt *github.PullRequestOptions) error {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Merge PR #%d in repository %s", number, repo)
		return nil
	}
	_, _, err := c.client.PullRequests.Merge(ctx, owner, repo, number, msg, opt)
	if err != nil {
		return fmt.Errorf("merge PR / %w", err)
	}
	c.log.Infof("Merged PR #%d in repository %s", number, repo)
	return nil
}

func (c *githubClient) createBranch(ctx context.Context, owner, repo, baseBranch, headBranch string) (string, bool, error) {
	if c.conf.DryRun {
		c.log.Infof("[DRY-RUN] Create branch %s in repository %s", headBranch, repo)
		return "", false, nil
	}

	commit, _, err := c.client.Repositories.GetBranch(ctx, owner, repo, baseBranch, 5)
	if err != nil {
		return "", false, fmt.Errorf("get branch / %w", err)
	}

	// get head branch
	headCommit, resp, err := c.client.Repositories.GetBranch(ctx, owner, repo, headBranch, 5)
	if err == nil {
		c.log.Infof("Branch %s already exist in repository %s", headBranch, repo)
		return headCommit.GetCommit().GetSHA(), false, nil
	}
	if resp.StatusCode != http.StatusNotFound {
		return "", false, fmt.Errorf("get branch / %w", err)
	}

	ref, _, err := c.client.Git.CreateRef(ctx, owner, repo, &github.Reference{
		Ref: github.String(fmt.Sprintf("refs/heads/%s", headBranch)),
		Object: &github.GitObject{
			Type: github.String("commit"),
			SHA:  github.String(commit.GetCommit().GetSHA()),
		},
	})
	if err != nil {
		return "", false, fmt.Errorf("create ref / %w", err)
	}

	c.log.Infof("Created branch %s in repository %s", headBranch, repo)
	return ref.GetObject().GetSHA(), true, nil
}

func getMissingCodeowners(current map[string][]string, desired map[string][]string) map[string][]string {
	missing := make(map[string][]string)

	for pattern, owners := range desired {
		if _, ok := current[pattern]; !ok {
			missing[pattern] = owners
			continue
		}
		for _, owner := range owners {
			if !slices.Contains(current[pattern], owner) {
				missing[pattern] = append(missing[pattern], owner)
			}
		}
	}
	return missing
}

func fillCodeowners(raw string, fill map[string][]string) string {
	// remove EOF
	content := strings.TrimSuffix(raw, "\n")
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		pattern := parts[0]
		owners := parts[1:]
		if len(fill[pattern]) == 0 {
			continue
		}
		for _, owner := range fill[pattern] {
			if !slices.Contains(owners, owner) {
				owners = append(owners, owner)
			}
		}
		// remove existing pattern after filling
		delete(fill, pattern)
		lines[i] = fmt.Sprintf("%s %s", pattern, strings.Join(owners, " "))
	}
	for pattern, owners := range fill {
		lines = append(lines, fmt.Sprintf("%s %s", pattern, strings.Join(owners, " ")))
	}
	// add EOF
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func parseRawCodeownerFile(content string) map[string][]string {
	codeowners := make(map[string][]string)
	for _, line := range strings.Split(content, "\n") {
		// split by consecutive spaces or tabs
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		pattern := parts[0]
		owners := parts[1:]
		codeowners[pattern] = append(codeowners[pattern], owners...)
	}
	return codeowners
}

// HasBranch reports whether the branch exists; a 404 means it does not.
func (c *githubClient) HasBranch(ctx context.Context, owner, repo, branch string) (bool, error) {
	_, resp, err := c.client.Repositories.GetBranch(ctx, owner, repo, branch, 0)
	if err == nil {
		return true, nil
	}
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("get branch %s / %w", branch, err)
}
