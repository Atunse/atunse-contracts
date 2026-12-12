# OpenAPI sources

Public HTTP API specifications live here:

- `control-plane.yaml`: projects, cases, quotes, approvals, safety controls, and
  redacted event streaming.
- `platform.yaml`: identity, sessions, profiles, organizations, memberships,
  invitations, and connector-grant management.
- `media.yaml`: organization-scoped upload, confirmation, download, and deletion.
- `common.yaml`: shared schemas and bearer authentication scheme referenced by
  the service specifications.

OpenAPI sources are authoritative. Run `make generate` from the repository root
to validate the specifications and generate TypeScript types. `gen/ts/clients.ts`
provides typed fetch-client factories; event streaming uses a dedicated
`EventSource` helper because SSE is not JSON.

Every organization-scoped handler must derive tenant authority from validated
credentials and use path IDs only as resource selectors. Sensitive request
fields tagged `x-sensitive: true`, bearer tokens, signed URLs, and stream tokens
must be redacted from logs.
Do not treat declared upload metadata as proof of the stored bytes; confirm and
scan media before serving it.
