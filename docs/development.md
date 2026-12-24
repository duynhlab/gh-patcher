# Development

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
config/                  environment and policy file
internal/app/            Uber FX wiring
internal/repo/           GitHub client (rulesets, collaborators, PRs)
internal/worker/         repository loop and the patchers
charts/gh-patcher/       Helm chart (CronJob); tests/ = helm-unittest suites
pkg/logger/              Zap logger
scripts/                 gh api helpers for inspecting rulesets by hand
docs/                    rulesets, configuration, operations, development
```
