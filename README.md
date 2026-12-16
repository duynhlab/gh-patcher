# gh-patcher

A CLI that applies the same repository rulesets and collaborator policy to
every matching repository in a GitHub organization. Organization-level
rulesets need GitHub Enterprise; gh-patcher sets the rulesets on each
repository instead, through the REST API.

## How it works

It lists the organization's repositories page by page, skips archived ones
and ones that do not match the filters, then runs each patcher on every
remaining repository:

| Patcher | What it enforces |
|---------|------------------|
| `StandardBranchRuleset` | Ruleset `gh-standard-branch-ruleset` on the default branch, `main` and `dev`: no force-push or deletion, a PR with 1 approval, code-owner review, approval after the last push, resolved threads, and the status checks in `STATUS_CHECK_CONTEXTS` |
| `ApiBranchRuleset` | Ruleset `gh-api-branch-ruleset` on `main` for repositories matching `REPO_API_PATTERN`: 3 approvals |
| `RemoveAdminCollabs` | Removes direct collaborators with admin permission |
| `AddApiCollabs` | Adds the `ADD_API_COLLABS_TEAMS` teams to API repositories and updates `CODEOWNERS` through a PR |

A ruleset with the same name is updated; otherwise it is created. Dry-run is
**on by default**: the run logs what it would change and changes nothing.

```mermaid
flowchart TD
    list[List org repositories] --> filter[Skip archived, unmatched,<br/>or younger than REPO_MIN_AGE]
    filter --> each[For each repository]
    each --> api[ApiBranchRuleset]
    api --> std[StandardBranchRuleset]
    std --> rm[RemoveAdminCollabs]
    rm --> add[AddApiCollabs]
```

The GitHub calls behind each step are listed in
[docs/api-reference.md](docs/api-reference.md).

> Rulesets need a public repository on the GitHub Free plan; on a private
> repository the Rulesets API returns 404.

## Required status checks

A check from a reusable workflow is matched by
`<caller job id> / <job name>`, for example `check / Test`. The UI adds the
workflow name and event (`Check / check / Test (pull_request)`), but the
ruleset needs the short form. Read the exact name with
`gh pr checks <number> --repo <owner/repo>`. A name that matches no check
blocks every PR on a status that never arrives.

## Token

Create a fine-grained personal access token with **Resource owner** set to
the organization and **Repository access** set to all repositories:

- Repository permissions: Administration (read and write), Contents (read and
  write), Pull requests (read and write), Metadata (read)
- Organization permissions: Members (read)

The run reads it from `GITHUB_TOKEN`. The default Actions `GITHUB_TOKEN`
cannot change other repositories, so the scheduled workflow uses a separate
secret (below).

## Configuration

Everything is set through environment variables.

| Variable | Description | Default |
|----------|-------------|---------|
| `GITHUB_TOKEN` | Personal access token (required) | — |
| `GITHUB_ORG` | Organization to patch | `duynhlab` |
| `DRY_RUN` | Log changes without applying them | `true` |
| `CONTINUE_ON_ERROR` | Go on to the next repository when a patcher fails | `true` |
| `REPO_PATTERN` | Regexes of repositories to include (space-separated, OR) | `.*` |
| `REPO_EXCLUDE_PATTERN` | Regex of repositories to skip | `^$` |
| `REPO_API_PATTERN` | Regex of API repositories | `my-api-.*` |
| `REPO_MIN_AGE` | Skip repositories created more recently than this | `0s` |
| `REPO_LIST_PER_PAGE` / `REPO_LIST_FROM_PAGE` / `REPO_LIST_TO_PAGE` | Listing pages (`-1` = no limit) | `100` / `1` / `-1` |
| `STATUS_CHECK_CONTEXTS` | Comma-separated required checks for the standard ruleset | `check / Test` |
| `ADD_API_COLLABS_TEAMS` | Comma-separated team slugs for API repositories | `team-a,team-b` |
| `PATCH_RULESET_DISABLED` | Turn off both ruleset patchers | `false` |
| `PATCH_STANDARD_RULESET_DISABLED` / `PATCH_API_RULESET_DISABLED` | Turn off one ruleset patcher | `false` |
| `PATCH_COLLABS_DISABLED` | Turn off both collaborator patchers | `false` |
| `REMOVE_ADMIN_COLLABS_DISABLED` / `ADD_API_COLLABS_DISABLED` | Turn off one collaborator patcher | `false` |
| `PATCH_CODEOWNERS_DISABLED` | Skip the `CODEOWNERS` PR | `false` |
| `APP_START_TIMEOUT` / `APP_STOP_TIMEOUT` | Uber FX start and stop timeouts | `1m` |

## Scheduled run

`.github/workflows/apply-rulesets.yml` runs every day at 02:00 UTC on
the organization with `DRY_RUN=false`. It reads the token from the repository
secret `GH_PATCHER_TOKEN`.

To check a change before it applies, run **Actions → Apply Rulesets → Run
workflow** with `dry_run = true` and read the `[DRY-RUN] Create/Update
ruleset …` lines in the job log, then run it again with `dry_run = false`.

## Deploy to Kubernetes

`charts/gh-patcher` runs it as a CronJob (`concurrencyPolicy: Forbid`,
non-root, read-only root filesystem, no retry inside a run). Create the token
secret first (no trailing newline), then install with `DRY_RUN=true`, which is
the chart default:

```bash
kubectl create namespace gh-patcher
printf '%s' "$TOKEN" | kubectl -n gh-patcher create secret generic \
  gh-patcher-token --from-file=GITHUB_TOKEN=/dev/stdin
helm install gh-patcher charts/gh-patcher -n gh-patcher \
  --set-string env.REPO_PATTERN='^user-service$'
kubectl -n gh-patcher create job --from=cronjob/gh-patcher try-1
kubectl -n gh-patcher logs -f job/try-1        # expect [DRY-RUN] lines
```

When the log is right, set `env.DRY_RUN=false`. A failed run still ends the
Job as `Complete` (gh-patcher exits 0, issue #31), so read the log, not the
Job status.

## Run locally

```bash
go build -o gh-patcher .
export GITHUB_TOKEN=...            # read it from a file, not the shell history
REPO_PATTERN='^user-service$' ./gh-patcher          # dry-run
REPO_PATTERN='^user-service$' DRY_RUN=false ./gh-patcher
```

Or from the container image:

```bash
docker run --rm -e GITHUB_TOKEN -e REPO_PATTERN='^user-service$' \
  ghcr.io/duynhlab/gh-patcher:<version>
```

Run the tests with `go test ./...`.

## Release

Pushing a `v*` tag runs `.github/workflows/release.yml`. It builds binaries
for linux and darwin on amd64 and arm64, pushes
`ghcr.io/duynhlab/gh-patcher:<tag>` (and `latest`), and creates a GitHub
Release with the binaries attached.

## Layout

```text
main.go, cmd/            CLI entry point (Cobra)
config/                  environment configuration
internal/app/            Uber FX wiring
internal/repo/           GitHub client (rulesets, collaborators, PRs)
internal/worker/         repository loop and the patchers
charts/gh-patcher/       Helm chart (CronJob)
pkg/logger/              Zap logger
scripts/                 gh api helpers for inspecting rulesets by hand
docs/api-reference.md    GitHub endpoints each client method calls
```
