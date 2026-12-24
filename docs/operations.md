# Operations

## Token

Create a fine-grained personal access token with **Resource owner** set to
the organization and **Repository access** set to all repositories:

- Repository permissions: Administration (read and write), Contents (read and
  write), Pull requests (read and write), Metadata (read)
- Organization permissions: Members (read)

The run reads it from `GITHUB_TOKEN`. The default Actions `GITHUB_TOKEN`
cannot change other repositories, so the scheduled workflow uses a separate
secret (below).

## Scheduled run

`.github/workflows/apply-rulesets.yml` runs every day at 02:00 UTC on
the organization with `DRY_RUN=false` and the policy in `gh-patcher.yaml`. It reads the token from the repository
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

2. Write the policy as chart values, starting with one repository. The
   chart renders `config` into a ConfigMap and points `CONFIG_FILE` at it:

   ```yaml
   # values-policy.yaml
   config:
     defaults:
       reviewTeams: ["platform-team"]
     repos:
       - match: ["user-service"]
   ```

3. Install. `DRY_RUN` is `true` by default:

   ```bash
   helm install gh-patcher oci://ghcr.io/duynhlab/charts/gh-patcher \
     --version <chart version> -n gh-patcher -f values-policy.yaml
   ```

4. Run it once now instead of waiting for the schedule, and read the result:

   ```bash
   kubectl -n gh-patcher create job --from=cronjob/gh-patcher try-1
   kubectl -n gh-patcher logs job/try-1 | grep -vE 'DEBUG'
   ```

   Expect `[DRY-RUN] Create/Update ruleset …` for each matched repository
   and a final `Done: N repositories listed`. A run that fails to list the
   repositories, or in which any patcher fails, exits 1, so the Job and the
   workflow run fail.

5. When the dry-run log is right, widen `repos` in the values file and apply
   for real:

   ```bash
   helm upgrade gh-patcher oci://ghcr.io/duynhlab/charts/gh-patcher \
     --version <chart version> -n gh-patcher -f values-policy.yaml \
     --set-string env.DRY_RUN=false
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
| `env` | `GITHUB_ORG`, `DRY_RUN=true` | Any variable from [Configuration](configuration.md#environment); `GITHUB_TOKEN` and `CONFIG_FILE` here are refused |
| `config` | `repos: []` (patches nothing) | The [policy file](configuration.md#policy-file), rendered into a ConfigMap |
| `activeDeadlineSeconds` | `900` | Kill a run that hangs |
| `resources` | 10m CPU, 32Mi request, 128Mi limit | Container resources |

## Run locally

```bash
go build -o gh-patcher .
export GITHUB_TOKEN=...            # read it from a file, not the shell history
./gh-patcher                       # dry-run with ./gh-patcher.yaml
CONFIG_FILE=my-policy.yaml DRY_RUN=false ./gh-patcher
```

Or from the container image:

```bash
docker run --rm -e GITHUB_TOKEN -e CONFIG_FILE=/policy.yaml \
  -v "$PWD/my-policy.yaml:/policy.yaml:ro" \
  ghcr.io/duynhlab/gh-patcher/gh-patcher:<version>
```
