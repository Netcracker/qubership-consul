# Specification: ci-image-build

## Overview

Defines how container images are built and published from this repository, and how they are built locally.

## ADDED Requirements

### Requirement: Shared Build Workflow

Images SHALL be built by `.github/workflows/build.yml`, which calls
`Netcracker/platform-ci-toolkit/.github/workflows/docker-buildx.yml`. The call SHALL be pinned to a full commit SHA.
The caller SHALL grant only `contents: read` and `packages: write`, and the workflow SHALL declare
`permissions: contents: read` at the top level.

`build.yml` SHALL also declare a `prechecks` job calling `Netcracker/platform-ci-toolkit/.github/workflows/prechecks.yml`,
pinned to the same commit SHA as `docker-buildx.yml`, with `skill-paths: agent-packages/troubleshoot-consul/.apm/skills`
and `helm-template-extra-args: "--api-versions networking.k8s.io/v1/Ingress"`. `multiplatform_build` SHALL declare
`needs: prechecks` and SHALL NOT run until `prechecks` succeeds, and SHALL NOT itself declare
`helm-template-extra-args`, since `docker-buildx.yml` at this pin does not accept it.

A pull-request run and a push to any branch other than `main` SHALL share a concurrency group keyed on
`github.ref`, with `cancel-in-progress` enabled, so that a new run cancels the previous run sharing that group. A
push to `main`, a release, and a `workflow_dispatch` run SHALL each use a concurrency group unique to that run and
SHALL NOT be cancelled by another run. A branch-deletion push event SHALL NOT be grouped or cancelled as a build
push.

The repository SHALL NOT contain `dev_build.yml`, `push.yml` or `.github/scripts/matrix.sh`.

#### Scenario: Push or pull request

- **WHEN** a push or pull request changes paths outside the ignored documentation and agent paths
- **THEN** `build.yml` starts and builds the components whose `changeset` matches the changed files

#### Scenario: Documentation-only change

- **WHEN** a push changes only paths listed in `paths-ignore`
- **THEN** `build.yml` does not start

#### Scenario: Prechecks gate the build

- **WHEN** `build.yml` runs
- **THEN** `multiplatform_build` waits for `prechecks` to succeed before building any component

#### Scenario: Prechecks failure blocks the build

- **WHEN** the `prechecks` job fails
- **THEN** `multiplatform_build` does not run

#### Scenario: Second push to a feature branch

- **WHEN** a branch other than `main` is pushed to while a build for that branch is still running
- **THEN** the earlier build is cancelled and the new one proceeds

#### Scenario: Push to main is never cancelled

- **WHEN** a push to `main` triggers a build while another run is in progress
- **THEN** the `main` build runs to completion and is not cancelled

#### Scenario: Branch deletion does not cancel a build

- **WHEN** a branch is deleted
- **THEN** the resulting push event does not cancel or share a group with a build for that ref

### Requirement: Component Configuration

The components SHALL be defined in `.qubership/docker-build-config.cfg`. Each component SHALL name its image,
Dockerfile, build context and the `changeset` paths that trigger a rebuild. Image names, Dockerfiles, contexts and
platforms SHALL stay the same as before the migration.

#### Scenario: Component rebuilt on its own change

- **WHEN** a file under a component's `changeset` path changes
- **THEN** that component is built

### Requirement: Manual Dispatch Inputs

`build.yml` SHALL accept `workflow_dispatch` inputs `publish_docker`, `dry-run`, `tags` and `replace-symbol` and
SHALL forward them to the shared workflow. A dispatch with `dry-run` true SHALL NOT publish images.

#### Scenario: Dry run

- **WHEN** the workflow is dispatched with `dry-run` true
- **THEN** images are built and nothing is pushed to the registry

### Requirement: Dependent Workflows

Workflows that wait for the image build SHALL reference `build.yml`.

#### Scenario: Tests wait for the build

- **WHEN** `run_tests.yaml` waits for the image workflow
- **THEN** it waits for `build.yml`

### Requirement: Local Build with act

The repository SHALL contain a root `.actrc` selecting `.github/workflows/build.yml`, the job `multiplatform_build`,
the runner architecture `linux/amd64` and an Ubuntu runner image. Running `act` from the repository root SHALL build
the affected components as local `linux/amd64` images and SHALL NOT log in to or push to a registry.

#### Scenario: Run act

- **WHEN** a developer runs `act` from the repository root with Docker available
- **THEN** the changed components are built and loaded into the local Docker daemon
