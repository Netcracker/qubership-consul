# Specification: helm-chart-validation

## Overview

Defines how the `consul-service` Helm chart is validated automatically and the rendering guarantees the chart
gives.

## ADDED Requirements

### Requirement: Values Profiles

The chart SHALL provide values profiles in `charts/helm/consul-service/value-profiles/`: `values-minimal.yaml`,
`values-max.yaml` and `values-saas.yaml`. Each profile SHALL render with `helm template` without errors.

`values-minimal.yaml` SHALL render the minimum set of chart resources: only the components the chart needs to run,
with every optional component disabled. `values-max.yaml` SHALL render the maximum set of chart resources: every
optional component the chart supports, enabled together. The minimal render SHALL be a subset of the max render in
resource kinds.

#### Scenario: Minimal profile renders the minimum

- **WHEN** `helm template` is run with `values-minimal.yaml`
- **THEN** the output contains only the required resources and none of the optional components

#### Scenario: Max profile renders the maximum

- **WHEN** `helm template` is run with `values-max.yaml`
- **THEN** the output contains the resources of every optional component, including those absent from the
  minimal render

#### Scenario: Every profile renders

- **WHEN** `helm template` is run for each file in `value-profiles/`
- **THEN** each run exits with status 0

### Requirement: Pre-check on Build

The build workflow SHALL run a Helm pre-check on every chart. The pre-check SHALL run `helm lint`, render the chart
with every profile in `value-profiles/`, and validate the rendered manifests with `kubeconform`. A failure of any
step SHALL fail the build.

#### Scenario: Invalid manifest fails the build

- **WHEN** a template renders a manifest that does not match its Kubernetes schema
- **THEN** the pre-check fails and the build is reported as failed

#### Scenario: Ingress templates render

- **WHEN** the pre-check renders the chart
- **THEN** the API version `networking.k8s.io/v1/Ingress` is available, so Ingress templates are rendered and
  validated

### Requirement: Local Chart Checks

`AGENTS.md` SHALL document the commands that lint the chart and render it for every profile, so the same checks can
be run locally before a pull request.

#### Scenario: Local check matches CI

- **WHEN** a contributor runs the documented commands
- **THEN** `helm lint` succeeds and every profile prints `PASS`

### Requirement: No Duplicate Keys in Pod Security Context

The `securityContext` rendered for the Consul server StatefulSet and the Consul client DaemonSet SHALL contain each
key at most once. Values SHALL be resolved in this order, later sources winning: the global pod security context,
the component `securityContext` value, and `fsGroup` from `INFRA_CONSUL_FS_GROUP`.

`fsGroup` from `INFRA_CONSUL_FS_GROUP` SHALL apply to the server only when the value is defined and
`global.cloudIntegrationEnabled` is true.

#### Scenario: Global and component settings overlap

- **WHEN** both the global context and `server.securityContext` define `runAsUser`
- **THEN** the rendered server `securityContext` contains `runAsUser` once, with the value from
  `server.securityContext`

#### Scenario: fsGroup from the platform

- **WHEN** `INFRA_CONSUL_FS_GROUP` is defined and `global.cloudIntegrationEnabled` is true
- **THEN** the rendered server `securityContext` contains `fsGroup` once, with the value of
  `INFRA_CONSUL_FS_GROUP`

#### Scenario: fsGroup without cloud integration

- **WHEN** `global.cloudIntegrationEnabled` is false
- **THEN** `fsGroup` is taken from `server.securityContext` and is not overridden

#### Scenario: Output is unchanged apart from duplicates

- **WHEN** the chart is rendered with any profile before and after the change
- **THEN** every resolved `securityContext` value is the same, and only repeated keys are removed
