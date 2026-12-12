# ADR 001: Auth-issued organization-scoped tokens

## Status

Accepted by the owner for the Auth/Platform split.

## Context

Auth owns credentials, sessions, and token issuance. Platform owns organizations,
memberships, roles, and effective permissions. Atunse services use organization
claims for tenant authorization, but a user may belong to multiple
organizations and login does not identify which one to use. Auth cannot safely
invent or cache the membership claims needed for an organization-scoped token.

## Decision

- Login issues a user-scoped token with no `org_id`, roles, or permissions.
- User-scoped tokens may access only explicitly permitted account and
  organization-discovery operations.
- The client may submit an organization ID to Auth as a selection hint. Auth
  must not treat that value as authority.
- Before issuing an organization-scoped token, Auth calls
  `AuthorizationService.ResolveOrganizationAccess` over authenticated mTLS.
  Platform verifies that the user has an active membership and returns the
  current roles and effective permission keys.
- Auth issues an organization-scoped token only from that verified response.
  The token must contain the selected `org_id` and the resolved authorization
  claims. Missing or inactive membership produces no token; a Platform outage
  fails closed.
- Refreshing an organization-scoped token re-resolves membership and current
  authorization claims. User-scoped refreshes remain user-scoped.

## Consequences

- Platform remains the authority for membership and RBAC; Auth remains the
  authority for credentials and tokens.
- Platform must accept user-scoped tokens only on endpoints explicitly
  supporting identity-only access, initially organization discovery.
- Organization endpoints must require an organization-scoped token and verify
  that the token's `org_id` matches the selected resource.
- The internal membership resolver is a narrowly scoped global mTLS operation
  for Auth; the requested organization ID is a selector, not proof of access.
- Role or permission changes affect newly issued/refreshed tokens. Access-token
  lifetime and revocation policy remain implementation concerns.

## Revisit when

The owner changes token ownership, organization discovery, or the boundary
between Auth and Platform; or when the platform authorization service no longer
needs organization claims on user access tokens.
