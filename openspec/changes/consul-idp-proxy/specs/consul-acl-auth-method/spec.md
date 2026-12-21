# Delta: consul-acl-auth-method

## ADDED Requirements

### Requirement: Platform IdP Auth Method

The operator SHALL create and update the JWT auth method of the platform IdP at startup when `IDP_AUTH_METHOD_NAME` is
set, and SHALL NOT manage it when it is empty.

`IDP_JWKS_URL` and `IDP_BOUND_ISSUER` are required when `IDP_AUTH_METHOD_NAME` is set; `IDP_BOUND_AUDIENCES` is an
optional comma-separated list; `IDP_USERNAME_CLAIM` defaults to `preferred_username`. The method SHALL be:

- type `jwt`, description "Auth method of the platform IdP for the Consul UI users", `MaxTokenTTL` 15 minutes;
- config `JWKSURL`, `BoundIssuer`, `JWTSupportedAlgs: [RS256]`, `ClaimMappings {<usernameClaim>: username}`,
  `ListClaimMappings {/realm_access/roles: roles}`, `BoundAudiences` when `IDP_BOUND_AUDIENCES` is not empty,
  `JWKSCACert` when the CA is set.

The method SHALL be ensured by a runnable separate from `applications-k8s-m2m`, retried with exponential back-off
(starting at 1 s and doubling while it is below 5 minutes) until it succeeds or the operator stops.

#### Scenario: Not configured

- **WHEN** `IDP_AUTH_METHOD_NAME` is empty
- **THEN** the operator SHALL NOT read, create or update the IdP auth method

#### Scenario: Created

- **WHEN** the configured method does not exist in Consul
- **THEN** the operator SHALL create it

#### Scenario: Unchanged

- **WHEN** the method in Consul has the same type, description, `MaxTokenTTL` and config values set by the operator
- **THEN** the operator SHALL NOT write it

#### Scenario: Changed

- **WHEN** one of these values differs
- **THEN** the operator SHALL update the method

#### Scenario: Missing settings

- **WHEN** `IDP_AUTH_METHOD_NAME` is set and `IDP_JWKS_URL` or `IDP_BOUND_ISSUER` is empty
- **THEN** the operator SHALL NOT write the method and SHALL report an error (and retry)

---

### Requirement: Chart Settings of the IdP Auth Method

When the IdP proxy is deployed, the chart SHALL set on the operator:

- `IDP_AUTH_METHOD_NAME`: `idpProxy.consul.authMethod` (default `platform-idp`);
- `IDP_BOUND_ISSUER`: `idpProxy.oidc.issuer` without a trailing `/`;
- `IDP_JWKS_URL`: `idpProxy.consul.jwksUrl` when set, else `<oidc.internalUrl or oidc.issuer>/protocol/openid-connect/certs`;
- `IDP_BOUND_AUDIENCES`: `idpProxy.oidc.audiences` joined with `,` when not empty, else `idpProxy.oidc.clientId`;
- `IDP_USERNAME_CLAIM` from `idpProxy.oidc.usernameClaim`;
- `IDP_JWKS_CA_DIR` pointing to the Secret `defaultsslcertificate` mounted with `optional: true`.

The CA bundle SHALL be `IDP_JWKS_CA_CERT` when set, otherwise the sorted, deduplicated PEM of every certificate (PEM or
DER) of every non-hidden file of `IDP_JWKS_CA_DIR`; files without certificates SHALL be ignored.

#### Scenario: Default values

- **WHEN** the defaults are used and the proxy is deployed
- **THEN** the operator SHALL get `IDP_AUTH_METHOD_NAME=platform-idp`,
  `IDP_BOUND_ISSUER=https://infra-keycloak-ops-idp.${CLOUD_PUBLIC_HOST}`,
  `IDP_JWKS_URL=https://infra-keycloak-ops-idp.${CLOUD_PUBLIC_HOST}/protocol/openid-connect/certs` and
  `IDP_BOUND_AUDIENCES=consul-ui`

#### Scenario: Proxy not deployed

- **WHEN** the proxy is not deployed
- **THEN** no `IDP_*` variable SHALL be set and the operator SHALL NOT manage the IdP method
