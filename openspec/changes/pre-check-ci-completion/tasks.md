## 1. Dockerfile package mirrors

- [x] 1.1 Apply the scope gate to every Dockerfile outside `charts/` and record skipped files with a reason
- [x] 1.2 Replace the forced `v3.24` repository list in `backup-daemon` and `integration-tests` with the conditional `APK_REPO` block
- [x] 1.3 Move the `APK_REPO` default before the first `FROM` in `disaster-recovery` and `remove-tokens` and re-declare it bare in each stage
- [x] 1.4 Add the mirror header comment to the in-scope Dockerfiles that did not have one
- [x] 1.5 Keep CRLF line endings and the existing edge and `apk upgrade` layers

> Covers: Package Mirror Arguments, Unchanged Default Build

---

## 2. Base image references

- [x] 2.1 Drop `@sha256:` digests from every `FROM` line

> Covers: Base Images by Tag

---

## 3. Renovate

- [x] 3.1 Add `automergeType`, `automergeStrategy` and `platformAutomerge` to `renovate.json`
- [x] 3.2 Add the Docker rules for `pinDigests: false` and disabled `digest`/`pinDigest` updates, keeping the existing Go rule and `pipeline_branch` manager
- [x] 3.3 Add `.github/workflows/renovate-approve.yaml`, copied from `qubership-rabbitmq`
- [x] 3.4 Leave `.qubership/docker-build-config.cfg` unchanged, since no component is third-party repackaging

> Covers: No Digest Pinning, Renovate Approval

---

## 4. Verification

- [x] 4.1 `renovate.json` parses as JSON
- [x] 4.2 Confirm the Alpine release of the `backup-daemon` and `integration-tests` base images (3.24)
- [x] 4.3 `openspec validate pre-check-ci-completion --strict`
