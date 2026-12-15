## Why

Consul OSS has no IdP integration for its UI: the OIDC auth method and the UI SSO login are Enterprise-only. Today the
users of the Consul UI and API share the bootstrap token, so there is neither per-user access nor an audit trail. The
platform already has an IdP (Keycloak, `identity-provider`) whose realm roles describe who may read or administer
Consul. The users must log in at that IdP and get a Consul token with the permissions of their roles, without a change
in Consul itself (ticket CPREQ-9673).

## What Changes

- New component `consul-idp-proxy` (Go, `consul-idp-proxy/`): a stateless reverse proxy in front of the Consul UI and
  HTTP API.
  - Browser login at the IdP with the authorization code flow and PKCE S256; the proxy is a public OIDC client.
  - The IdP access token (JWT) is exchanged for a Consul ACL token through a Consul **JWT auth method**
    (`POST /v1/acl/login`), which exists in OSS. The proxy adds `X-Consul-Token` to every forwarded request.
  - Nothing is kept in memory: the IdP session, the refresh token and the Consul token live in AES-256-GCM encrypted
    `HttpOnly` cookies. Any number of replicas works with a shared cookie key.
  - Per-request session logic of the ticket diagram: refresh token TTL → Consul token TTL → refresh at the IdP +
    `/v1/acl/login`; an expired session sends the user to the IdP login form.
  - Logout (`/auth/logout`) revokes the Consul token and ends the IdP session (back-channel logout).
  - API clients may send `Authorization: Bearer <IdP JWT>`: one-shot login, request, logout; no cache.
  - Requests that are not from IdP users (services with their own Consul token, e.g. from `applications-k8s-m2m`,
    `/v1/acl/login`, foreign `Authorization`) are passed to Consul unchanged, so m2m clients keep working through the
    Ingress as before.
  - **Several IdPs (issuers)**: each issuer has its own client and its own Consul auth method; the browser picks the IdP
    with `/auth/login?idp=N`, a Bearer client is matched by the `iss` claim.
  - Static status pages (signed out, access denied, sign-in failed) with a strict CSP.
- Consul ACL Configurator operator: a startup runnable creates and updates the JWT auth methods of the platform IdPs from
  `IDP_AUTH_METHODS` (a JSON list, one entry per issuer), with retry and back-off, independently of
  `applications-k8s-m2m`.
- Helm chart `consul-service`:
  - `idpProxy` block: Deployment, Service (port 80 → 8080), ServiceAccount + Role for the cookie key (the proxy creates the Secret
    `<fullname>-idp-proxy-session-key` on the first start; the chart does not generate keys),
    `ConsulACL` with the policies, roles and binding rules of the IdP roles.
  - `idpProxy.enabled` is `true` by default, but the proxy is deployed only when the UI address is known
    (`idpProxy.publicUrl` or the first host of `ui.ingress.hosts`) and `consulAclConfigurator.enabled` is `true`.
  - `oidc.issuer`, `oidc.clientId`, `oidc.internalUrl`, `consul.jwksUrl` are lists aligned by index (a single string is
    still accepted).
  - The UI Ingress / HTTPRoute point to the proxy service when the proxy is deployed.
  - The IdP CA is taken from the platform Secret `defaultsslcertificate` (any key names, optional).
  - IdP roles by access level in `idpProxy.acl.idpRoles`, defaults `read: [consul-read]` → Consul role `idp-read`
    (KV read), `admin: [consul-admin]` → `idp-admin` (`global-management`).
- CI: image `qubership-consul-idp-proxy` in `.qubership/docker-build-config.cfg`, `push.yml`, `clean.yml`.
- Docs: section "Consul IdP Proxy" in `docs/public/installation.md`.

**BREAKING:** Yes, for installations that set or rely on the previous `idpProxy` values.

- `idpProxy.enabled` default changes from `false` to `true`. An installation with `ui.ingress.hosts` gets the proxy in
  front of the UI after the upgrade, the UI then requires an IdP login. Set `idpProxy.enabled: false` to keep the old
  behaviour.
- Removed values: `idpProxy.oidc.caSecret`, `idpProxy.oidc.caSecretKey`. The CA comes from `defaultsslcertificate`.
- Operator env: `IDP_AUTH_METHOD_NAME`, `IDP_JWKS_URL`, `IDP_BOUND_ISSUER`, `IDP_BOUND_AUDIENCES` are replaced by
  `IDP_AUTH_METHODS`. The chart sets the new variable; only hand-made deployments of the operator are affected.
- The proxy still accepts the singular `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_INTERNAL_URL`.

## Capabilities

### New Capabilities

- `consul-idp-proxy`: IdP login for the Consul UI and API through a stateless authenticating reverse proxy, its session
  logic, security rules, multi-IdP support and Helm deployment.

### Modified Capabilities

- `consul-acl-auth-method`: the operator also manages the JWT auth methods of the platform IdPs (`IDP_AUTH_METHODS`).

## Non-Goals

- Consul Enterprise OIDC auth method and the built-in UI SSO of Consul.
- Changes in the Consul server Service (port 8500 stays as is).
- Restricting which Consul tokens may be used through the Ingress: non-IdP requests are checked by Consul only.
- A token cache for Bearer clients (see design, open questions).
- A wider read policy for the UI (nodes, services): `idp-read` stays KV read only.

## Impact

- New image and source tree `consul-idp-proxy/`.
- `acl-configurator/consul-acl-configurator-operator`: `controllers/consulacl_controller.go`, `main.go`, tests.
- `charts/helm/consul-service`: `_helpers.tpl`, `idp-proxy-*.yaml`, `ui-ingress.yaml`, `ui-httproute.yaml`,
  `consul_acl_configurator/acl_configurator_deployment.yaml`, `values.yaml`, `values.schema.json`.
- CI workflows and the docker build config.
- `docs/public/installation.md`.
- Platform: an IdP client per issuer (public, PKCE S256, redirect URI `<publicUrl>/auth/callback`), the Secret
  `defaultsslcertificate` with the IdP CA, `consulAclConfigurator.enabled: true` (otherwise the proxy is not deployed).
