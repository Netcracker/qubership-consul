# Design

## Context

The `consul-service` chart has 27 `Role`/`ClusterRole` templates. One rule in one of them uses a wildcard.

| Template (`charts/helm/consul-service/templates/`)     | Kind        | Lifecycle                       | Wildcard                                                   |
|--------------------------------------------------------|-------------|---------------------------------|------------------------------------------------------------|
| `consul_acl_configurator/acl-configurator-clusterrole` | ClusterRole | runtime                         | `resources: ['*']` on `consulAclConfigurator.apiGroup`     |
| `auth-method-clusterrole`                              | ClusterRole | runtime                         | none                                                       |
| `client-clusterrole`                                   | ClusterRole | runtime                         | none                                                       |
| `connect-inject-clusterrole`                           | ClusterRole | runtime                         | none                                                       |
| `mesh-gateway-clusterrole`                             | ClusterRole | runtime                         | none                                                       |
| `server-clusterrole`                                   | ClusterRole | runtime                         | none                                                       |
| `sync-catalog-clusterrole`                             | ClusterRole | runtime                         | none                                                       |
| `webhook-cert-manager-clusterrole`                     | ClusterRole | runtime                         | none                                                       |
| `backup-daemon-role`                                   | Role        | runtime                         | none                                                       |
| `client-role`                                          | Role        | runtime                         | none                                                       |
| `connect-inject-leader-election-role`                  | Role        | runtime                         | none                                                       |
| `disaster-recovery/role`                               | Role        | runtime                         | none                                                       |
| `integration_tests/role`                               | Role        | runtime                         | none                                                       |
| `remove_tokens/role`                                   | Role        | runtime                         | none                                                       |
| `scheduler/role`                                       | Role        | runtime                         | none                                                       |
| `server-acl-init-role`                                 | Role        | runtime                         | none                                                       |
| `server-role`                                          | Role        | runtime                         | none                                                       |
| `status-provisioner/status-provisioner-role`           | Role        | runtime                         | none                                                       |
| `server-acl-init-cleanup-role`                         | Role        | regular object, used by a `post-install,post-upgrade` job | none                             |
| `create-federation-secret-role`                        | Role        | hook `post-install,post-upgrade` | none                                                      |
| `pre-deploy/patch-pss-role`                            | Role        | hook `pre-install,pre-upgrade`  | none                                                       |
| `pre-deploy/resource-migrator-rbac`                    | Role        | hook `pre-upgrade`              | none                                                       |
| `pre-deploy/update-resources-role`                     | Role        | hook `pre-upgrade`              | none                                                       |
| `remove_tokens/cleanup-role`                           | Role        | hook `pre-upgrade`              | none                                                       |
| `status-provisioner/status-provisioner-cleanup-role`   | Role        | hook `pre-install,pre-upgrade`  | none                                                       |
| `tls-init-role`                                        | Role        | hook `pre-install,pre-upgrade`  | none                                                       |
| `tls-init-cleanup-role`                                | Role        | hook `pre-delete`               | none                                                       |

The ACL configurator `ClusterRole` is bound to one service account, which both containers of the pod use. On the CR API
group they call:

| Container   | Code                                                      | Resources                                | Verbs                                |
|-------------|-----------------------------------------------------------|------------------------------------------|--------------------------------------|
| operator    | `controllers/consulacl_controller.go`, `util/cr_updater.go` | `consulacls`, `consulacls/status`      | `get`, `list`, `watch`, `update`     |
| operator    | `controllers/consulkv_controller.go`                      | `consulkvs`, `consulkvs/status`          | `get`, `list`, `watch`, `update`     |
| REST server | `rest-acl-configurator/cmd/main.go`                       | `consulacls`                             | `list`, `update`                     |

Finalizers are added and removed by an `update` of the main resource. The CRDs exist only in the `netcracker.com` group.

## Goals / Non-Goals

**Goals:**

- No `*` in any rendered `Role` or `ClusterRole`, without removing a permission that is in use.
- No `statefulsets` and `daemonsets` access for the ACL configurator, which does not use these kinds.
- The installation guide and the restricted-environment examples match the narrowed permissions.

**Non-Goals:**

- Removing other explicit permissions that the code does not use. The same `ClusterRole` grants `apps` `deployments` and
  `replicasets`, and core `pods`, `configmaps`, `services`, `persistentvolumeclaims` and `secrets` cluster-wide, and the Go code of both
  containers makes no direct calls to them. See Follow-ups.
- Replacing the `ClusterRole` with namespaced `Role`s. The operator can watch CRs in all namespaces.
- Completing the deployment-user `Role` for kinds and permissions outside `netcracker.com`.
- Adding a CI job for the wildcard check.

## Decisions

1. **Take the rules from the kubebuilder markers.** The markers, the generated
   `acl-configurator/consul-acl-configurator-operator/config/rbac/role.yaml` and the chart then describe the same access.
   *Alternative:* grant only the verbs called today. Rejected: `create`, `patch` and `delete` are already explicit, and
   removing them is a separate decision with its own regression risk.
2. **Split main resources, `/status` and `/finalizers` into separate rules.** `*` also covers subresources, so
   `/status` must be listed or every status update fails with `forbidden`.
3. **Keep `/finalizers` with `update`.** The operator sets no owner references today, so nothing calls it. It is kept
   for parity with the markers, and it is required on OpenShift (`OwnerReferencesPermissionEnforcement`) if the operator
   starts to own objects. *Alternative:* omit it. Rejected: the chart would differ from the generated role.
4. **Keep `apiGroups` templated** from `consulAclConfigurator.apiGroup`. The value and its default do not change.
5. **The deployment user gets a different list than the operator.**
   - `sitemanagers` is needed because the chart creates a `SiteManager` CR in the same group
     (`global.disasterRecovery.siteManagerApiGroup`) when disaster recovery is enabled. The old wildcard hid this.
   - `consulacls`, `consulkvs` and their `/status` need all seven verbs, because the integration-test `Role` grants them
     and Kubernetes lets a user create a `Role` only with permissions that the user holds.
   - `/finalizers` is not needed: in this mode an administrator creates the `ClusterRole`.
6. **Copy the full rendered rules into the restricted examples**, not only the wildcard line. The deployment always runs
   with `--leader-elect`, so an administrator who applies the current examples does not grant the needed `leases` access.
7. **Check wildcards on parsed YAML, not with `grep`.** A text search over rendered output also matches CRD descriptions
   and does not tell which object a rule belongs to.
8. **Remove `statefulsets` and `daemonsets` from the ACL configurator `ClusterRole` only.** Neither container refers to
   these kinds, and no other pod uses this service account. Consul servers and clients do run as a StatefulSet and a
   DaemonSet, but Helm and other service accounts manage them, so the other roles and the deployment-user `Role` keep
   these resources. This follows the same change in `qubership-kafka`.

## Risks / Trade-offs

- [The code uses a kind that is not listed] → Code search found only `ConsulACL` and `ConsulKV`. Installation, upgrade
  and the `acl_configurator` suite confirm it; the logs of both containers must have no `forbidden`.
- [A deployment user with a role copied from the new guide lacks a permission in the group] → The list is derived from
  the CRs that the chart creates and the `Role`s that it grants, including disaster recovery and integration tests.
- [A new CRD is added to the operator later] → Its resource must be added to the `ClusterRole` explicitly. The
  spec requires the chart to match the markers.

## Migration Plan

No user action is needed. `helm upgrade` patches the `ClusterRole` in place under the same name. `helm rollback` restores
the previous rules. With `global.restrictedEnvironment: true`, an administrator can apply the updated example manifest
at any time.

## Open Questions

None.

## Follow-ups

Out of scope of this change, each needs its own ticket:

- Remove the remaining unused `apps` (`deployments`, `replicasets`) and core rules from the ACL configurator
  `ClusterRole`. They include cluster-wide access to `secrets`, but they are not wildcards.
- Check `GET /reconcile` of the REST server on an environment. It creates `TokenReview` objects, but the chart binds no
  role with `tokenreviews` to its service account. The wildcard never covered this, because it is another API group.
