# Proposal

Parent change request: JCPR-3505. RBAC wildcard check: SAAS_2026.3_Infra_Delivery_006.

## Why

The ACL configurator `ClusterRole` grants `resources: ['*']` on `consulAclConfigurator.apiGroup` (default
`netcracker.com`). The API group is shared with other Qubership products, so the operator gets full access, in every
namespace, to custom resources that Consul does not own. This breaks least privilege and fails the RBAC wildcard check
required for production. The installation guide asks for the same wildcard for the deployment user, and both example
manifests for restricted environments repeat it.

## What Changes

- `charts/helm/consul-service/templates/consul_acl_configurator/acl-configurator-clusterrole.yaml` (runtime): replace
  `resources: ['*']` with explicit rules:
  - `consulacls`, `consulkvs`: `get`, `list`, `watch`, `create`, `update`, `patch`, `delete` (the verbs granted today);
  - `consulacls/status`, `consulkvs/status`: `get`, `update`, `patch`;
  - `consulacls/finalizers`, `consulkvs/finalizers`: `update`.
- These rules equal the `+kubebuilder:rbac` markers of both reconcilers and the generated `config/rbac/role.yaml`.
- In the same `ClusterRole`, remove the whole `apps` rule (`deployments`, `replicasets`, `statefulsets`, `daemonsets`) and
  the core rule (`pods`, `configmaps`, `services`, `persistentvolumeclaims`, `secrets`). The ACL configurator neither
  creates nor reads these resources. The core `events` rule stays, leader election uses it.
- Hook roles are reviewed separately from runtime roles. None of them has a wildcard, so none changes.
- `docs/public/installation.md`, [Deployment Permissions](../../../../docs/public/installation.md#deployment-permissions):
  replace `resources: "*"` on `netcracker.com` with `consulacls`, `consulacls/status`, `consulkvs`,
  `consulkvs/status` and `sitemanagers`.
- `docs/public/configs/restricted_consul.yaml` and `docs/public/configs/restricted_consul_openshift.yaml`: make the ACL
  configurator `ClusterRole` rules equal to the rendered ones. This removes the wildcard, the `apps` rule and the core
  rule, and adds the `leases` and `events` rules that the chart already has and the examples lack.

**BREAKING:** No. Values, CRDs, role names and images do not change, and the operator keeps every permission it uses.
Installations with `global.restrictedEnvironment: true` use a `ClusterRole` created by an administrator. It keeps
working and can be narrowed with the updated examples.

## Capabilities

### New Capabilities

- `helm-chart-rbac`: the RBAC rendered by the `consul-service` chart for runtime and hook service accounts, without
  wildcards and consistent with the documented permissions.

### Modified Capabilities

None.

## Impact

- Helm: one template, `acl-configurator-clusterrole.yaml`.
- Docs: `docs/public/installation.md` and two files in `docs/public/configs/`.
- Runtime: both containers of the ACL configurator pod, the operator and the REST server, use this `ClusterRole`.
- No change to Go code, CRDs, `values.yaml`, `values.schema.json` or images.
- Consul has no separate RBAC document, so that acceptance criterion does not apply. The runtime and hook roles are
  listed in [design.md](design.md).
