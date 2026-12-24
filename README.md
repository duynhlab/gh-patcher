# gh-patcher

Keeps every repository of a GitHub organization on the same branch
protection, release-tag protection and review policy, from one policy file.

## Why

Organization-wide rulesets need GitHub Enterprise. Without it, each
repository carries its own rulesets and collaborators, set by hand, and they
drift: a new repository starts unprotected, a required check is renamed in
one place, an admin is added for a fix and never removed. gh-patcher writes
the same rules to every repository the policy selects, every night, so the
policy file is the one place they are decided and reviewed.

## Features

- **Branch rulesets**: pull requests with an approval, code-owner review and
  the required checks on the default branch and `dev`; a looser `main`
  ruleset with merge commits only in repositories on the dev/main model.
- **Release-tag ruleset**: a `v*` tag can be created but not moved or
  deleted.
- **Review teams**: grants the teams whose code owners approve, so the author
  is never the only reviewer.
- **Collaborator cleanup**: removes direct admin collaborators.
- **API repositories**: three approvals on `main`, the API teams and a
  `CODEOWNERS` pull request naming them.
- **Per-repository policy**: one YAML file selects repositories by name, glob
  or regular expression and sets the checks, teams and patchers for each.
- **Dry-run by default**: logs every change it would make and makes none.

Details of each ruleset: [docs/rulesets.md](docs/rulesets.md).

## How it works

```mermaid
flowchart LR
    policy[gh-patcher.yaml] --> resolve
    list[List the organization's repositories] --> resolve[Select by the policy<br/>and resolve its settings]
    resolve --> patchers[Run the enabled patchers]
    patchers --> gh[GitHub REST API:<br/>rulesets, teams, collaborators]
```

1. List the organization's repositories and skip the archived ones.
2. Resolve each name against the policy: built-in defaults, then
   `defaults`, then every rule whose pattern matches, in file order. A
   repository no rule matches, or that `exclude` matches, is skipped.
3. Run the patchers the settings enable, in order: remove admin
   collaborators, branch rulesets, release-tag ruleset, API ruleset, API
   teams and `CODEOWNERS`, review teams.
4. Exit 1 if listing or any patch failed, so the scheduled job fails.

## Quick start

Write a policy:

```yaml
# gh-patcher.yaml
exclude: ["*-sandbox"]
defaults:
  reviewTeams: ["platform-team"]
repos:
  - match: ["*-service", "frontend", "pkg"]
  - match: ["payment-service"]
    statusChecks: ["check / Test", "check / Integration Test"]
  - match: ["re:^api-.*$"]
    api: true
    apiTeams: ["team-a"]
```

Preview, then apply:

```bash
go build -o gh-patcher .
export GITHUB_TOKEN=...      # fine-grained token, see docs/operations.md
./gh-patcher                 # dry-run with ./gh-patcher.yaml
DRY_RUN=false ./gh-patcher
```

Every field and pattern is in
[examples/gh-patcher.yaml](examples/gh-patcher.yaml); the environment
variables are in [docs/configuration.md](docs/configuration.md).

## Where it runs

- **GitHub Actions**: `apply-rulesets.yml` applies
  [gh-patcher.yaml](gh-patcher.yaml) to duynhlab every night at 02:00 UTC.
- **Kubernetes**: the Helm chart at `oci://ghcr.io/duynhlab/charts/gh-patcher`
  runs it as a CronJob, with the policy in the chart values.

Setup for both: [docs/operations.md](docs/operations.md). Tests, CI and
releases: [docs/development.md](docs/development.md).
