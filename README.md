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
| `StandardBranchRuleset` | Ruleset `gh-standard-branch-ruleset`: no force-push or deletion, a PR with 1 approval, code-owner review, approval after the last push, resolved threads, and the status checks in `STATUS_CHECK_CONTEXTS`, **strict** (the PR must be up to date with its base). It covers the default branch, `main` and `dev`; in a repository that has a `dev` branch it excludes `main`, which gets the next ruleset instead |
| `MainBranchRuleset` | Only in a repository with a `dev` branch (the dev/main model): ruleset `gh-main-branch-ruleset` on `main` with the same rules but **loose** checks, and **merge commits only**. See [Why main is not strict](#why-main-is-not-strict). In such a repository both branch rulesets also require the checks in `DEV_MODEL_STATUS_CHECK_CONTEXTS` |
| `ReleaseTagRuleset` | Ruleset `gh-release-tag-ruleset` on tags `v*`: a release tag can be created but not moved or deleted; organization admins can bypass it to repair a mis-tag |
| `ApiBranchRuleset` | Ruleset `gh-api-branch-ruleset` on `main` for repositories matching `REPO_API_PATTERN`: 3 approvals |
| `RemoveAdminCollabs` | Removes direct collaborators with admin permission |
| `AddApiCollabs` | Adds the `ADD_API_COLLABS_TEAMS` teams to API repositories and updates `CODEOWNERS` through a PR |
| `ReviewTeams` | Grants the `REVIEW_TEAMS` teams `REVIEW_TEAM_PERMISSION` on every matched repository, so a code owner other than the pull request's author can approve |

A ruleset with the same name is updated; otherwise it is created. Dry-run is
**on by default**: the run logs what it would change and changes nothing.

```mermaid
flowchart TD
    list[List org repositories] --> filter[Skip archived, unmatched,<br/>or younger than REPO_MIN_AGE]
    filter --> each[For each repository]
    each --> api[ApiBranchRuleset]
    api --> std[StandardBranchRuleset]
    std --> mainrs["MainBranchRuleset<br/>(repos with dev)"]
    mainrs --> tag[ReleaseTagRuleset]
    tag --> rm[RemoveAdminCollabs]
    rm --> add[AddApiCollabs]
    add --> review[ReviewTeams]
```

### Why main is not strict

In the dev/main model a PR into `main` is a promotion from `dev` (merge commit) or a
hotfix. Every promotion leaves a merge commit on `main` that `dev` does not have. With
strict checks on `main`, the next promotion would be "out of date", and "Update
branch" would need a direct push to `dev`, which its own ruleset refuses. Every
release would then need an extra `main → dev` sync PR, the back-merge of classic
git-flow.

Strict guards that the merged result was tested with the latest base. Two other
checks guard that for `main`:

- `pr-checks.yml` (gha-workflows) fails a promotion while `main` holds a non-merge
  commit that `dev` lacks, i.e. a hotfix not merged back.
- `build.yml` releases a `v*` tag only by promoting the image of the exact source
  tree already built and tested on a branch; a different tree has no image, so the
  release fails.

The rules themselves are required checks, so a failure blocks the merge rather
than only turning red: `DEV_MODEL_STATUS_CHECK_CONTEXTS` defaults to
`pr-checks / validate-pr`. `main` also allows only merge commits: a squash
promotion would leave a commit on `main` that `dev` never gets.

Rulesets stack and the strictest rule wins, so `main` is **excluded** from the
standard ruleset, not only added to a loose one. A repository without `dev` keeps
`main` strict: there `main` is the trunk that feature PRs merge into.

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
| `DEV_MODEL_STATUS_CHECK_CONTEXTS` | Comma-separated checks added to both branch rulesets in a repository that has `dev` | `pr-checks / validate-pr` |
| `ADD_API_COLLABS_TEAMS` | Comma-separated team slugs for API repositories | `team-a,team-b` |
| `REVIEW_TEAMS` / `REVIEW_TEAM_PERMISSION` | Comma-separated team slugs granted on every matched repository, and their permission | none / `push` |
| `PATCH_RULESET_DISABLED` | Turn off every ruleset patcher | `false` |
| `PATCH_STANDARD_RULESET_DISABLED` / `PATCH_API_RULESET_DISABLED` | Turn off one ruleset patcher | `false` |
| `PATCH_COLLABS_DISABLED` | Turn off every collaborator patcher | `false` |
| `REMOVE_ADMIN_COLLABS_DISABLED` / `ADD_API_COLLABS_DISABLED` / `REVIEW_TEAMS_DISABLED` | Turn off one collaborator patcher | `false` |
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

The chart is published with every release to
`oci://ghcr.io/duynhlab/charts/gh-patcher`; the source is `charts/gh-patcher`.
It runs gh-patcher as a CronJob. Two runs never overlap,
a failed run is not retried until the next schedule, and the pod runs
non-root with a read-only root filesystem and no service account token.

### Install

1. Create the namespace and the token secret. Write the token to the secret
   **without a trailing newline**; with one, every GitHub call fails with
   `invalid header field value for "Authorization"`.

   ```bash
   kubectl create namespace gh-patcher
   printf '%s' "$TOKEN" | kubectl -n gh-patcher create secret generic \
     gh-patcher-token --from-file=GITHUB_TOKEN=/dev/stdin
   ```

2. Install. `DRY_RUN` is `true` by default; start with one repository:

   ```bash
   helm install gh-patcher oci://ghcr.io/duynhlab/charts/gh-patcher \
     --version <chart version> -n gh-patcher \
     --set-string env.REPO_PATTERN='^user-service$'
   ```

3. Run it once now instead of waiting for the schedule, and read the result:

   ```bash
   kubectl -n gh-patcher create job --from=cronjob/gh-patcher try-1
   kubectl -n gh-patcher logs job/try-1 | grep -vE 'DEBUG'
   ```

   Expect `[DRY-RUN] Create/Update ruleset …` for each matched repository
   and a final `Done: N repositories listed`. A run that fails to list the
   repositories, or in which any patcher fails, exits 1, so the Job and the
   workflow run fail.

4. When the dry-run log is right, apply for real and widen the pattern:

   ```bash
   helm upgrade gh-patcher oci://ghcr.io/duynhlab/charts/gh-patcher \
     --version <chart version> -n gh-patcher --reuse-values \
     --set-string env.DRY_RUN=false --set-string env.REPO_PATTERN='.*-service frontend pkg'
   ```

Remove it with `helm uninstall gh-patcher -n gh-patcher`; the token secret
stays until you delete it.

### Chart checks

Every PR runs `ct lint` (helm lint `--strict`, yamllint, and a required
`version` bump in `Chart.yaml` when the chart changes), kubeconform on the
rendered manifests, and the helm-unittest suites in `charts/gh-patcher/tests/`.
Run the tests locally with:

```bash
helm plugin install https://github.com/helm-unittest/helm-unittest.git --version v1.3.0 --verify=false
helm unittest charts/gh-patcher
```

### Chart values

| Value | Default | Purpose |
|-------|---------|---------|
| `schedule` / `timeZone` | `0 2 * * *` / `UTC` | When the CronJob runs |
| `suspend` | `false` | Pause the schedule |
| `image.repository` / `image.tag` | `ghcr.io/duynhlab/gh-patcher/gh-patcher` / `<appVersion>` | Image to run |
| `imagePullSecrets` | `[]` | Pull secrets, for a private registry mirror |
| `token.existingSecret` / `token.key` | `gh-patcher-token` / `GITHUB_TOKEN` | Secret holding the token (required) |
| `env` | `GITHUB_ORG`, `DRY_RUN=true`, `REPO_PATTERN` | Any variable from [Configuration](#configuration); `GITHUB_TOKEN` here is refused |
| `activeDeadlineSeconds` | `900` | Kill a run that hangs |
| `resources` | 10m CPU, 32Mi request, 128Mi limit | Container resources |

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
  ghcr.io/duynhlab/gh-patcher/gh-patcher:<version>
```

Run the tests with `go test ./...` and the linter with `golangci-lint run`
(rules in `.golangci.yml`). Pull requests and pushes to `main` and `dev` run
the shared workflows of `gha-workflows`: `check.yml` (build, race tests and
golangci-lint), `security.yml` (govulncheck), `gitleaks.yml` and
`sonarqube.yml`, which sends the coverage profile to SonarQube Cloud
(`duynhlab_gh-patcher`). Pull requests also lint and test the Helm chart.

## Release

`build.yml` releases through the shared workflows of `gha-workflows`, as
the service repositories do:

- A push to `main` or `dev` builds the image of that source tree for amd64
  and arm64, scans it with Trivy, pushes
  `ghcr.io/duynhlab/gh-patcher/gh-patcher:sha-<short>` and signs it with
  cosign.
- A `v1.2.3` tag builds nothing: it adds `1.2.3` and `1.2` to the image
  already built from the same tree, so tag a commit that has been pushed to
  a branch. Image tags carry no `v` and there is no `latest`.
- The same tag runs GoReleaser (`.goreleaser.yaml`): a GitHub Release with
  `gh-patcher-<version>-<os>-<arch>.tar.gz` for linux and darwin on amd64 and
  arm64, `checksums.txt` and its cosign bundle
  `checksums.txt.sigstore.json`.

The tag also runs `.github/workflows/release-chart.yml`. It fails if
`appVersion` in `Chart.yaml` does not match the tag, waits for the release
image, then pushes the chart to `oci://ghcr.io/duynhlab/charts`. To
republish the chart of an existing tag, run **Release Chart** with that tag.

## Layout

```text
main.go, cmd/            CLI entry point (Cobra)
config/                  environment configuration
internal/app/            Uber FX wiring
internal/repo/           GitHub client (rulesets, collaborators, PRs)
internal/worker/         repository loop and the patchers
charts/gh-patcher/       Helm chart (CronJob); tests/ = helm-unittest suites
pkg/logger/              Zap logger
scripts/                 gh api helpers for inspecting rulesets by hand
docs/api-reference.md    GitHub endpoints each client method calls
```
