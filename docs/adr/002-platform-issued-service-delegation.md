# ADR 002: Platform-issued service delegation

## Status

Accepted by the owner on 2026-12-13.

## Context

The Control Plane must call tenant-scoped Audit and Billing services for
multiple organizations. A single mTLS identity bound to one organization
cannot represent those calls safely. Provisioning one Control Plane client
certificate per organization would make tenant onboarding and credential
rotation scale with the number of organizations. The existing Platform
`CheckPermission` certificate is intentionally scoped only to that RPC.

## Decision

- Platform issues a short-lived, signed service-delegation JWT only after
  verifying the Control Plane caller, the user's active organization-scoped
  access token, and the requested authorization.
- The caller authenticates to the delegation RPC with a dedicated mTLS identity
  scoped only to `platform.delegation:issue`. It does not reuse the
  `CheckPermission` certificate.
- The request contains no organization or caller identity. Platform derives
  both from verified claims and transport credentials.
- Each grant binds exactly one downstream audience, permission, and resource;
  its lifetime is at most 120 seconds. Platform applies an explicit mapping
  between the user's permission and the delegated service permission.
- Platform signs with a dedicated RS256 key and publishes its public keys at
  `/.well-known/delegation-jwks.json`. Audit and Billing verify the token and
  require its caller subject to match the verified mTLS identity.
- The user's access token is sent only to Platform. It is never forwarded to
  downstream services or exposed to the client.
- Initial mappings are case event read to Audit case event read, and case quote
  creation to Billing quote read. No broader mappings are implied.

## Consequences

- CP4 and CP5 may use Platform delegation only after the issuer and both
  downstream validators implement the shared contract.
- Existing one-certificate-to-one-organization authorization remains unchanged
  for other service callers.
- Platform key rotation must preserve previous public keys until all tokens
  signed by them have expired.
- The 120-second maximum bounds exposure after a user permission or case grant
  is revoked; services must still check case revocation for each replay.
- Tests use synthetic fake tokens and must never treat them as production JWTs.

## Revisit when

The Platform issuer, service identity model, or downstream token validation
requirements change.
