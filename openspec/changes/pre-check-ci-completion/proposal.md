## Why

The Dockerfiles already accept package mirror build arguments, but two of them still force `/etc/apk/repositories`
to a fixed Alpine `v3.24` path, multi-stage files declare `APK_REPO` with a separate default in every stage, and
most files do not document the arguments. Every `FROM` line also pins an `@sha256:` digest, so Renovate raises
digest-only pull requests that add review load without changing the tag.

Renovate pull requests cannot be automerged under the `main` ruleset, which requires an approving review. The same
setup is already used in `qubership-rabbitmq`.

## What Changes

- Dockerfiles in scope (`acl-configurator/consul-acl-configurator-operator`, `acl-configurator/rest-acl-configurator`,
  `backup-daemon`, `disaster-recovery`, `integration-tests`, `remove-tokens`):
  - Replace the forced `v3.24` repository override in `backup-daemon` and `integration-tests` with the standard
    conditional `APK_REPO` block. With `APK_REPO` unset, the base image's repositories apply. Both base images are
    Alpine 3.24, so the release does not change.
  - Declare `APK_REPO=""` once before the first `FROM` and re-declare it bare in each stage that uses it, in
    `disaster-recovery` and `remove-tokens`.
  - Add a header comment describing the mirror arguments and an internal build example.
- Drop `@sha256:` digests from every `FROM` line, including `acl-configurator/sdk-tool`.
- `renovate.json`: add `automergeType: pr`, `automergeStrategy: squash`, `platformAutomerge: false`, a rule
  that sets `pinDigests: false` for Docker images, and a rule that disables `digest` and `pinDigest` updates for
  Docker images. Existing rules and managers stay as they are.
- Add the reusable `.github/workflows/renovate-approve.yaml` workflow, copied from `qubership-rabbitmq`. It approves
  a Renovate pull request only when every commit is authored by `renovate[bot]` and has a verified signature.

**BREAKING:** No.

- A plain `docker build` without arguments behaves as before. The edge upgrade layers and `apk upgrade` layers stay.
- Image names, contexts and platforms in `.qubership/docker-build-config.cfg` are unchanged. No component gets
  `skip-local-build`, because every built image packages code from this repository.

## Capabilities

### New Capabilities

- `dockerfile-package-mirrors`: build-time redirection of APK, pip and Go downloads to internal mirrors, with an
  unchanged default build and base images referenced by tag only.
- `renovate-automerge`: Renovate configuration without digest pinning and an approval workflow that lets Renovate
  automerge its own verified pull requests.

### Modified Capabilities

None.

## Impact

- `acl-configurator/consul-acl-configurator-operator/Dockerfile`, `acl-configurator/rest-acl-configurator/Dockerfile`,
  `acl-configurator/sdk-tool/Dockerfile`, `backup-daemon/docker/Dockerfile`, `disaster-recovery/docker/Dockerfile`,
  `integration-tests/docker/Dockerfile`, `remove-tokens/docker/Dockerfile`.
- `renovate.json`.
- `.github/workflows/renovate-approve.yaml` (new). It must be called from a pull-request build or test workflow
  after the required checks pass. No caller is added in this change.
