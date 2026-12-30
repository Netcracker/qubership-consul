## 1. consul-idp-proxy — core

- [x] 1.1 Configuration from environment variables (`internal/config`), validation of URLs, durations, booleans, `_FILE` secrets
- [x] 1.2 Cookie sealing: AES-256-GCM, HKDF-SHA256 key, cookie name as AAD, expiry inside (`internal/seal`)
- [x] 1.3 OIDC client: discovery with retry, authorization URL with PKCE S256, code exchange, refresh, back-channel logout, JWT verification, `X-Forwarded-*` for the internal URL (`internal/idp`)
- [x] 1.4 Consul client: `/v1/acl/login`, `/v1/acl/logout`, `ErrLoginDenied` (`internal/consul`)
- [x] 1.5 Handlers `/auth/login`, `/auth/callback`, `/auth/logout`, `/auth/session`, `/healthz`, `/` → `/ui/`
- [x] 1.6 Per-request logic `ensure` (refresh TTL → Consul TTL → refresh + login), error handling, no revoke of the old token
- [x] 1.7 Reverse proxy: header/query hygiene, no buffering, `Set-Cookie` dropped, `ACL not found` drops the token cookie
- [x] 1.8 CSRF check for cookie writes and `POST /auth/logout`; safe `return_to`
- [x] 1.9 Bearer clients: one-shot login, forward, logout
- [x] 1.9a Pass-through of non-IdP requests (own `X-Consul-Token`, foreign `Authorization`, `?token=`, API without credentials; native tokens only with 1.9b enabled); tests `TestNonIdPRequestsPassThrough`, `TestExpiredSessionIsNotPassedThrough`
- [x] 1.9b `CONSUL_NATIVE_TOKEN_ENABLED` (default `false`): 401 for native Consul tokens without a session; chart value `idpProxy.nativeTokenEnabled`, schema, docs; test `TestNativeTokenRejectedByDefault`
- [x] 1.10 Status pages with CSP by hash (`page.go`)
- [x] 1.12 Cookie key kept in a Kubernetes Secret created by the proxy (`internal/kube`, `COOKIE_SECRET_KUBE_NAME`), tests for create, reuse, concurrent create, foreign Secret, API error
- [x] 1.11 Dockerfile (tests in the build), `dev/` stand with Keycloak and Consul

> Covers: Native Consul Tokens Are Rejected by Default, Browser Login With Authorization Code and PKCE, Stateless Encrypted Session, Per-Request Session Logic, Login Denied Without a Role, Logout, Bearer Clients, Upstream Request Hygiene, CSRF Protection, Internal IdP URL, Startup, Endpoints and Responses

---

## 2. consul-idp-proxy — single IdP

- [x] 2.1 `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_INTERNAL_URL` as single values; a comma- or space-separated list is a configuration error
- [x] 2.2 One auth method `CONSUL_AUTH_METHOD` in `/v1/acl/login`
- [x] 2.3 Multi-IdP code removed: `Provider` list, `AuthMethodName`, IdP index in the cookies, `/auth/login?idp=N`
- [x] 2.4 Bearer: recognize the IdP token by `iss`, other JWTs are native credentials (see 1.9b)
- [x] 2.5 Startup warnings: placeholder client id, unresolved `${…}`, missing CA file
- [x] 2.6 Tests: `TestBearerIssuer`, `config_test.go` (single IdP, missing settings, lists rejected)

> Covers: Single IdP, Startup, Bearer Clients

---

## 3. ACL Configurator operator

- [x] 3.1 `idpAuthMethodFromEnv` from `IDP_AUTH_METHOD_NAME`, `IDP_JWKS_URL`, `IDP_BOUND_ISSUER`, `IDP_BOUND_AUDIENCES`, username claim and CA
- [x] 3.2 `EnsureIdpAuthMethod`: create / update / no write via `applyAuthMethod`
- [x] 3.3 `EnsureIdpAuthMethodWithRetry` as a separate runnable in `main.go`
- [x] 3.4 Tests: not configured, create, custom claim without CA/audiences, unchanged, changed, missing settings
- [x] 3.5 The comment in `main.go` (`IDP_AUTH_METHOD_NAME`) matches the code again

> Covers: Platform IdP Auth Method

---

## 4. Helm chart

- [x] 4.1 `idp-proxy-deployment.yaml`, `idp-proxy-service.yaml`, `idp-proxy-secret.yaml` (only for an explicit `cookieSecret.value`)
- [x] 4.1a `idp-proxy-rbac.yaml`: ServiceAccount, Role (`get` by name, `create`) and RoleBinding for the proxy-managed key; `lookup` removed
- [x] 4.2 `ui-ingress.yaml`, `ui-httproute.yaml` point to the proxy when it is deployed
- [x] 4.3 Helpers: `publicUrl`, `enabled`, `caSecret`, `jwksUrl`, `boundAudiences`, `roleSelector`, `aclJson`
- [x] 4.4 `idp-proxy-acl.yaml`: `ConsulACL` with the IdP roles, binding rules of the auth method
- [x] 4.4a `idpProxy.acl.idpRoles` restored in values and schema, defaults `consul-read` / `consul-admin` (also when the block is missing)
- [x] 4.5 Operator env `IDP_AUTH_METHOD_NAME`, `IDP_JWKS_URL`, `IDP_BOUND_ISSUER`, `IDP_BOUND_AUDIENCES`, `IDP_USERNAME_CLAIM`, `IDP_JWKS_CA_DIR` (optional Secret)
- [x] 4.6 `values.yaml`, `values.schema.json`: `enabled: false`, string values `oidc.issuer`, `oidc.clientId`, `oidc.internalUrl`, `consul.jwksUrl`, removed `caSecret`, `caSecretKey`
- [x] 4.7 Render fails for a list in these values (schema) and for an empty issuer or client (`required`)
- [x] 4.8 The proxy is not deployed when `consulAclConfigurator.enabled` is false (`consul.idpProxy.enabled`)
- [x] 4.9a `helm lint` / `helm template`: UI host with defaults, operator disabled, default / custom / empty IdP roles
- [ ] 4.9 `helm template` with `enabled: false`

> Covers: Helm Deployment, IdP Roles of the Chart, Chart Settings of the IdP Auth Method

---

## 5. CI and docs

- [x] 5.1 `.qubership/docker-build-config.cfg`, `push.yml`, `clean.yml`
- [x] 5.2 `docs/public/installation.md`: section "Consul IdP Proxy"
- [ ] 5.3 Add the breaking changes to the upgrade notes / release notes
- [x] 5.4 Update `overview.en.md` (was the auth-bff variant), `overview.ru.md` and `summary.*.md` (single IdP, native tokens)

> Covers: CI Image

---

## 6. Verification on a stand

- [x] 6.1 Browser login, `/auth/session`, logout cookies, `/v1/acl/login` with a real Keycloak token (manual auth method)
- [ ] 6.2 Auth method and `ConsulACL` created by the operator from the chart
- [ ] 6.4 Consul token refresh in the browser (~13 min), login form after refresh-token expiry (~29 min idle)
- [ ] 6.5 Consul token revoked after logout (`ACL not found`)
- [ ] 6.6 `oidc.internalUrl` mode: `iss` stays external after refresh
- [ ] 6.7 Several replicas share the session
- [ ] 6.8 `consul-read` and `consul-admin` users get the expected access; a user without the roles gets 403
- [ ] 6.9 CA from `defaultsslcertificate` used by the proxy and Consul
- [ ] 6.12 Default settings: `X-Consul-Token` through the Ingress gets 401, the same call to the Consul server Service works
- [ ] 6.11 With `CONSUL_NATIVE_TOKEN_ENABLED=true`, m2m service through the Ingress: `/v1/acl/login` with `applications-k8s-m2m`, then requests with `X-Consul-Token`; anonymous token without rights
- [ ] 6.10 Key Secret: created by the first replica, the same key on all replicas, kept after a redeploy and a pod restart
