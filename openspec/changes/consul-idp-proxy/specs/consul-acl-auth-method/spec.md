# Delta: consul-acl-auth-method

## ADDED Requirements

### Requirement: Platform IdP Auth Methods

The operator SHALL create and update the JWT auth methods of the platform IdPs at startup when `IDP_AUTH_METHODS` is
set, and SHALL NOT manage them when it is empty.

`IDP_AUTH_METHODS` is a JSON list of `{name, jwksUrl, issuer, audiences}`; `name`, `jwksUrl` and `issuer` are required.
`IDP_USERNAME_CLAIM` (default `preferred_username`) and the CA bundle apply to all methods. Each method SHALL be:

- type `jwt`, description "Auth method of the platform IdP for the Consul UI users", `MaxTokenTTL` 15 minutes;
- config `JWKSURL`, `BoundIssuer`, `JWTSupportedAlgs: [RS256]`, `ClaimMappings {<usernameClaim>: username}`,
  `ListClaimMappings {/realm_access/roles: roles}`, `BoundAudiences` when `audiences` is not empty, `JWKSCACert` when
  the CA is set.

The methods SHALL be ensured by a runnable separate from `applications-k8s-m2m`, retried with exponential back-off
(starting at 1 s and doubling while it is below 5 minutes) until all of them succeed or the operator stops.

#### Scenario: Not configured

- **WHEN** `IDP_AUTH_METHODS` is empty
- **THEN** the operator SHALL NOT read, create or update any IdP auth method

#### Scenario: Created

- **WHEN** a configured method does not exist in Consul
- **THEN** the operator SHALL create it

#### Scenario: Unchanged

- **WHEN** the method in Consul has the same type, description, `MaxTokenTTL` and config values set by the operator
- **THEN** the operator SHALL NOT write it

#### Scenario: Changed

- **WHEN** one of these values differs
- **THEN** the operator SHALL update the method

#### Scenario: Several issuers

- **WHEN** `IDP_AUTH_METHODS` lists `platform-idp` and `platform-idp-1` with different issuers and audiences
- **THEN** the operator SHALL create both, each with its own `BoundIssuer` and `BoundAudiences`

#### Scenario: Invalid configuration

- **WHEN** `IDP_AUTH_METHODS` is not valid JSON, or an entry lacks `name`, `jwksUrl` or `issuer`
- **THEN** the operator SHALL write no method and SHALL report an error (and retry)

#### Scenario: One method fails

- **WHEN** reading or writing one method fails
- **THEN** the operator SHALL still process the other methods and retry with the joined error

---

### Requirement: Chart Settings of the IdP Auth Methods

When the IdP proxy is deployed, the chart SHALL set on the operator `IDP_AUTH_METHODS` (one entry per
`idpProxy.oidc.issuer[i]`), `IDP_USERNAME_CLAIM` from `idpProxy.oidc.usernameClaim`, and `IDP_JWKS_CA_DIR` pointing to the
Secret `defaultsslcertificate` mounted with `optional: true`. The CA bundle SHALL be `IDP_JWKS_CA_CERT` when set,
otherwise the sorted, deduplicated PEM of every certificate (PEM or DER) of every non-hidden file of `IDP_JWKS_CA_DIR`;
files without certificates SHALL be ignored.

- `name`: `idpProxy.consul.authMethod` for index 0, `<authMethod>-<i>` otherwise;
- `issuer`: `issuer[i]` without a trailing `/`;
- `jwksUrl`: `consul.jwksUrl[i]` when set, else `<internalUrl[i] or issuer[i]>/protocol/openid-connect/certs`;
- `audiences`: `idpProxy.oidc.audiences` when not empty, else `[clientId[i]]`.

#### Scenario: Default values

- **WHEN** the defaults are used and the proxy is deployed
- **THEN** `IDP_AUTH_METHODS` SHALL be
  `[{"name":"platform-idp","jwksUrl":"https://infra-keycloak-ops-idp.${CLOUD_PUBLIC_HOST}/protocol/openid-connect/certs","issuer":"https://infra-keycloak-ops-idp.${CLOUD_PUBLIC_HOST}","audiences":["consul-ui"]}]`

#### Scenario: Proxy not deployed

- **WHEN** the proxy is not deployed
- **THEN** no `IDP_*` variable SHALL be set and the operator SHALL NOT manage IdP methods

> Note: the previous single-method variables (`IDP_AUTH_METHOD_NAME`, `IDP_JWKS_URL`, `IDP_BOUND_ISSUER`,
`IDP_BOUND_AUDIENCES`) existed only on this branch and were never part of the main spec.
