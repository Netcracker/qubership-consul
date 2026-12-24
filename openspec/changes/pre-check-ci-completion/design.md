# Design: Package mirror cleanup and Renovate automerge

## Context

Commit `c8e934e` added `APK_REPO`, `PIP_INDEX_URL`, `GOPROXY` and `GOSUMDB` build arguments to the Dockerfiles.
Two files kept a forced repository list (`${APK_REPO:-https://dl-cdn.alpinelinux.org/alpine}/v3.24/...`), so the
Alpine release was hardcoded and a public `dl-cdn` default remained. The approach follows the
`customize-dockerfile-registries` skill and commit `69d77ba` in `qubership-rabbitmq`.

## Decisions

### Scope gate

| Dockerfile                                           | Decision | Reason                                                                     |
| ---------------------------------------------------- | -------- | -------------------------------------------------------------------------- |
| `acl-configurator/consul-acl-configurator-operator/` | In scope | Builds the local Go operator.                                              |
| `acl-configurator/rest-acl-configurator/`            | In scope | Builds the local Go service.                                               |
| `disaster-recovery/docker/`                          | In scope | Builds and tests the local Go manager.                                     |
| `remove-tokens/docker/`                              | In scope | Builds `remove-tokens.go`.                                                 |
| `backup-daemon/docker/`                              | In scope | Installs the local Python scripts from `backup-daemon/scripts/`.           |
| `integration-tests/docker/`                          | In scope | Packages the local Robot suites and `consul_pods_checker.py`.              |
| `acl-configurator/sdk-tool/`                         | Skipped  | `operator-sdk` base plus `microdnf`, no local code. Digest dropped only.   |
| `docker-transfer/`                                   | Skipped  | `FROM scratch` copying charts and docs. No package manager, no digest.     |

### Conditional APK block instead of a forced repository list

The forced `v3.24` lists in `backup-daemon` and `integration-tests` are replaced with the block that reads
`/etc/alpine-release` and only writes `/etc/apk/repositories` when `APK_REPO` is set. Both base images
(`qubership-backup-daemon-go:0.1.28`, `qubership-docker-integration-tests:0.6.5`) are built from
`alpine-minirootfs-3.24.4`, so the default build uses the same release as before.

### Edge upgrade layers stay

The `Upgrade tools from edge` layers use `${APK_REPO:-https://dl-cdn.alpinelinux.org/alpine}/edge`. They exist to
pull CVE fixes, and the base image has no edge repository, so removing the fallback would drop those fixes from a
default build. They already follow `APK_REPO`. The header comment states that the mirror must also serve edge.

### One global `APK_REPO` for multi-stage files

`disaster-recovery` and `remove-tokens` run `apk` in both stages. The default moves to a global
`ARG APK_REPO=""` before the first `FROM`, and each stage re-declares it bare. The acl-configurator files use
`APK_REPO` in the final stage only, so the stage-local declaration stays.

### `GOSUMDB=off` is kept

It was `ENV GOSUMDB=off` before `c8e934e`. Keeping `off` as the default preserves the build. The header documents
that checksum verification is off.

### No `skip-local-build`

Every component in `.qubership/docker-build-config.cfg` builds or packages code from this repository, and
`qubership-consul-transfer` matches `qubership-rabbitmq`, where the transfer image was not marked either. The file
is unchanged. `.github/integration-build.cfg` is only used by `integration-consul-build.yml` and is not changed.

### Tags instead of digests

`FROM` lines keep plain tags. Renovate no longer pins digests (`pinDigests: false`) and does not raise
`digest`/`pinDigest` updates for Docker images, so a tag bump is the only image update.

### Renovate approval

`renovate-approve.yaml` is a `workflow_call` workflow. It reads the pull request commits from the API and approves
only when every commit is authored by `renovate[bot]` and has a verified signature. `platformAutomerge: false` and
`automergeType: pr` let Renovate merge the pull request itself on its next run, with `squash`.

## Risks and trade-offs

- Without digests, a re-pushed tag changes the image without a pull request.
- In `integration-tests`, the base image's own repository list now applies before the edge layer, and it includes
  `edge/testing` (added by the base image for `s5cmd`). Packages from `main` and `community` are unaffected.
- The approval workflow does nothing until a pull-request workflow calls it.

## Migration

None.
