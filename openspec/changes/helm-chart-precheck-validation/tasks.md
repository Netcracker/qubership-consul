## 1. Helm chart validation

- [x] 1.1 Add `value-profiles/values-minimal.yaml`, `values-max.yaml` and `values-saas.yaml` for `consul-service`
- [x] 1.2 Add the Helm lint and per-profile render commands to `AGENTS.md`
- [x] 1.3 Run the Helm pre-check (lint, per-profile render, `kubeconform`) as part of the build

> Covers: Values Profiles, Pre-check on Build, Local Chart Checks

---

## 2. Pod security context

- [x] 2.1 Rewrite the `server.securityContext` helper to merge the global context, `server.securityContext` and `fsGroup` into one map rendered once
- [x] 2.2 Merge the global context and `client.securityContext` into one map in `client-daemonset.yaml`
- [x] 2.3 Render all profiles before and after the change and confirm the output differs only by removed duplicate keys
- [x] 2.4 Check that the rendered output of every profile has no duplicate keys

> Covers: No Duplicate Keys in Pod Security Context

---

## 3. Image build workflow

- [x] 3.1 Add `build.yml` calling the pinned `docker-buildx.yml` with `config-path` and dispatch inputs
- [x] 3.2 Add `.qubership/docker-build-config.cfg` with the existing components
- [x] 3.3 Remove `dev_build.yml`, `push.yml` and `.github/scripts/matrix.sh`
- [x] 3.4 Point `run_tests.yaml` at `build.yml`
- [x] 3.5 Add the root `.actrc`
- [x] 3.6 Run `act --list` and one local image build, and check the image with `docker image inspect`
- [x] 3.7 Add a `prechecks` job calling the pinned `prechecks.yml` with `skill-paths: agent-packages/troubleshoot-consul/.apm/skills` and `helm-template-extra-args`, and make `multiplatform_build` depend on it via `needs`
- [x] 3.8 Bump the `docker-buildx.yml` pin to the same commit as `prechecks.yml`, and move `helm-template-extra-args` off `multiplatform_build` onto `prechecks`.
- [x] 3.9 Extend the `concurrency` group and `cancel-in-progress` so a repeated push to the same non-main branch cancels its own previous build

> Covers: Shared Build Workflow, Component Configuration, Manual Dispatch Inputs, Dependent Workflows, Local Build with act

---

## 4. Verification

- [x] 4.1 `helm lint` and `helm template` succeed for every profile
- [x] 4.2 The pre-check passes in CI for the pull request
