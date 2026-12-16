# Design: Helm chart pre-check and shared image build

## Context

The chart `charts/helm/consul-service` is rendered from Go templates. Helm treats helper output as text, so two
helpers or values that emit the same key produce a map with duplicate keys. Helm does not report it. Kubernetes
keeps the last value. `kubeconform` parses the output strictly and fails with `key "..." already set in map`.

Image builds were split between `dev_build.yml` (selective builds for pushes and pull requests) and `push.yml`
(release and manual dispatch, static matrix) with a `matrix.sh` helper. Both are replaced by the shared workflow.

## Decisions

### Run the pre-check inside the shared prechecks workflow

At the pinned toolkit commit, the Helm pre-check (`helm lint`, `helm template`, `kubeconform`) is a job inside
the reusable `prechecks.yml`, not inside `docker-buildx.yml` — the toolkit moved it there at the same commit that
added `prechecks.yml` itself. Calling `prechecks` from `build.yml` avoids a separate `helm-precheck.yaml` and
keeps one definition of the check across repositories. `helm-template-extra-args: "--api-versions
networking.k8s.io/v1/Ingress"` is passed to `prechecks`, not to `multiplatform_build`, so the Ingress templates
render; passing it to `multiplatform_build` instead fails the workflow outright, since `docker-buildx.yml` at
this pin does not declare that input (see Risks). The alternative, a standalone workflow, would duplicate
toolkit logic.

### Three values profiles

`values-minimal.yaml` covers the smallest valid install, `values-max.yaml` enables as many components as the
chart allows (OpenShift platform), and `values-saas.yaml` covers the SaaS shape. Every profile is rendered
and validated, so a template defect behind a feature flag is caught by at least one of them.

### Build `securityContext` as one map instead of concatenating text

Old behaviour: output of `consul.globalPodSecurityContext`, then `.Values.<component>.securityContext`, then
`fsGroup`, concatenated as text. Keys such as `runAsUser`, `runAsGroup` and `fsGroup` can occur in more than one of
these sources.

New behaviour: the global context is parsed with `fromYaml`, the component settings are laid over it with
`mergeOverwrite`, `fsGroup` is set when `INFRA_CONSUL_FS_GROUP` is defined and cloud integration is enabled, and the
result is rendered once with `toYaml`. Precedence is unchanged (global, then component, then `fsGroup`), so the
resolved values are the same. Only the duplicate keys disappear.

Alternative considered: delete the repeated keys from the defaults. Rejected because defaults such as
`fsGroup: 1000` are the only source when cloud integration is off, and removing them would change behaviour.

### Pin the reusable workflow to a commit SHA

The caller pins `docker-buildx.yml` to a full SHA, so that a change in the toolkit cannot alter this repository's
build unnoticed. The caller grants only `contents: read` and `packages: write`. `multiplatform_build` also carries
`needs: prechecks`, where `prechecks` calls `Netcracker/platform-ci-toolkit/.github/workflows/prechecks.yml` with
`skill-paths: agent-packages/troubleshoot-consul/.apm/skills`, pinned to the same toolkit commit as
`docker-buildx.yml` so the two shared workflows this repository calls stay on one known-good revision.

The build's `concurrency` group and `cancel-in-progress` were also widened to match: previously only a
pull-request run got a group keyed on its ref, so a new push to the PR cancelled its own previous build, while
every plain branch push fell into a group keyed on the unique `run_id` and never cancelled anything. Now a push to
any branch other than `main`, excluding a branch-deletion event, also gets a group keyed on its ref with
`cancel-in-progress` enabled — the same treatment a PR already got. A push to `main`, a release, and a
`workflow_dispatch` run keep the unique-per-run group and are never cancelled, because those builds must run to
completion and publish.

### Local execution with `act`

`.actrc` selects `build.yml`, the `multiplatform_build` job, `linux/amd64` and a runner image. The shared workflow
detects `env.ACT`, builds changed components for AMD64, loads images locally and skips registry login and push.

## Risks and trade-offs

- The pre-check now runs on every build, including builds that do not touch the chart, so a chart defect can
  fail an unrelated change.
- Image selection moves from repository scripts to the toolkit. Component `changeset` entries in
  `.qubership/docker-build-config.cfg` must list every path that influences an image, otherwise it is not rebuilt.
- The `kubeconform` schemas are those bundled in the pre-check image. Custom resources without a schema are
  skipped, so they are not validated.

## Migration

No action is needed for deployments. Anything outside this repository that referenced `dev_build.yml` or
`push.yml` by name must be updated to `build.yml`.
