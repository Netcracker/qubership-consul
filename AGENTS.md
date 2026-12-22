# AGENTS.md

Qubership Consul deploys HashiCorp Consul to Kubernetes/OpenShift: one Helm chart, an ACL
configurator operator, auxiliary Go services, a Python backup daemon and Robot Framework
tests. Architecture, parameters and runbooks are in other documents — see
[Documentation](#documentation).

## Repository Layout

- `/charts/helm/consul-service` — the only Helm chart; CRDs in `crds/`.
- `/acl-configurator/consul-acl-configurator-operator` — Kubebuilder operator for the
  `ConsulACL` and `ConsulKV` CRs (group `netcracker.com`, versions `v1`, `v1alpha1`):
  types in `api/`, reconcilers and envtest tests in `controllers/`.
- `/acl-configurator/rest-acl-configurator`, `/disaster-recovery`, `/remove-tokens` — Go
  modules: REST server that re-applies ACL CRs, DR switchover daemon, ACL token cleanup.
- `/backup-daemon` — Python backup daemon (`scripts/`) on `qubership-backup-daemon-go`.
- `/integration-tests` — Robot suites in `robot/tests/consul/<suite>`; image in `docker/`.

## Compatibility Rules

All changes MUST be backward compatible: every release must upgrade in place from the
previous one. Before writing a change that breaks a rule below, stop and ask the user
for explicit approval.

### CRDs

- Add new functionality through new optional fields. Never rename or remove a field,
  never change its type or meaning, never remove the `v1` or `v1alpha1` version.
- After editing `api/v1` or `api/v1alpha1`, regenerate code and CRDs. Do not use `make`
  in the operator: its tool targets install nothing, so `make generate|manifests` fail.

  ```sh
  cd acl-configurator/consul-acl-configurator-operator
  go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.16.5 \
    object:headerFile=boilerplates/boilerplate.go.txt paths=./...
  go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.16.5 crd:maxDescLen=0 \
    paths=./api/v1 paths=./api/v1alpha1 output:crd:artifacts:config=bin/crd
  ```

  Port the change from `bin/crd/netcracker.com_consul{acls,kvs}.yaml` into
  `charts/helm/consul-service/crds/{consul_acl_configurator_crd,consulkv_crd}.yaml`,
  keeping the `crd/version` annotation and the hand-written `selectableFields`. Bump
  `crd/version` in both and `CRD_VERSION` in the `Makefile`, then delete `bin/`. Pass:
  `diff` of each chart CRD against `bin/crd` shows only `crd/version` and `selectableFields`.

### Helm Chart

- Every new parameter MUST have a default that keeps the current behaviour. Never rename
  or remove a value or change the meaning of its default.
- Add a new parameter to `values.yaml`, `values.schema.json` and
  [docs/public/installation.md](docs/public/installation.md) in the same change.
- Reuse the templates in `templates/_helpers.tpl` for names, images and security contexts.
- Check the upgrade path from the latest release tag:

  ```sh
  T=$(git tag --sort=-v:refname --list '[0-9]*' | head -1)
  git show "$T:charts/helm/consul-service/values.yaml" > /tmp/prev-values.yaml
  helm template consul charts/helm/consul-service -n consul-service -f /tmp/prev-values.yaml > /dev/null
  git diff "$T" -- charts/helm/consul-service/crds | grep '^-[^-]' | grep -v 'crd/version'
  ```

  Pass: `helm template` exits 0 and the last command prints nothing.

## Testing

Run commands from the repository root unless a `cd` is shown. Tools: Go 1.27, Helm 3+,
Python 3.12+ with `ruff` 0.8.6, Docker. In Git Bash on Windows, put `MSYS_NO_PATHCONV=1`
before `docker run` and use `$(pwd -W)` instead of `$PWD`.

### Mandatory – every change must be tested

- Any change in a folder with a Dockerfile must be tested with `docker build`.
- Any reconciler change must be covered with a `controllers/*_test.go` test.
- Robot suites run only against a deployed Consul: the chart runs them as a pod
  (`integrationTests.enabled`, tags from `integrationTests.tags`), CI uses
  `.github/workflows/run_tests.yaml`. Do not create env files or kubeconfigs for them.

### ACL configurator operator

```sh
cd acl-configurator/consul-acl-configurator-operator
go build ./... && GOOS=linux go vet ./...
docker run --rm -v "$PWD:/src" -w /src golang:1.27-alpine sh -c \
  'go install sigs.k8s.io/controller-runtime/tools/setup-envtest@latest &&
   KUBEBUILDER_ASSETS=$(setup-envtest use -p path) go test ./...'
```

Pass: build and vet print nothing, tests print `ok ... /controllers`. The envtest suite
does not compile on Windows.

### Backup daemon

```sh
python -m pip install ruff==0.8.6   # newer ruff adds rules the code does not pass yet
python -m ruff check backup-daemon/scripts
docker build -t consul-backup-daemon:local -f backup-daemon/docker/Dockerfile backup-daemon
docker run --rm -e PYTHONDONTWRITEBYTECODE=1 --entrypoint sh consul-backup-daemon:local \
  -c 'cd $CONSUL_HOME/scripts && python -c "import library, velero_utils, backup, restore"'
```

Pass: `All checks passed!`, the build succeeds, the import prints nothing.

### Helm chart

```sh
helm lint charts/helm/consul-service
helm template consul charts/helm/consul-service -n consul-service > /dev/null
helm template consul charts/helm/consul-service -n consul-service \
  -f charts/helm/consul-service/example.yaml > /dev/null
```

Pass: `0 chart(s) failed`, both renders exit 0, and the only warnings are
`policy/v1beta1 PodDisruptionBudget is deprecated` (Helm 4.2 prints two, Helm 3.7 none).

### Other modules

- `acl-configurator/rest-acl-configurator`, `disaster-recovery`, `remove-tokens`: run
  `GOOS=linux go vet ./...` in the module. Pass: no output.
- Integration tests: `docker build -t consul-integration-tests:local -f
  integration-tests/docker/Dockerfile .` Pass: the build succeeds.

## Documentation

- [Architecture](docs/public/architecture.md), [Installation and parameters](docs/public/installation.md)
- [ACL configurator CRs](docs/public/acl-configurator.md), [Backup daemon](docs/public/backup-daemon.md)
- [Integration tests](integration-tests/README.md), [Contributing](CONTRIBUTING.md) — PR titles follow Conventional Commits

## Generated APM Block

Never edit the lines below the APM marker by hand. Change
`agent-packages/troubleshoot-consul/.apm/instructions/*.instructions.md` and regenerate.
APM does not overwrite a hand-written file, so splice the block. Pass: `git diff AGENTS.md`
changes only the lines below the marker.

```sh
apm install   # also refreshes .claude/, .agents/, .cursor/, .github/instructions/
mv AGENTS.md /tmp/AGENTS.hand.md && apm compile -t agents --force-instructions
{ sed '/^<!-- Generated by APM CLI/,$d' /tmp/AGENTS.hand.md; sed 1d AGENTS.md; } > /tmp/AGENTS.new.md
mv /tmp/AGENTS.new.md AGENTS.md && rm /tmp/AGENTS.hand.md
```

<!-- Generated by APM CLI from distributed .apm/ primitives -->
<!-- Build ID: d3ed51a09617 -->

## Files matching `**/*`

When diagnosing a Consul problem — a degraded or down cluster, no cluster
leader, CPU, memory, or full data volume, a server or client pod that does not
start, ACL reset, a backup daemon failure, or a failed Velero restore —
apply the `troubleshoot-consul` skill.

## Helm chart checks

After changing a Helm chart or its values profiles, run these from the
repository root.

```bash
helm lint charts/helm/consul-service

for chart in charts/helm/consul-service; do
  for profile in "$chart"/value-profiles/*.yaml; do
    helm template test "$chart" -f "$profile" \
      --api-versions networking.k8s.io/v1/Ingress > /dev/null &&
      echo "PASS $profile" || echo "FAIL $profile"
  done
done
```

The lint command must succeed and every profile must print `PASS`.
