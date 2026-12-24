# Rulesets and teams

What each patcher writes. A ruleset with the same name is updated;
otherwise it is created.

| Patcher | What it enforces |
|---------|------------------|
| `StandardBranchRuleset` | Ruleset `gh-standard-branch-ruleset`: no force-push or deletion, a PR with 1 approval, code-owner review, approval after the last push, resolved threads, and the status checks in `statusChecks`, **strict** (the PR must be up to date with its base). It covers the default branch, `main` and `dev`; in a repository that has a `dev` branch it excludes `main`, which gets the next ruleset instead |
| `MainBranchRuleset` | Only in a repository with a `dev` branch (the dev/main model): ruleset `gh-main-branch-ruleset` on `main` with the same rules but **loose** checks, and **merge commits only**. See [Why main is not strict](#why-main-is-not-strict). In such a repository both branch rulesets also require the checks in `devModelStatusChecks` |
| `ReleaseTagRuleset` | Ruleset `gh-release-tag-ruleset` on tags `v*`: a release tag can be created but not moved or deleted; organization admins can bypass it to repair a mis-tag |
| `ApiBranchRuleset` | Ruleset `gh-api-branch-ruleset` on `main` for repositories with `api: true`: 3 approvals |
| `RemoveAdminCollabs` | Removes direct collaborators with admin permission |
| `AddApiCollabs` | Adds the `apiTeams` to API repositories and updates `CODEOWNERS` through a PR (patcher `codeowners`) |
| `ReviewTeams` | Grants the `reviewTeams` the `reviewTeamPermission` on the repository, so a code owner other than the pull request's author can approve |

> Rulesets need a public repository on the GitHub Free plan; on a private
> repository the Rulesets API returns 404.

## Why main is not strict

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
than only turning red: `devModelStatusChecks` defaults to
`pr-checks / validate-pr`. `main` also allows only merge commits: a squash
promotion would leave a commit on `main` that `dev` never gets.

Rulesets stack and the strictest rule wins, so `main` is **excluded** from the
standard ruleset, not only added to a loose one. A repository without `dev` keeps
`main` strict: there `main` is the trunk that feature PRs merge into.

> Rulesets need a public repository on the GitHub Free plan; on a private
> repository the Rulesets API returns 404.

## Required status checks

A check from a reusable workflow is matched by
`<caller job id> / <job name>`, for example `check / Test`. The UI adds the
workflow name and event (`Check / check / Test (pull_request)`), but the
ruleset needs the short form. Read the exact name with
`gh pr checks <number> --repo <owner/repo>`. A name that matches no check
blocks every PR on a status that never arrives.
