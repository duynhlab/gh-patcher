# gh-patcher

A CLI tool that batch-applies GitHub repository rulesets and manages collaborators across an entire GitHub organization. Built to compensate for features only available on GitHub Enterprise -- such as org-level ruleset management -- by programmatically enforcing branch protection rules, status checks, and collaborator policies across hundreds of repos.

## How It Works

The tool iterates over every repository in a GitHub org (with pagination), filters them by regex patterns and age, then runs a pipeline of **patchers** on each matching repo:

1. **RemoveAdminCollabs** -- removes direct collaborators with admin permission
2. **StandardBranchRuleset** -- applies branch protection on `main`, `dev`, and the default branch (1 approval, code owner review, status checks)
3. **ApiBranchRuleset** -- stricter rules for API repos (3 approvals, no code owner review)
4. **AddApiCollabs** -- adds teams as collaborators and patches `CODEOWNERS` via automated PR

Dry-run mode is **ON by default** so you can safely preview changes before applying.

### Overview

Architecture at runtime:

```mermaid
flowchart TD
    mainNode[main.go] --> cobraNode[cmd/root Cobra]
    cobraNode --> fxNode[app FX DI]
    fxNode --> cfgNode[config]
    fxNode --> ghClient[repo.GithubClient]
    fxNode --> wrkNode[worker]
    fxNode --> pRemove[RemoveAdminCollabsPatcher]
    fxNode --> pStd[StandardBranchRulesetPatcher]
    fxNode --> pApi[ApiBranchRulesetPatcher]
    fxNode --> pAdd[AddApiCollabsPatcher]
    wrkNode --> ghClient
    wrkNode --> pRemove
    wrkNode --> pStd
    wrkNode --> pApi
    wrkNode --> pAdd
    pRemove --> ghClient
    pStd --> ghClient
    pApi --> ghClient
    pAdd --> ghClient
```

Execution flow for one run:

```mermaid
flowchart TD
    subgraph perRun [Per run]
        listRepos[List org repos] --> filterRepos[Filter by pattern age archived]
        filterRepos --> eachRepo[For each matching repo]
    end
    subgraph perRepo [Per repo patcher pipeline]
        eachRepo --> p1[RemoveAdminCollabs]
        p1 --> p2[StandardBranchRuleset]
        p2 --> p3[ApiBranchRuleset]
        p3 --> p4[AddApiCollabs]
    end
```

How `GithubClient` maps to GitHub (via [go-github](https://github.com/google/go-github)); helpers such as `GetBranch` and `CreateRef` live in `internal/repo/github.go` (for example `patchFileViaPR`) and are not on the public interface:

```mermaid
flowchart LR
    subgraph ghp [gh-patcher]
        iface[GithubClient]
    end
    subgraph rest [GitHub REST surface]
        reposAPI[Repos: ListByOrg GetBranch GetContents UpdateFile]
        rulesAPI[Rulesets: GetAllRulesets CreateRuleset UpdateRuleset]
        collabAPI[Collaborators: ListCollaborators RemoveCollaborator]
        teamsAPI[Teams: AddTeamRepoBySlug]
        gitAPI[Git: CreateRef]
        prAPI[PullRequests: Create Merge]
    end
    iface --> reposAPI
    iface --> rulesAPI
    iface --> collabAPI
    iface --> teamsAPI
    iface --> gitAPI
    iface --> prAPI
```

**GithubClient API surface** (the CLI does not expose an HTTP server; this is the abstraction over GitHub):

| `GithubClient` method | Role | Primary GitHub API (go-github) |
|----------------------|------|--------------------------------|
| `ListOrgRepos` | Paginate org repos | `Repositories.ListByOrg` |
| `RemoveAdminCollabs` | Drop direct admin users | `ListCollaborators` + `RemoveCollaborator` |
| `SetRepoRuleset` | Create or update a named ruleset | `GetAllRulesets`, then `CreateRuleset` or `UpdateRuleset` |
| `AddCollabTeam` | Grant a team access to a repo | `Teams.AddTeamRepoBySlug` |
| `PatchCodeowners` | Update `CODEOWNERS` via a PR | `GetContents`, `GetBranch`, `CreateRef`, `UpdateFile`, `PullRequests.Create`, `PullRequests.Merge` |

## Prerequisites

- Go 1.24+
- podman (optional, for container builds)
- A GitHub Personal Access Token with the right permissions

## GitHub Token Setup

You need a **Fine-Grained Personal Access Token** (recommended) or a Classic PAT.

### Fine-Grained PAT (recommended)

1. Go to [github.com/settings/tokens?type=beta](https://github.com/settings/tokens?type=beta)
2. Click **Generate new token**
3. Set **Resource owner** to your target organization
4. Set **Repository access** to **All repositories** (or select specific ones)
5. Grant these **Repository permissions**:
   - **Administration**: Read and write
   - **Contents**: Read and write
   - **Metadata**: Read-only
   - **Pull requests**: Read and write
6. Grant these **Organization permissions**:
   - **Members**: Read-only
7. Click **Generate token** and copy the value

### Classic PAT

1. Go to [github.com/settings/tokens](https://github.com/settings/tokens)
2. Click **Generate new token (classic)**
3. Select scopes: `repo`, `admin:org` (read), `delete_repo` is NOT needed
4. Generate and copy the token

Store the token securely. You will pass it via the `GITHUB_TOKEN` environment variable.

## Configuration

All configuration is via environment variables. Create a `.env` file or export them directly.

### Required

| Variable | Description | Default |
|----------|-------------|---------|
| `GITHUB_TOKEN` | GitHub Personal Access Token | *(required, no default)* |

### GitHub & App Settings

| Variable | Description | Default |
|----------|-------------|---------|
| `GITHUB_ORG` | Target GitHub organization | `duynhlab` |
| `APP_START_TIMEOUT` | Uber FX start timeout | `1m` |
| `APP_STOP_TIMEOUT` | Uber FX stop timeout | `1m` |

### Repo Filtering

| Variable | Description | Default |
|----------|-------------|---------|
| `REPO_PATTERN` | Regex to include repos (space-separated = OR) | `.*` (all repos) |
| `REPO_API_PATTERN` | Regex for API-specific repos | `my-api-.*` |
| `REPO_EXCLUDE_PATTERN` | Regex to exclude repos | `^$` (none) |
| `REPO_MIN_AGE` | Skip repos newer than this duration | `0s` (apply immediately) |
| `REPO_LIST_PER_PAGE` | Repos per API page | `100` |
| `REPO_LIST_FROM_PAGE` | Start listing from this page | `1` |
| `REPO_LIST_TO_PAGE` | Stop listing at this page (`-1` = no limit) | `-1` |

### Behavior

| Variable | Description | Default |
|----------|-------------|---------|
| `DRY_RUN` | Preview changes without applying them | `true` |
| `CONTINUE_ON_ERROR` | Keep going if a patcher fails on a repo | `true` |

### Patcher Toggles

| Variable | Description | Default |
|----------|-------------|---------|
| `PATCH_RULESET_DISABLED` | Disable all ruleset patchers | `false` |
| `PATCH_STANDARD_RULESET_DISABLED` | Disable standard branch ruleset | `false` |
| `STATUS_CHECK_CONTEXTS` | Comma-separated required status check names for the standard ruleset | `Check / go-check / Test (pull_request)` |
| `PATCH_API_RULESET_DISABLED` | Disable API branch ruleset | `false` |
| `PATCH_COLLABS_DISABLED` | Disable all collaborator patchers | `false` |
| `PATCH_CODEOWNERS_DISABLED` | Disable CODEOWNERS patching | `false` |
| `REMOVE_ADMIN_COLLABS_DISABLED` | Disable admin collaborator removal | `false` |
| `ADD_API_COLLABS_DISABLED` | Disable adding API collaborator teams | `false` |
| `ADD_API_COLLABS_TEAMS` | Comma-separated team slugs to add | `team-a,team-b` |

## Build and Run Locally

```bash
# Build
go build -o gh-patcher .

# Create .env file
cat > .env << 'EOF'
export GITHUB_TOKEN="ghp_your_token_here"
export GITHUB_ORG="your-org"
export REPO_PATTERN="your-repo-.*"
export DRY_RUN="true"
EOF

# Load env and run (dry-run by default)
source .env
./gh-patcher

# When satisfied with the dry-run output, apply for real:
DRY_RUN=false ./gh-patcher
```

## podman

```bash
# Build image
podman build -t gh-patcher .

# Run with env vars
podman run --rm \
  -e GITHUB_TOKEN="ghp_your_token_here" \
  -e GITHUB_ORG="your-org" \
  -e REPO_PATTERN="your-repo-.*" \
  -e DRY_RUN="true" \
  gh-patcher

# Or pass a .env file
podman run --rm --env-file .env gh-patcher
```

## Deploy to Kubernetes

Since this tool runs as a one-shot job (not a long-running service), a **CronJob** is the natural fit. Below is an example manifest:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: gh-patcher-secret
  namespace: default
type: Opaque
stringData:
  GITHUB_TOKEN: "ghp_your_token_here"
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: gh-patcher-config
  namespace: default
data:
  GITHUB_ORG: "your-org"
  REPO_PATTERN: "your-repo-.*"
  REPO_API_PATTERN: "your-api-.*"
  DRY_RUN: "false"
  CONTINUE_ON_ERROR: "true"
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: gh-patcher
  namespace: default
spec:
  schedule: "0 2 * * 1"  # Every Monday at 2:00 AM
  jobTemplate:
    spec:
      template:
        spec:
          containers:
          - name: gh-patcher
            image: gh-patcher:latest
            envFrom:
            - configMapRef:
                name: gh-patcher-config
            - secretRef:
                name: gh-patcher-secret
          restartPolicy: OnFailure
```

To deploy:

```bash
# Build and push the image
podman build -t your-registry/gh-patcher:latest .
podman push your-registry/gh-patcher:latest

# Apply the manifests
kubectl apply -f k8s/

# Run a one-off job immediately (without waiting for the cron schedule)
kubectl create job --from=cronjob/gh-patcher gh-patcher-manual

# Check logs
kubectl logs -f job/gh-patcher-manual
```

## Release

Pushing a version tag triggers GitHub Actions to cross-compile binaries for 4 platforms and create a GitHub Release with the binaries attached.

### Supported platforms

| OS | Architecture | Binary name |
|----|-------------|-------------|
| Linux | amd64 | `gh-patcher-linux-amd64` |
| Linux | arm64 | `gh-patcher-linux-arm64` |
| macOS | amd64 (Intel) | `gh-patcher-darwin-amd64` |
| macOS | arm64 (Apple Silicon) | `gh-patcher-darwin-arm64` |

### Create a release

```bash
# Tag the current commit
git tag v1.0.0

# Push the tag to trigger the release workflow
git push origin v1.0.0
```

The workflow will:
1. Build binaries for all 4 platforms in parallel
2. Build and push a Docker image to **GitHub Container Registry** with two tags (kept in sync on every tag push): `ghcr.io/duynhlab/gh-patcher:<tag>` and `ghcr.io/duynhlab/gh-patcher:latest`
3. Create a GitHub Release at the tag with auto-generated release notes
4. Attach all binaries as downloadable assets

**Release pipeline** (`.github/workflows/release.yml`):

```mermaid
flowchart TD
    tagPush[Push tag v*] --> buildBin[Job build-binaries matrix]
    tagPush --> buildDocker[Job build-docker]
    buildBin --> publishJob[Job publish-release]
    buildDocker --> publishJob
    publishJob --> ghRelease[GitHub Release with binaries]
    buildDocker --> ghcr[Image ghcr.io tags]
```

### Docker image (GHCR)

Every release pushes the image to GHCR with both the version tag and `latest`:

```bash
# Pull by version (recommended for production)
docker pull ghcr.io/duynhlab/gh-patcher:v1.0.0

# Or pull latest
docker pull ghcr.io/duynhlab/gh-patcher:latest
```

### Download a release binary

Once the release is published, users can download the binary directly:

```bash
# Example: download the Linux amd64 binary for v1.0.0
curl -L -o gh-patcher \
  https://github.com/duynhlab/gh-patcher/releases/download/v1.0.0/gh-patcher-linux-amd64
chmod +x gh-patcher
./gh-patcher
```

## Automated Daily Run (GitHub Actions)

The repo includes a scheduled workflow that runs gh-patcher daily to enforce rulesets across all repos in the `duynhlab` org.

### 1. Create a Fine-Grained PAT

1. Go to [github.com/settings/tokens?type=beta](https://github.com/settings/tokens?type=beta)
2. Click **Generate new token**
3. Set **Resource owner** to `duynhlab`
4. Set **Repository access** to **All repositories**
5. Grant **Repository permissions**: Administration (Read and write), Contents (Read and write), Metadata (Read-only), Pull requests (Read and write)
6. Grant **Organization permissions**: Members (Read-only)
7. Generate and copy the token

### 2. Add the token as a repository secret

1. Go to `https://github.com/duynhlab/gh-patcher/settings/secrets/actions`
2. Click **New repository secret**
3. Name: `GH_PATCHER_TOKEN`
4. Value: paste the PAT from step 1

> Do NOT use the default `GITHUB_TOKEN` -- it only has permission within the current repo and cannot create rulesets on other repos in the org.

### 3. How it runs

- **Automatic**: every day at 2:00 AM UTC via cron schedule
- **Manual**: go to Actions > "Apply Rulesets" > "Run workflow", choose dry-run true/false

On **scheduled runs**, `DRY_RUN` defaults to `false` (applies changes). On **manual runs**, you can choose `true` to preview.

### 4. First-time setup (recommended)

```bash
# Trigger a manual dry-run first to verify which repos will be patched
# Go to: Actions > Apply Rulesets > Run workflow > dry_run = true
# Check the logs to confirm the right repos are matched
# Then run again with dry_run = false to apply
```

### 5. Check logs

Go to the **Actions** tab > click the latest "Apply Rulesets" run > click the "Apply Rulesets to duynhlab" job to see detailed logs of which repos were patched and what rulesets were created/updated.

### Important notes

- **GitHub Free plan**: Rulesets are supported for **public repos** on the Free plan. Private repos on Free will return a 404 from the Rulesets API.
- **Status check name**: The standard ruleset requires status checks listed in `STATUS_CHECK_CONTEXTS`. For reusable workflows, GitHub **always** appends the event name as a suffix, so the check name format is `{caller workflow name} / {caller job ID} / {reusable job name} ({event})`. Even if the caller workflow only triggers on `pull_request`, GitHub still appends `(pull_request)`. For example, a caller `name: Check` with job ID `go-check` calling `go-check.yml` (job `name: Test`) produces `Check / go-check / Test (pull_request)`. Check the exact name in your PR's "Checks" tab and set `STATUS_CHECK_CONTEXTS` to match. If the name does not match, PRs will be blocked waiting for a status that never arrives.

## Running Tests

```bash
go test ./... -v
```

## Project Structure

```
.
├── main.go                          # Entry point
├── cmd/root.go                      # Cobra CLI setup
├── config/config.go                 # Environment-based configuration
├── internal/
│   ├── app/app.go                   # Uber FX dependency injection
│   ├── repo/github.go               # GitHub API client (rulesets, collabs, PRs)
│   ├── util/                        # Generic helpers (Ptr, BuildRegexp)
│   └── worker/
│       ├── worker.go                # Main loop: list repos, filter, run patchers
│       └── patchers/                # Patcher implementations (plugin pattern)
│           ├── patchers.go          # Patcher interface
│           ├── standard_branch_ruleset.go
│           ├── api_branch_ruleset.go
│           ├── remove_admin_collab.go
│           └── add_api_collabs.go
├── pkg/logger/                      # Zap-based structured logger
├── podmanfile                       # Multi-stage podman build
└── .github/workflows/
    ├── build.yml                    # Build check on push to main/dev
    ├── check.yml                    # PR checks (build + test)
    ├── release.yml                  # Release binaries + Docker on tag push
    └── apply-rulesets.yml           # Daily scheduled ruleset enforcement
```
