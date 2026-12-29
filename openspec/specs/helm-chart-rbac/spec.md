# helm-chart-rbac Specification

## Purpose
Defines the RBAC that the `consul-service` Helm chart renders for runtime and hook service accounts, and how the
documented permissions relate to it.

## Requirements
### Requirement: No Wildcard RBAC Rules

Every `Role` and `ClusterRole` rendered by the `consul-service` chart SHALL list explicit `apiGroups`, `resources` and
`verbs`. No rule SHALL contain `*` in any of these fields, for any combination of chart feature flags.

#### Scenario: Default values

- **WHEN** the chart is rendered with `helm template` and its default values
- **THEN** no `Role` or `ClusterRole` rule contains `*` in `apiGroups`, `resources` or `verbs`

#### Scenario: Value profiles

- **WHEN** the chart is rendered with `example.yaml` and with each file in `value-profiles/`
- **THEN** no `Role` or `ClusterRole` rule contains `*` in `apiGroups`, `resources` or `verbs`

### Requirement: ACL Configurator Custom Resource Access

The ACL configurator `ClusterRole` SHALL grant on `consulAclConfigurator.apiGroup` exactly:

- `consulacls` and `consulkvs` with `get`, `list`, `watch`, `create`, `update`, `patch`, `delete`;
- `consulacls/status` and `consulkvs/status` with `get`, `update`, `patch`;
- `consulacls/finalizers` and `consulkvs/finalizers` with `update`.

These permissions SHALL equal the `+kubebuilder:rbac` markers of the operator's reconcilers.

#### Scenario: Rendered rules

- **WHEN** the chart is rendered with `consulAclConfigurator.enabled: true` and `global.restrictedEnvironment: false`
- **THEN** the rules for `consulAclConfigurator.apiGroup` contain exactly the resources and verbs above

#### Scenario: Custom API group

- **WHEN** the chart is rendered with `consulAclConfigurator.apiGroup` set to `example.com`
- **THEN** the same resources and verbs are granted on `example.com`, and the `ClusterRole` has no `netcracker.com` rule

#### Scenario: Restricted environment

- **WHEN** the chart is rendered with `global.restrictedEnvironment: true`
- **THEN** the ACL configurator `ClusterRole` and `ClusterRoleBinding` are not rendered

#### Scenario: Operator reconciles with the narrowed role

- **WHEN** the chart is installed, or upgraded from the previous release, with the narrowed `ClusterRole`
- **THEN** `ConsulACL` and `ConsulKV` resources are reconciled, including status updates and finalizer handling
- **AND** the operator log contains no `forbidden` errors

#### Scenario: Other resources of the API group

- **WHEN** the ACL configurator service account requests a resource of `consulAclConfigurator.apiGroup` that is not
  listed above, and no other role grants it
- **THEN** the Kubernetes API denies the request

### Requirement: ACL Configurator Has No Workload or Core Resource Access

The ACL configurator `ClusterRole` SHALL NOT grant any permission on the `apps` API group. On the core API group it SHALL
grant only `create` and `patch` on `events`, because the ACL configurator does not use other core resources.

#### Scenario: Rendered apps and core rules

- **WHEN** the chart is rendered with `consulAclConfigurator.enabled: true` and `global.restrictedEnvironment: false`
- **THEN** the ACL configurator `ClusterRole` has no rule for `apps`
- **AND** its only resource in the core API group is `events` with `create` and `patch`

### Requirement: Existing Permissions Preserved

Except for the ACL configurator rules described above, the change SHALL NOT alter any other rule of the chart, the name of any role, or any chart value.

#### Scenario: Render comparison

- **WHEN** the output of `helm template` before and after the change is compared for the default values and each profile
- **THEN** the only differences are in the custom resource, `apps` and core rules of the ACL configurator `ClusterRole`

### Requirement: Hook Roles Reviewed Separately

Every `Role` with a `helm.sh/hook` annotation SHALL be a separate object from the runtime roles and SHALL list only
explicit permissions.

#### Scenario: Hook roles rendered

- **WHEN** the chart is rendered with values that enable the hook jobs
- **THEN** each hook `Role` has its own name, keeps its `helm.sh/hook` annotation and contains no `*`

### Requirement: Documented Permissions Match the Chart

The installation guide and the example manifests in `docs/public/configs/` SHALL NOT contain wildcard RBAC rules and
SHALL match the custom resource permissions that the chart needs.

#### Scenario: Deployment user role

- **WHEN** a reader follows the Deployment Permissions section of `docs/public/installation.md`
- **THEN** the `netcracker.com` rule lists `consulacls`, `consulacls/status`, `consulkvs`, `consulkvs/status` and
  `sitemanagers` with `create`, `get`, `list`, `patch`, `update`, `watch`, `delete`, and contains no `*`

#### Scenario: Deployment user can grant the chart roles

- **WHEN** the chart is rendered with disaster recovery and integration tests enabled
- **THEN** every permission on `netcracker.com` granted by a rendered `Role` is present in the deployment user role
- **AND** the deployment user role covers every custom resource of `netcracker.com` that the chart creates

#### Scenario: Restricted environment examples

- **WHEN** the ACL configurator `ClusterRole` in `restricted_consul.yaml` or `restricted_consul_openshift.yaml` is
  compared with the one rendered with default values
- **THEN** their `rules` are equal

