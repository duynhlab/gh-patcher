# Agent notes for gh-patcher

For token setup, the scheduled run, Docker and Kubernetes see [docs/operations.md](docs/operations.md); CI and releases are in [docs/development.md](docs/development.md).

## Purpose

`gh-patcher` is a **CLI** (not an HTTP server). It lists repositories in a GitHub organization, filters them with regexes, then runs a fixed **patcher pipeline** per repo. The word **API** in this repo means the **`GithubClient` Go interface** plus the **GitHub REST API** used via [go-github](https://github.com/google/go-github), not a public HTTP API.

## Repository layout

| Path | Role |
|------|------|
| [main.go](main.go) | Entry point |
| [cmd/root.go](cmd/root.go) | Cobra CLI, wires FX app |
| [internal/app/app.go](internal/app/app.go) | Uber FX: provides `GithubClient`, patchers, supplies `config` |
| [config/config.go](config/config.go) | Runtime configuration from the environment (`caarlos0/env`) |
| [config/policy.go](config/policy.go) | Policy file: patterns, rules, per-repository settings (`Policy.Resolve`) |
| [internal/worker/worker.go](internal/worker/worker.go) | Lists org repos, filters, runs patchers in order |
| [internal/worker/patchers/](internal/worker/patchers/) | Patcher implementations |
| [internal/repo/github.go](internal/repo/github.go) | `GithubClient` implementation and helpers (`patchFileViaPR`, `createBranch`, etc.) |

## Patcher order

The worker runs patchers in this order (see `worker.Start`):

1. `RemoveAdminCollabsPatcher`
2. `StandardBranchRulesetPatcher` (also writes `gh-main-branch-ruleset` when the repository has a `dev` branch)
3. `ReleaseTagRulesetPatcher`
4. `ApiBranchRulesetPatcher`
5. `AddApiCollabsPatcher`
6. `ReviewTeamsPatcher`

Repo selection and settings come from the policy file (`CONFIG_FILE`, default `gh-patcher.yaml`); `examples/gh-patcher.yaml` documents every field and pattern. The worker skips a patcher the resolved settings turn off; `api: true` selects the API ruleset and API collab/CODEOWNERS behavior. A new patcher name must be added to `config.PatcherNames`.

## GithubClient interface

Defined in [internal/repo/github.go](internal/repo/github.go):

- `ListOrgRepos`
- `RemoveAdminCollabs`
- `AddCollabTeam`
- `PatchCodeowners`
- `SetRepoRuleset`
- `HasBranch`

## GithubClient + GitHub REST surface

Implementation touches these **go-github** / REST areas (some calls are only inside private helpers such as `patchFileViaPR` / `createBranch`, not on the interface):

- **Repositories**: `ListByOrg`, `GetBranch`, `GetContents`, `UpdateFile`
- **Rulesets**: `GetAllRulesets`, `CreateRuleset`, `UpdateRuleset`
- **Collaborators**: `ListCollaborators`, `RemoveCollaborator`
- **Teams**: `AddTeamRepoBySlug`
- **Git**: `CreateRef`
- **Pull requests**: `Create`, `Merge`

**API surface table**:

| `GithubClient` method | Role | Primary GitHub API (go-github) |
|----------------------|------|--------------------------------|
| `ListOrgRepos` | Paginate org repos | `Repositories.ListByOrg` |
| `RemoveAdminCollabs` | Drop direct admin users | `ListCollaborators` + `RemoveCollaborator` |
| `SetRepoRuleset` | Create or update a named ruleset | `GetAllRulesets`, then `CreateRuleset` or `UpdateRuleset` |
| `AddCollabTeam` | Grant a team access to a repo | `Teams.AddTeamRepoBySlug` |
| `HasBranch` | Detect the dev/main model (a 404 means no branch) | `Repositories.GetBranch` |
| `PatchCodeowners` | Update `CODEOWNERS` via a PR | `GetContents`, `GetBranch`, `CreateRef`, `UpdateFile`, `PullRequests.Create`, `PullRequests.Merge` |

How a run works (Mermaid): [README.md](README.md#how-it-works); each ruleset: [docs/rulesets.md](docs/rulesets.md).

## Environment variables

See [docs/configuration.md](docs/configuration.md). Critical vars:

- `GITHUB_TOKEN` (required)
- `GITHUB_ORG`
- `DRY_RUN` (defaults to `true` — safe preview)
- `CONFIG_FILE`: the policy file (see [docs/configuration.md](docs/configuration.md#policy-file)). Required check names in `statusChecks` are `{caller job ID} / {reusable job name}`; the GitHub UI displays a longer form with workflow name and event suffix, but the short form is what rulesets match against.
- A failed listing or any failed patch exits 1.

## Safety and operations

- Default **`DRY_RUN=true`**: no writes to GitHub unless explicitly disabled.
- **`RemoveAdminCollabs`** removes **direct** collaborators with **admin** permission (not org owners via team inheritance alone in the same way — it targets direct collabs with admin).
- Scheduled GitHub Actions in this repo should use a **Fine-Grained PAT** stored as **`GH_PATCHER_TOKEN`**, not the default `GITHUB_TOKEN`, so the job can modify other repos in the org.

## Conventions

- Ruleset names: **`gh-standard-branch-ruleset`**, **`gh-main-branch-ruleset`**, **`gh-release-tag-ruleset`** and **`gh-api-branch-ruleset`** (constants in the patchers under `internal/worker/patchers/`).
- Automated PRs and commit messages may use **`[ghp]`**; branches may use **`hotfix/ghp/...`** — see [internal/repo/github.go](internal/repo/github.go).

## Tests

- Patcher tests use a fake `GithubClient` that embeds the interface and overrides only the methods under test.
- `internal/repo/client_test.go` runs the client against an `httptest` server. A call to a route the test did not set fails the test.
- `internal/worker/worker_test.go` runs `worker.Start` through fx and reads the exit code from `app.Wait()`.
- New tests use the standard `testing` package. SonarQube Cloud fails new code below 80% coverage.
