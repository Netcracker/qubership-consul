# Specification: consul-idp-proxy

## Overview

`consul-idp-proxy` is a stateless authenticating reverse proxy in front of the Consul UI and HTTP API. Users log in at
the platform IdP; the proxy exchanges the IdP access token for a Consul ACL token through a Consul JWT auth method and
forwards the requests with `X-Consul-Token`. The session is kept in encrypted cookies. One IdP (one issuer and one
client) is supported, with one Consul auth method.

---

## Terminology

- **IdP / issuer** — the OIDC provider (Keycloak realm) identified by its external issuer URL, equal to the `iss` claim
  (`OIDC_ISSUER`, `idpProxy.oidc.issuer`).
- **auth method** — `CONSUL_AUTH_METHOD` / `idpProxy.consul.authMethod`, default `platform-idp`.
- **session cookies** — `consul_idp_session`, `consul_idp_refresh`, `consul_idp_token`.
- **navigation** — a GET/HEAD with `Sec-Fetch-Mode: navigate`, or without that header and with `text/html` in `Accept`.

---

## ADDED Requirements

### Requirement: Browser Login With Authorization Code and PKCE

The proxy SHALL log a browser user in at the IdP with the authorization code flow and PKCE S256, keeping `state`, the
PKCE verifier and the return path in the encrypted cookie `consul_idp_login` (`Path=/auth/callback`,
10 minutes).

#### Scenario: Login started

- **WHEN** a browser requests `GET /auth/login?return_to=/ui/dc1/kv`
- **THEN** the proxy SHALL set `consul_idp_login` and answer 302 to the authorization endpoint of the IdP with
  `response_type=code`, `code_challenge_method=S256` and `redirect_uri=<PUBLIC_URL>/auth/callback`

#### Scenario: Callback with a valid state

- **WHEN** the IdP redirects to `/auth/callback` with a `code` and the `state` of the login cookie
- **THEN** the proxy SHALL exchange the code with the verifier, verify the access token, call `/v1/acl/login` with the
  auth method, set the session cookies, clear the login cookie and answer 302 to the return path

#### Scenario: Callback with a wrong or missing state

- **WHEN** `/auth/callback` is called without the login cookie or with a different `state`
- **THEN** the proxy SHALL answer 400 and SHALL NOT call the IdP or Consul

#### Scenario: Unsafe return path

- **WHEN** `return_to` is absolute, starts with `//`, contains `\` or CR/LF, or starts with `/auth/`
- **THEN** the proxy SHALL use `/ui/` as the return path

---

### Requirement: Stateless Encrypted Session

The proxy SHALL keep no session state in memory. The IdP session data, the refresh token and the Consul token SHALL be
stored in cookies encrypted with AES-256-GCM, with the key derived by HKDF-SHA256 from `COOKIE_SECRET`, the cookie name
as additional data and the expiry inside the ciphertext. The cookies SHALL be `HttpOnly`, `SameSite=Lax`, and `Secure`
when `PUBLIC_URL` is https (overridable by `COOKIE_SECURE`). The IdP access token SHALL NOT be stored.

#### Scenario: Tampered or swapped cookie

- **WHEN** a session cookie is modified, or the value of one cookie is sent under another cookie name
- **THEN** the proxy SHALL treat the session as missing

#### Scenario: Replicas share the session

- **WHEN** two replicas have the same `COOKIE_SECRET`
- **THEN** a session created by one replica SHALL be accepted by the other

#### Scenario: Explicit cookie secret

- **WHEN** `COOKIE_SECRET` (or `COOKIE_SECRET_FILE`) is set
- **THEN** the proxy SHALL use it and SHALL NOT use a Kubernetes Secret; a value shorter than 32 characters SHALL be a
  configuration error

#### Scenario: Key kept in a Kubernetes Secret

- **WHEN** `COOKIE_SECRET` is not set and `COOKIE_SECRET_KUBE_NAME` is
- **THEN** the proxy SHALL read the key `COOKIE_SECRET_KUBE_KEY` (default `cookie-secret`) of that Secret in
  `POD_NAMESPACE` (default: the namespace of the service account), and SHALL create the Secret with a random
  48-character key when it does not exist

#### Scenario: Replicas start together

- **WHEN** the create of the Secret answers 409 because another replica created it
- **THEN** the proxy SHALL read and use the value of that replica

#### Scenario: Foreign Secret

- **WHEN** the Secret exists without the key, or with a value shorter than 32 characters
- **THEN** the proxy SHALL NOT overwrite it and SHALL fail to start after retries

#### Scenario: No source

- **WHEN** neither `COOKIE_SECRET` nor `COOKIE_SECRET_KUBE_NAME` is set
- **THEN** the proxy SHALL start with a random key and log a warning

---

### Requirement: Per-Request Session Logic

For a cookie-authenticated request the proxy SHALL check, in this order, the refresh-token TTL and the Consul-token TTL
before forwarding the request.

#### Scenario: No session, navigation

- **WHEN** a navigation request has no readable session cookies
- **THEN** the proxy SHALL answer 302 to `/auth/login?return_to=<request URI>`

#### Scenario: Expired session, API request

- **WHEN** a non-navigation request carries session cookies of the proxy that cannot be used (unreadable, expired, or
  the refresh token about to expire)
- **THEN** the proxy SHALL answer 401 with `WWW-Authenticate: Bearer realm="consul"` and SHALL NOT call Consul

> A request without any session cookie of the proxy is not an IdP user request; see "Pass-Through of Non-IdP Requests".

#### Scenario: Refresh token about to expire

- **WHEN** the refresh token expires within `REFRESH_TOKEN_LOGIN_BEFORE` (default 1m), or the session is older than
  `SESSION_MAX_AGE` (default 12h)
- **THEN** the proxy SHALL log out the Consul token of the cookie, clear the session cookies and handle the request as
  having no session, without a refresh at the IdP

#### Scenario: Consul token about to expire

- **WHEN** the Consul token cookie is missing or expires within `CONSUL_TOKEN_REFRESH_BEFORE` (default 2m)
- **THEN** the proxy SHALL refresh at the IdP of the session, verify the new access token, call `/v1/acl/login`, set new
  session cookies and forward the request with the new token; the previous Consul token SHALL NOT be revoked

#### Scenario: IdP rejects the refresh

- **WHEN** the IdP answers `invalid_grant`
- **THEN** the proxy SHALL end the session as for an expired refresh token

#### Scenario: Consul denies the login

- **WHEN** `/v1/acl/login` is rejected because no binding rule matches
- **THEN** the proxy SHALL clear the Consul token cookie and answer 403

#### Scenario: IdP or Consul unavailable

- **WHEN** the refresh fails for another reason and the current Consul token is still valid
- **THEN** the proxy SHALL forward the request with the current token and log a warning
- **WHEN** there is no valid Consul token
- **THEN** the proxy SHALL answer 503

#### Scenario: Token deleted in Consul

- **WHEN** Consul answers 403 with `ACL not found` to a cookie-authenticated request
- **THEN** the proxy SHALL pass the response and expire the Consul token cookie

---

### Requirement: Login Denied Without a Role

When Consul rejects the login at the callback, the proxy SHALL end the IdP session and show an "Access denied" page
with status 403, so that the user can log in as another user.

#### Scenario: User without a mapped role

- **WHEN** a user whose token has neither `consul-read` nor `consul-admin` completes the IdP login
- **THEN** the proxy SHALL call the IdP logout with the refresh token, clear the cookies and answer 403

---

### Requirement: Logout

`GET` or `POST /auth/logout` SHALL log out the Consul token of the cookie, perform a back-channel logout at the IdP of
the session with the refresh token, clear the session cookies and show the "signed out" page. Failures of the Consul or
IdP logout SHALL be logged and SHALL NOT keep the cookies. A `POST` SHALL be same-origin.

#### Scenario: Logout ends the IdP session

- **WHEN** a logged-in user opens `/auth/logout`
- **THEN** the next `/auth/login` SHALL show the IdP login form again

---

### Requirement: Bearer Clients

A request with `Authorization: Bearer <JWT>` whose `iss` claim equals the configured issuer SHALL be served without
cookies: the JWT SHALL be verified by the IdP; the proxy SHALL log in to Consul with the auth method, forward
the request and log the token out after the response. Any other `Authorization` value is a
native Consul token (see "Native Consul Tokens Are Rejected by Default").

#### Scenario: Valid token

- **WHEN** an API client sends a valid JWT of the issuer
- **THEN** the proxy SHALL call `/v1/acl/login` with the auth method and forward the request

#### Scenario: Invalid token

- **WHEN** the `iss` of the JWT is the configured issuer and the signature, `exp` or `aud` check fails
- **THEN** the proxy SHALL answer 401 with `error="invalid_token"` and SHALL NOT call Consul

---

### Requirement: Native Consul Tokens Are Rejected by Default

A native Consul token is a client's own credential: `X-Consul-Token`, an `Authorization` value that is not a JWT of the
configured issuer, or the `token` query parameter. When `CONSUL_NATIVE_TOKEN_ENABLED` is not `true` (default `false`),
the proxy SHALL answer a request with a native token and no session cookie with 401 and SHALL NOT call Consul. The chart
SHALL set the variable from the value `idpProxy.nativeTokenEnabled`.

#### Scenario: Native token with the default settings

- **WHEN** a client sends a native token in any of the three forms without a session cookie
- **THEN** the proxy SHALL answer 401 and Consul SHALL NOT receive the request

#### Scenario: Native tokens enabled

- **WHEN** `CONSUL_NATIVE_TOKEN_ENABLED` is `true` and a client sends a native token without a session cookie
- **THEN** the request SHALL be passed to Consul unchanged

#### Scenario: Native token together with an IdP Bearer

- **WHEN** a client without a session cookie sends a valid IdP JWT in `Authorization: Bearer` and also `X-Consul-Token`
- **THEN** the request SHALL be served as a Bearer client in both modes, and Consul SHALL NOT receive the client's
  `X-Consul-Token`

#### Scenario: Direct call inside the cluster

- **WHEN** a service calls the Consul server Service (8500/8501) with its own token
- **THEN** the request SHALL NOT go through the proxy and the flag SHALL NOT affect it

---

### Requirement: Pass-Through of Non-IdP Requests

The proxy authenticates only the users of the IdP. A request SHALL be passed to Consul unchanged, except that the
`Cookie` header is removed, when it carries no session cookie of the proxy, no `Authorization: Bearer` JWT of the
configured issuer, and either has a native Consul token while `CONSUL_NATIVE_TOKEN_ENABLED` is `true`, or has no
credentials and is not a browser navigation. Consul then decides with its ACLs (`default_policy: deny`), as without
the proxy. With the flag enabled this keeps the services that log in with `applications-k8s-m2m` (or any other auth
method) working through the Ingress without a change. The proxy SHALL NOT log in to Consul for such a request.

#### Scenario: m2m service with its own token

- **WHEN** native tokens are enabled and a service sends `X-Consul-Token: <token from applications-k8s-m2m>` without cookies
- **THEN** Consul SHALL receive the request with that token

#### Scenario: m2m login through the Ingress

- **WHEN** a service sends `POST /v1/acl/login` with `AuthMethod: applications-k8s-m2m` and its service account JWT
- **THEN** the request and the response of Consul SHALL be passed unchanged

#### Scenario: Foreign Bearer

- **WHEN** native tokens are enabled and `Authorization: Bearer` carries a Consul SecretID or a JWT of an issuer that is not configured
- **THEN** the header SHALL reach Consul unchanged

#### Scenario: No credentials

- **WHEN** an API request has no credentials and no session cookie
- **THEN** it SHALL reach Consul without a token (the anonymous token)

#### Scenario: Browser without a session

- **WHEN** a browser navigation has no credentials and no session cookie
- **THEN** the proxy SHALL redirect it to `/auth/login` and SHALL NOT pass it through

---

### Requirement: Upstream Request Hygiene

For requests of IdP users (session or IdP Bearer) the proxy SHALL remove `Authorization`, `Cookie`, a client
`X-Consul-Token` and the `token` query parameter from the forwarded request, set `X-Consul-Token` to the session or Bearer token, drop `Set-Cookie` from Consul responses, and
SHALL NOT buffer responses (blocking queries).

#### Scenario: Client tries its own token

- **WHEN** a logged-in browser sends `X-Consul-Token: <other>` or `?token=<other>`
- **THEN** Consul SHALL receive only the token of the session

---

### Requirement: CSRF Protection

A cookie-authenticated request with a method other than GET, HEAD or OPTIONS SHALL be forwarded only when `Origin`
equals the origin of `PUBLIC_URL`, or, without `Origin`, when `Sec-Fetch-Site` is `same-origin`.

#### Scenario: Cross-origin write

- **WHEN** a `PUT /v1/kv/x` with session cookies has `Origin: https://evil.example`
- **THEN** the proxy SHALL answer 403 and SHALL NOT call Consul

---

### Requirement: Single IdP

The proxy SHALL work with exactly one IdP: one issuer, one client and one Consul auth method.

- `OIDC_ISSUER` and `OIDC_CLIENT_ID` SHALL be required; `OIDC_INTERNAL_URL` is optional.
- Each of them SHALL take a single value: a value with a comma or a space SHALL be a configuration error.
- A trailing `/` of `OIDC_ISSUER` and `OIDC_INTERNAL_URL` SHALL be dropped; both SHALL be absolute URLs.

#### Scenario: One IdP configured

- **WHEN** `OIDC_ISSUER`, `OIDC_CLIENT_ID` and optionally `OIDC_INTERNAL_URL` are set
- **THEN** the proxy SHALL use that IdP for login, callback, refresh, logout and Bearer clients, and the auth method
  `CONSUL_AUTH_METHOD` for `/v1/acl/login`

#### Scenario: List instead of a value

- **WHEN** `OIDC_ISSUER`, `OIDC_CLIENT_ID` or `OIDC_INTERNAL_URL` holds several comma- or space-separated values
- **THEN** the proxy SHALL fail at startup with a configuration error

#### Scenario: Missing settings

- **WHEN** `OIDC_ISSUER` or `OIDC_CLIENT_ID` is empty, or the issuer is not an absolute URL
- **THEN** the proxy SHALL fail at startup with a configuration error

---

### Requirement: Internal IdP URL

When an internal URL is set for the IdP, the proxy SHALL send discovery, token, JWKS and logout requests to it with
`X-Forwarded-Host`, `X-Forwarded-Proto` and `X-Forwarded-Port` of the external issuer, so that the issuer of the tokens
stays external. The browser SHALL still be redirected to the external authorization endpoint.

#### Scenario: Refresh via the internal URL

- **WHEN** `OIDC_INTERNAL_URL` is set
- **THEN** the token request SHALL go to the internal host with `X-Forwarded-Host` equal to the external issuer host

---

### Requirement: Startup

The proxy SHALL retry the OIDC discovery of the IdP (30 attempts, 2 s apart) and fail when it does not succeed. It SHALL
log a warning when the client id is the chart placeholder `consul-ui`, when the issuer contains an unresolved `${`, when
TLS verification is disabled, and when `OIDC_CA_FILE` does not exist or holds no certificates (the system trust store
is then used). `OIDC_CA_FILE` MAY be a file or a directory; every certificate (PEM or DER) of every non-hidden file SHALL
be added to the system trust store, and files without certificates SHALL be ignored with a warning.

#### Scenario: Missing CA

- **WHEN** `OIDC_CA_FILE=/etc/idp-proxy/oidc-ca` and the optional Secret is not mounted
- **THEN** the proxy SHALL start with the system trust store

#### Scenario: Any key names

- **WHEN** the Secret has the keys `secret-cert-00.cer` and `secret-cert-01.cer`
- **THEN** the proxy SHALL trust the certificates of both

---

### Requirement: Endpoints and Responses

| Path | Behaviour |
|---|---|
| `GET /healthz` | 200 |
| `GET /` | 302 `/ui/` |
| `GET /auth/login[?return_to=…]` | start the login |
| `GET /auth/callback` | finish the login |
| `GET`/`POST /auth/logout` | logout; other methods 405 |
| `GET /auth/session` | JSON state of the session, runs the per-request logic |
| any other path | forwarded to Consul after authentication |

Errors of the proxy SHALL be `text/plain` for API paths and small HTML pages for the login flow. The HTML pages SHALL
carry a CSP that allows only their stylesheet by hash and `frame-ancestors 'none'`. Logs SHALL NOT contain JWTs, refresh
tokens or SecretIDs.

#### Scenario: Consul unreachable

- **WHEN** the upstream request fails
- **THEN** the proxy SHALL answer 502

---

### Requirement: Helm Deployment

The `consul-service` chart SHALL deploy the proxy (Deployment, Service `<fullname>-idp-proxy` port 80 → 8080, cookie
Secret) when `idpProxy.enabled` is true (default `false`), `consulAclConfigurator.enabled` is true and the public URL
is known: `idpProxy.publicUrl`, or `https://` + the first host of `ui.ingress.hosts`. Otherwise it SHALL deploy none
of the proxy resources, no `ConsulACL` of the IdP roles and no `IDP_*` variable of the operator, and SHALL leave the
UI routing unchanged.

#### Scenario: Default values

- **WHEN** `idpProxy` has its defaults, with or without a UI host
- **THEN** nothing of the proxy SHALL be rendered

#### Scenario: Enabled with a UI host

- **WHEN** `ui.ingress.hosts: [{host: consul.example}]` and `idpProxy.enabled: true`
- **THEN** the proxy SHALL be deployed with `PUBLIC_URL=https://consul.example`, and the UI Ingress / HTTPRoute SHALL
  point to `<fullname>-idp-proxy:80` over plain HTTP

#### Scenario: No UI address

- **WHEN** `idpProxy.enabled: true` and neither `idpProxy.publicUrl` nor `ui.ingress.hosts` is set
- **THEN** no proxy resource, no `ConsulACL` of the IdP roles and no `IDP_*` variable of the operator SHALL be rendered

#### Scenario: ACL Configurator disabled

- **WHEN** `idpProxy.enabled: true`, `consulAclConfigurator.enabled: false` and a UI host is set
- **THEN** nothing of the proxy SHALL be rendered, and the UI Ingress / HTTPRoute SHALL point to the Consul UI service

#### Scenario: Disabled

- **WHEN** `idpProxy.enabled: false`
- **THEN** nothing of the proxy SHALL be rendered

#### Scenario: Single values

- **WHEN** `oidc.issuer`, `oidc.clientId`, `oidc.internalUrl` or `consul.jwksUrl` is set
- **THEN** the values schema SHALL accept only a string; a list SHALL fail the render, and an empty `issuer` or
  `clientId` SHALL fail the render with a `required` error

#### Scenario: Cookie key by default

- **WHEN** `cookieSecret.existingSecret` and `cookieSecret.value` are empty
- **THEN** the chart SHALL NOT render a cookie Secret and SHALL NOT use `lookup`; it SHALL set
  `COOKIE_SECRET_KUBE_NAME=<fullname>-idp-proxy-session-key` and `POD_NAMESPACE`, and render the ServiceAccount
  `<fullname>-idp-proxy`, a Role with `get` on that Secret (by `resourceNames`) and `create` on Secrets, and its
  RoleBinding

#### Scenario: Explicit cookie key

- **WHEN** `cookieSecret.value` is set (at least 32 characters, otherwise the render fails) or `cookieSecret.existingSecret`
- **THEN** the chart SHALL pass it as `COOKIE_SECRET` through `secretKeyRef` (the Secret `<fullname>-idp-proxy-cookie`
  for a value) and SHALL NOT render the Role and RoleBinding

#### Scenario: IdP CA

- **THEN** the chart SHALL mount the Secret `defaultsslcertificate` (all keys) with `optional: true` at
  `/etc/idp-proxy/oidc-ca` and set `OIDC_CA_FILE` to the directory

#### Scenario: Consul address

- **WHEN** `idpProxy.consul.addr` is empty
- **THEN** `CONSUL_ADDR` SHALL be the server Service of the release, https on 8501 with the server CA when
  `global.tls.enabled` and `global.tls.httpsOnly`, otherwise http on 8500

---

### Requirement: IdP Roles of the Chart

When the proxy is deployed, the chart SHALL create the `ConsulACL` `<fullname>-idp-roles` with `explicitName: true` from
`idpProxy.acl.idpRoles.read` (default `["consul-read"]`) and `idpProxy.acl.idpRoles.admin` (default `["consul-admin"]`).
The same defaults SHALL apply when `idpProxy.acl.idpRoles` is missing from the supplied values. For a non-empty list:

- read: policy `idp-read-policy` (`key_prefix "" { policy = "read" }`), role `idp-read` with it, and a binding rule
  `idp-read` of the auth method;
- admin: role `idp-admin` with `global-management`, and a binding rule `idp-admin` of the auth method;
- the selector of a rule SHALL be `"<r1>" in list.roles or "<r2>" in list.roles …` over the roles of the list.

An empty list SHALL NOT create its level; with both lists empty no `ConsulACL` SHALL be created.

#### Scenario: Default roles

- **WHEN** `idpProxy.acl.idpRoles` has its defaults
- **THEN** the binding rules SHALL have the selectors `"consul-read" in list.roles` and `"consul-admin" in list.roles`

#### Scenario: Custom roles

- **WHEN** `idpProxy.acl.idpRoles.read: [r1, r2]` and `admin: []`
- **THEN** only the read level SHALL be created, with the selector `"r1" in list.roles or "r2" in list.roles`

#### Scenario: Auth method of the rules

- **WHEN** `idpProxy.consul.authMethod` has its default
- **THEN** the `ConsulACL` SHALL contain two binding rules, both with `AuthMethod: platform-idp`

---

### Requirement: CI Image

The image `qubership-consul-idp-proxy` SHALL be built from `consul-idp-proxy/docker/Dockerfile` (unit tests run during
the build) by the dev build when a path under `consul-idp-proxy` changes, and cleaned by the clean workflow.

#### Scenario: Change in the proxy sources

- **WHEN** a push changes a file under `consul-idp-proxy/`
- **THEN** the dev build SHALL build and push `qubership-consul-idp-proxy` with the branch tag
