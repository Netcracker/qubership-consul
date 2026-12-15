# Design: Consul IdP Proxy

This document records the decisions; the normative requirements are in [specs/](specs/).

## Context

- Consul OSS supports the JWT auth method (`/v1/acl/login` with a JWT, validation against a JWKS, binding rules on
  claims), but not the OIDC auth method and not the UI SSO.
- The Consul UI works only with a SecretID in its localStorage; it cannot log in at an IdP.
- The platform IdP is Keycloak 26 (`identity-provider`): issuer `https://<gateway>/auth/realms/<realm>`,
  `--hostname-strict=false` (the `iss` follows the request host), realm roles in `realm_access.roles`, UI clients are
  public PKCE clients.
- The Consul ACL Configurator operator already manages the global JWT auth method `applications-k8s-m2m` at startup and
  applies `ConsulACL` resources.

## Goals

- Per-user Consul tokens for the UI and API users, with the permissions of their IdP roles.
- No change in Consul and no Enterprise features.
- Horizontal scaling and restarts without logging the users out.
- Several IdPs (issuers) for one Consul.
- Zero-configuration deploy on the platform: the defaults work when the UI host and the IdP are standard.

## Non-Goals

See proposal.

## Decisions

### 1. Separate Deployment and Service, not a sidecar

The proxy is its own Deployment with its own Service. The UI Ingress / HTTPRoute point to it; the Consul server Service
(8500/8501) is untouched, so in-cluster clients keep talking to Consul directly with their own tokens.

### 1a. The proxy authenticates only IdP users; everything else is passed through

Services (m2m, `applications-k8s-m2m`) must keep working through the Ingress exactly as before the proxy. The proxy
therefore treats a request as an IdP user request only when it has a session cookie of the proxy or an
`Authorization: Bearer` JWT whose `iss` is a configured issuer. A browser navigation without them is sent to the IdP
login form. Everything else — `X-Consul-Token`, another `Authorization` value (a SecretID, a service account JWT),
`?token=`, `/v1/acl/login` of any method, an API call without credentials — is passed to Consul unchanged (only
`Cookie` is removed), and Consul decides with its ACLs (`default_policy: deny`, the anonymous token has no rights).

Consequence: any valid Consul token works through the Ingress, as before the proxy; the proxy does not restrict which
auth method issued it. A request with expired session cookies is an IdP user request: it gets 401 (API) or the login
form, never an anonymous pass-through.

Rejected: allowing only tokens of `applications-k8s-m2m` (a `token/self` check per request) — stricter, but changes the
behaviour for other existing clients; and a separate Ingress host for the API — exposes the same and needs another host.

### 2. The proxy is the OIDC client (not auth-bff)

The first draft reused Cloud Core auth-bff and a wrapper iframe page.
Dropped: the auth-bff client issues a lightweight access token without roles/`aud`, and the Consul UI cannot run the
login module. The proxy runs the authorization code flow with PKCE S256 itself, as a public client; a client secret is
optional (confidential client).

### 3. Stateless: everything in encrypted cookies

| Cookie | Content | Lifetime |
|---|---|---|
| `consul_idp_session` | subject, username, IdP session id, IdP index, refresh expiry, creation time | refresh expiry or `SESSION_MAX_AGE` |
| `consul_idp_refresh` | IdP refresh token | same |
| `consul_idp_token` | Consul SecretID, AccessorID, expiry | token `ExpirationTime` |
| `consul_idp_login` | state, PKCE verifier, return path, IdP index (`Path=/auth/callback`) | 10 minutes |

AES-256-GCM with a key from HKDF-SHA256(`COOKIE_SECRET`); the cookie name is the AAD; the expiry is inside the
ciphertext. `HttpOnly`, `Secure` for https, `SameSite=Lax` (the IdP redirect is a cross-site navigation). The access JWT
is not stored. Rejected: an in-memory session store (first MVP) — needs sticky sessions, logs users out on restart.

Key source, in this order:

1. `COOKIE_SECRET` / `COOKIE_SECRET_FILE` — from `idpProxy.cookieSecret.existingSecret` or `cookieSecret.value`
   (the chart renders the Secret `<fullname>-idp-proxy-cookie` only for an explicit value);
2. `COOKIE_SECRET_KUBE_NAME` — the default of the chart: the proxy reads the Secret
   `<fullname>-idp-proxy-session-key`; when it does not exist, the proxy creates it with 48 random characters. When two
   replicas start together, the create of the second one gets 409 and it reads the value of the first one. A Secret
   without the key or with a value shorter than 32 characters is an error (the proxy does not overwrite it);
3. nothing — a random key per process with a warning (local runs only).

The proxy calls the API server directly with its service account (`get` on that Secret by `resourceNames`, `create` on
Secrets — Kubernetes RBAC cannot limit `create` by name). The Secret is not managed by Helm: it survives upgrades and
uninstall. Rotation: delete the Secret and restart the proxy pods; all users log in again.

Rejected: generating the key in the chart with `randAlphaNum` + `lookup`. `lookup` is empty under `helm template`,
`--dry-run` and GitOps tools, so every deploy writes a new key into the Secret while the running pods keep the old one
from the env; after a restart of some pods the replicas have different keys and the users are logged out at random.
Also rejected: a mandatory key in values (no zero-configuration deploy).

### 4. Session logic per request (ticket diagram)

1. No session cookie at all → not an IdP user (decision 1a): navigation goes to the login form, the rest is passed
   through. Unreadable session cookies → navigation: 302 `/auth/login?return_to=…`; API: 401.
2. Refresh token expires within `REFRESH_TOKEN_LOGIN_BEFORE` (1m) or the session is older than `SESSION_MAX_AGE` (12h)
   → `/v1/acl/logout` of the cookie token, cookies cleared, treated as no session. No refresh is attempted.
3. Consul token missing or expires within `CONSUL_TOKEN_REFRESH_BEFORE` (2m) → refresh at the IdP → verify the new JWT
   → `/v1/acl/login` → new cookies. Role changes in the IdP apply on every refresh.
4. Otherwise forward with the cookie token.

Errors: `invalid_grant` → end session; Consul denies the login → drop the token cookie, 403; IdP/Consul unavailable with
a still valid token → serve with it; without it → 503. The old Consul token is not revoked on refresh (blocking queries
up to 10 minutes still use it); it expires after `MaxTokenTTL` (15m, set by the operator).

### 5. One JWT auth method per issuer

A Consul JWT auth method has a single `BoundIssuer` and JWKS. Several IdPs therefore mean several methods. The name rule
is shared by the chart (`consul.idpProxy.methodName`), the operator (from `IDP_AUTH_METHODS`) and the proxy
(`config.AuthMethodName`): index 0 → the base name (`platform-idp`), index N → `<base>-N`.

- Lists `oidc.issuer[i]`, `oidc.clientId[i]`, `oidc.internalUrl[i]`, `consul.jwksUrl[i]` are aligned by index;
  `issuer` and `clientId` must have the same length, the other two may be shorter or have empty entries.
- The browser picks the IdP with `/auth/login?idp=N` (default 0); the index goes into the login and session cookies, so
  refresh, logout and `/v1/acl/login` use the same IdP and method. An index that is out of range after a configuration
  change falls back to 0 (its tokens then fail validation and the user logs in again).
- A Bearer client is matched by the unverified `iss` of its JWT; the signature is then checked by that IdP. A JWT of
  another issuer is passed through (decision 1a).
- The binding rules of the IdP roles are repeated for every method.

Rejected: one method per Consul with a list of issuers — not supported by Consul.

### 6. Auth methods are created by the operator, roles by a ConsulACL

- The operator reads `IDP_AUTH_METHODS` (JSON list `{name, jwksUrl, issuer, audiences}`), `IDP_USERNAME_CLAIM`
  (default `preferred_username`) and the CA from `IDP_JWKS_CA_DIR` or `IDP_JWKS_CA_CERT` (shared by all methods). Each method: type `jwt`, `RS256`,
  `ClaimMappings {<usernameClaim>: username}`, `ListClaimMappings {/realm_access/roles: roles}`, `MaxTokenTTL` 15m,
  `BoundAudiences` when set. Create when missing, update when different, otherwise no write. A separate runnable with
  exponential back-off, so an unavailable IdP does not delay `applications-k8s-m2m`. Errors of one method do not stop the
  others (joined error, retried).
- The chart creates the `ConsulACL` `<fullname>-idp-roles` (`explicitName: true`) from `idpProxy.acl.idpRoles`
  (defaults `read: [consul-read]`, `admin: [consul-admin]`; the same defaults apply when the block is missing from the
  supplied values): policy `idp-read-policy` (`key_prefix "" read`), roles `idp-read` and `idp-admin`
  (`global-management`), binding rules `"<role>" in list.roles or …` of each level for every method. An empty list
  skips its level; with both empty no `ConsulACL` is created.

Resolves the earlier open question "A: extend ConsulACL with auth_methods / B: operator-managed global": **B**.

### 7. Chart defaults for the platform

- `idpProxy.enabled: true`, but `consul.idpProxy.enabled` is true only when `publicUrl` is known (`idpProxy.publicUrl`
  or `https://<first host of ui.ingress.hosts>`) and `consulAclConfigurator.enabled` is true. Without a UI address there
  is nothing to log in to, without the operator there are no auth methods and roles; in both cases nothing is deployed
  and the UI stays as it was.
- Default issuer `https://infra-keycloak-ops-idp.${CLOUD_PUBLIC_HOST}` (substituted by the deployment tooling) and
  client `consul-ui` (a placeholder; the proxy logs a warning for it and for an unresolved `${…}`).
- JWKS URL: `consul.jwksUrl[i]`, else `<internalUrl[i] or issuer[i]>/protocol/openid-connect/certs`.
- Audiences: `oidc.audiences` for all methods, else `[clientId[i]]` per method.
- IdP CA: Secret `defaultsslcertificate` with any key names, mounted `optional: true` as a directory into the proxy
  (`OIDC_CA_FILE`) and the operator (`IDP_JWKS_CA_DIR`). Every certificate (PEM or DER) of every key is used: the proxy
  adds them to the system trust store, the operator puts them into `JWKSCACert` as a PEM bundle. Without certificates
  the proxy uses the system trust store alone.
- Consul address: `consul.addr`, else the server Service of the release (https:8501 with the server CA when
  `global.tls.httpsOnly`).

### 8. Security rules

- `state` in the encrypted login cookie, constant-time compare; PKCE S256.
- `return_to` is a local path only (no scheme, no `//`, no `\`, no CR/LF, not `/auth/…`).
- Upstream requests lose `Authorization`, `Cookie`, client `X-Consul-Token` and `?token=`; `Set-Cookie` of Consul is
  dropped.
- CSRF: cookie-authenticated non-GET/HEAD/OPTIONS requests (and `POST /auth/logout`) need `Origin == PUBLIC_URL` origin
  or `Sec-Fetch-Site: same-origin`.
- Consul `403 ACL not found` on a cookie request drops the token cookie (the next request logs in again).
- Logs contain username, subject and AccessorID only.
- Status pages: inline CSS allowed by hash only, `frame-ancestors 'none'`.

## Risks / Trade-offs

0. **Any Consul token works through the Ingress** (decision 1a), including the bootstrap token. The anonymous token
   must stay without rights; check `consul acl token read -id anonymous` on the stands.

1. **Parallel refreshes.** A burst of UI requests at the refresh boundary makes several logins; extra tokens expire
   after `MaxTokenTTL`. Deduplication needs shared state.
2. **Bearer clients without cache**: two Raft writes (login + logout) per request; accepted, API calls through the
   proxy are rare.
3. **IdP revocation** is seen at the next refresh, at most `MaxTokenTTL` later.
4. **`X-Forwarded-*` towards the internal IdP URL** keeps the external `iss`; not checked on a stand.
5. **Lightweight access tokens** without roles make the binding rules miss: 403.
6. **Refresh token rotation** ("Revoke Refresh Token") would make parallel refreshes fail with `invalid_grant`; off on
   the stand.
7. **Read level is KV only.** `idp-read` does not show nodes and services in the UI; decided to keep it so.
8. **Placeholder defaults**: with `ui.ingress.hosts` set and the default client `consul-ui` not created in the IdP,
   the UI becomes unusable after the upgrade until the client exists or `idpProxy.enabled: false` is set.

## Open Questions

- How the IdP is chosen when there are several issuers (today: the first one, `?idp=N` by hand). Kept open until the
  selection rule is known (login page, host, query from the portal, …).

## Closed Questions

- `audiences` per issuer: kept as is. Without `oidc.audiences` every method is bound to its own `clientId[i]`; an
  explicit list is shared, which is acceptable because the signature and `iss` are still checked per IdP.
- A cache for Bearer clients: not needed, the proxy is not expected to get frequent API calls.
- Cookie key rotation: delete the Secret `<fullname>-idp-proxy-session-key` and restart the pods (see decision 3).
