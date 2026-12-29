# Tasks

## 1. ACL configurator ClusterRole

- [x] 1.1 Save the output of `helm template` for the default values, `example.yaml` and each `value-profiles/*.yaml`
  before the change, as the baseline for 4.3
- [x] 1.2 In `charts/helm/consul-service/templates/consul_acl_configurator/acl-configurator-clusterrole.yaml`, replace the
  `resources: ['*']` rule with three rules on `consulAclConfigurator.apiGroup`: `consulacls`, `consulkvs`
  (`get, list, watch, create, update, patch, delete`); `consulacls/status`, `consulkvs/status` (`get, update, patch`);
  `consulacls/finalizers`, `consulkvs/finalizers` (`update`)
- [x] 1.3 Compare the rendered rules with `acl-configurator/consul-acl-configurator-operator/config/rbac/role.yaml`. They
  must be equal for the CR API group
- [x] 1.4 Render with `--set consulAclConfigurator.apiGroup=example.com` and check that the three rules use this group
- [x] 1.5 Remove `statefulsets` and `daemonsets` from the `apps` rule of the same template. Check that the rendered rule
  lists only `deployments` and `replicasets`. Do not change other roles

> Covers: ACL Configurator Custom Resource Access, ACL Configurator Has No Workload or Core Resource Access

---

## 2. Hook and other runtime roles

- [x] 2.1 Check the hook roles listed in `design.md` against the templates: annotations are in place, no `*` in the rules.
  Include `tls-init` and `tls-init-cleanup`, which `values-max.yaml` does not render
- [x] 2.2 Check the remaining runtime roles in the same way. The result is the table in `design.md`

> Covers: No Wildcard RBAC Rules, Hook Roles Reviewed Separately

---

## 3. Documentation

- [x] 3.1 In `docs/public/installation.md`, Deployment Permissions, replace `"*"` in the `netcracker.com` rule with
  `consulacls`, `consulacls/status`, `consulkvs`, `consulkvs/status`, `sitemanagers`. Keep the verbs. Add a note that
  `sitemanagers` is needed only with disaster recovery and that its group follows
  `global.disasterRecovery.siteManagerApiGroup`
- [x] 3.2 In `docs/public/configs/restricted_consul.yaml`, replace the `rules` of the ACL configurator `ClusterRole` with
  the rendered ones, including `leases` and `events`
- [x] 3.3 Do the same in `docs/public/configs/restricted_consul_openshift.yaml`
- [x] 3.4 Check that no RBAC rule in `docs/public` contains `*`, and that both example files parse as YAML

> Covers: Documented Permissions Match the Chart

---

## 4. Local verification

- [x] 4.1 Run the Helm chart checks from `AGENTS.md`: `helm lint`, and `helm template` with the default values and
  `example.yaml`. Render each `value-profiles/*.yaml` as well
- [x] 4.2 Parse every render from 4.1 and fail on any `*` in `apiGroups`, `resources` or `verbs` of a `Role` or
  `ClusterRole`. Before the change, this check reports one rule for the default values, `example.yaml`, `values-max.yaml`
  and `values-saas.yaml`, and none for `values-minimal.yaml`
- [x] 4.3 Compare the renders with the baseline from 1.1. Only the ACL configurator `ClusterRole` may differ,
  apart from the random value that the integration-test Deployment gets on every render
- [x] 4.4 Run the upgrade path check from `AGENTS.md` with the values of the latest release tag
- [ ] 4.5 Run `act` from the repository root and report anything that failed or was not run
- [x] 4.6 Run `openspec validate narrow-chart-rbac-wildcards --strict`

> Covers: No Wildcard RBAC Rules, Existing Permissions Preserved

---

## 5. Environment verification (user or CI)

These tasks need a cluster and are not run locally.

- [ ] 5.1 Install the chart on a clean namespace. `ConsulACL` and `ConsulKV` resources reach a successful status, and the
  logs of both ACL configurator containers have no `forbidden`
- [ ] 5.2 Upgrade an installation of the previous release to this version. The hook jobs succeed and the operator
  reconciles existing resources
- [ ] 5.3 Delete a `ConsulACL` and a `ConsulKV`. Their finalizers are removed and the resources disappear
- [ ] 5.4 Check that `kubectl auth can-i --list` for the ACL configurator service account shows no `*` on `netcracker.com`
- [ ] 5.5 Run the integration tests, including the `acl_configurator` suite, and attach the report to the PR

> Covers: ACL Configurator Custom Resource Access

---

## 6. Remaining unused permissions

Supersedes 1.5, which kept `deployments` and `replicasets`.

- [x] 6.1 Check that neither container of the ACL configurator calls `apps` or core resources other than `events`
- [x] 6.2 Remove the `apps` rule and the core rule (`pods`, `configmaps`, `services`, `persistentvolumeclaims`, `secrets`)
  from `acl-configurator-clusterrole.yaml`, `restricted_consul.yaml` and `restricted_consul_openshift.yaml`
- [x] 6.3 Repeat 4.1-4.4 and 4.6. Only the ACL configurator `ClusterRole` may differ from the previous render
- [ ] 6.4 Repeat section 5 on an environment with the new role

> Covers: ACL Configurator Has No Workload or Core Resource Access, Existing Permissions Preserved
