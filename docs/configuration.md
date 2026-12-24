# Configuration

The environment holds the token and how to run; the policy file holds what
to patch and how, per repository.
[`examples/gh-patcher.yaml`](../examples/gh-patcher.yaml) shows every field
and pattern; [`gh-patcher.yaml`](../gh-patcher.yaml) is the policy the
scheduled run applies.

## Environment

| Variable | Description | Default |
|----------|-------------|---------|
| `GITHUB_TOKEN` | Personal access token (required) | — |
| `GITHUB_ORG` | Organization to patch | `duynhlab` |
| `CONFIG_FILE` | Policy file | `gh-patcher.yaml` |
| `DRY_RUN` | Log changes without applying them | `true` |
| `CONTINUE_ON_ERROR` | Go on to the next repository when a patcher fails | `true` |
| `REPO_LIST_PER_PAGE` / `REPO_LIST_FROM_PAGE` / `REPO_LIST_TO_PAGE` | Listing pages (`-1` = no limit) | `100` / `1` / `-1` |
| `APP_START_TIMEOUT` / `APP_STOP_TIMEOUT` | Uber FX start and stop timeouts | `1m` |

## Policy file

- A repository is patched when a rule under `repos` matches it and no
  `exclude` pattern does. With no rule, nothing is patched.
- Patterns: an exact name (`pkg`), a glob (`*-service`, `api-?`, `[a-c]*`), or
  a regular expression after `re:` that must match the whole name.
- Settings combine in order: built-in defaults, `defaults`, then every
  matching rule in file order. A rule replaces only the fields it sets; a
  list replaces the earlier list, and `[]` clears it.
- An unknown field, patcher, pattern error or permission fails the run
  before any repository is touched.

| Field | Meaning | Built-in default |
|-------|---------|------------------|
| `exclude` | Patterns of repositories never patched | none |
| `minAge` | Skip repositories created more recently than this | `0s` |
| `statusChecks` | Required checks of the standard ruleset | `["check / Test"]` |
| `devModelStatusChecks` | Checks added to both branch rulesets when the repository has `dev` | `["pr-checks / validate-pr"]` |
| `reviewTeams` / `reviewTeamPermission` | Teams granted on the repository, and their permission (`pull`, `triage`, `push`, `maintain`, `admin`) | none / `push` |
| `api` / `apiTeams` | An API repository: the API ruleset, the teams with `push`, a `CODEOWNERS` PR | `false` / none |
| `patchers` | Map of patcher name to `true`/`false` | all `true` |

Patcher names: `remove-admin-collabs`, `standard-branch-ruleset`,
`release-tag-ruleset`, `api-branch-ruleset`, `add-api-collabs`,
`review-teams` and `codeowners`.
