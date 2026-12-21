# STATUS.md: atunse-contracts

The agent updates this file after every milestone and whenever it stops. Keep it short and factual. If it disagrees with git or tests, fix this file.

Last updated: 2026-12-15

## Current position
- Current milestone: CT5 Publishing and contract tests (in progress)
- Next milestone: None defined

## Budgets for auto mode (editable by the owner)
- Per milestone: about 3 hours or 300 tool calls before stopping to report.
- Retry limit on the same failure: 3 attempts.

## Done (with evidence)
|| Milestone | Date | Evidence (commands, test counts, notes) |
|| --- | --- | --- |
|| CT1 Repo setup | 2026-12-09 | GitHub Actions Contracts run [48258259743](https://github.com/jamesadewara/atunse-contracts/actions/runs/48258259743) passed; local `make lint breaking generate test` passed with Buf 1.76.0. Breaking check correctly reported no default-branch schema baseline yet. |
|| CT2 Core and event schemas | 2026-12-09 | Generated clients compile in Go (`go test ./...`), Python fixture/redaction checks pass, TypeScript `tsc --noEmit` passes; three JSON fixtures validated locally and `make test` passed in CI run 48258259743. |
|| CT3 Service contracts and fakes | 2026-12-09 | Owner authorized proceeding past the review gate; local `make lint breaking generate test` passed, including deterministic fake tests. Buf breaking check skipped because no default-branch schema or release baseline exists. |
|| CT4 Public OpenAPI | 2026-12-09 | `make lint breaking generate test` passed; generated TypeScript contracts for 17 control-plane, 37 platform, and 5 media operations; `tsc --noEmit` passed. `git diff --check` passed. Buf breaking check still has no baseline schema or release. |
|| Auth organization-token selection | 2026-12-12 | Existing contract source defines explicit user/organization token scopes, `POST /v1/auth/organization-token`, Platform membership/permission resolution, and refresh revalidation; generated bindings regenerated. Go fake and generated Go tests, Python fixture and consumer tests, OpenAPI generation, TypeScript typecheck/build, protobuf lint/build, and `git diff --check` passed. |
|| Billing wallet/packs/gifts/pay-links RPCs | 2026-12-13 | Additive `billing.v1` RPCs (ListPacks, CreatePackPurchase, GetPurchaseStatus, CreateGift, CreateCreditRequest, ListCreditRequests, RevokeCreditRequest, ListCreditHistory, GetWalletSummary) per `BILLING.md` sections 7, 9, 10; scopes recorded in `docs/AUTHORIZATION.md`; Go fake extended and `go test ./fakes/go` passes; `buf lint` and `buf generate` clean. |
|| Platform-issued service delegation contract | 2026-12-13 | Added the additive `IssueServiceDelegation` RPC and narrow signed-claims shape, updated generated bindings, and extended the Go fake with only the two approved source-to-service mappings. `buf lint`, `buf build`, Go fake/consumer tests, the Python generated-contract consumer test, and TypeScript typecheck pass. |
|| Case-scoped model inference contract | 2026-12-13 | Added the internal Control Plane inference operation with a case-scoped token context, bounded prompt messages, server-selected tier, and normalized token/cost usage. OpenAPI TypeScript generation, `pnpm exec tsc --noEmit`, `pnpm run build`, and `git diff --check` passed. No runtime endpoint, token issuer, or provider call is implemented. |
|| Auth outbox event schema | 2026-12-15 | Added AuthEvent message and related event types (EmailVerificationRequested, PasswordResetRequested, EmailChangeRequested, LegalDocumentUpdated) to events.proto for Notification consumption. buf lint passed, buf generate completed successfully. Go, Python, and TypeScript clients generated. |
| Platform ListUserOrganizations RPC | 2026-12-15 | Added ListUserOrganizationsRequest, Organization, and ListUserOrganizationsResponse messages to platform.proto, and added ListUserOrganizations RPC to AuthorizationService. buf lint passed, buf generate completed successfully. Go, Python, and TypeScript clients generated. Enables Notification service to fetch all organizations for a user for cross-organization notification delivery. |

## In progress
- The owner selected Platform-issued service delegation for Q28. The additive
  Platform RPC and JWT claims shape are defined locally; the contract fake
  issues synthetic tokens only for the two explicit case-scoped mappings.
  Platform issuance and Audit/Billing validation are not implemented or
  provisioned yet.
- Control Plane authorization metadata now covers all 17 public operations and
  documents the Platform `CheckPermission` workload identity/scope. OpenAPI
  client generation and TypeScript typecheck passed. This remains a local
  contract change; no service certificate, Platform mapping, or release was
  provisioned.
- Auth organization-token contract is locally validated. `buf lint` and `buf build` pass; generated Go, Python, and TypeScript outputs compile; the Go fake tests cover valid active membership, missing/inactive membership, user-scoped-token denial, and rejection of organization-bound callers to the global resolver. `buf format` verification could not run because it requires a `diff` executable absent from this Windows PATH. No protobuf source formatting changes were needed.
- The Audit contract now includes server-assigned per-audit event sequence numbers and resource-scoped `ListEvents` cursor fields. `buf generate`, `buf lint`, `buf build`, Go fake tests, and generated Go package tests pass; downstream services must still adopt the new fields.
- CT5 local package readiness: Go, Python, and TypeScript sample consumers are present; Python wheel/source archives and npm package contents build locally.
- Validation passed: format check, Buf lint/build/generation, Python fixture and consumer tests, generated Go/consumer/fake tests, TypeScript build/package dry-run/consumer type-check, and `git diff --check`. Buf breaking check skipped because no release/default-branch baseline exists.
- The current PowerShell PATH does not expose `make`; the Makefile steps were run individually instead.
- No packages were published, no release tag was created, and no live staging requests were made.
- Added local `atunse.agent.v1` internal runner payloads and
  `docs/AGENT_RUNNER.md`. `buf lint`, `buf build`, and `buf generate` pass;
  generated Go packages build, TypeScript typecheck/build pass, and the changed
  Python bindings compile. No tests were run during the build-first pause. The
  payload contract is local and unreleased; concrete consumer adapters remain
  outstanding.

## Reuse decisions
- Reviewed `../atunse-docs/reuse/PRIOR_ART.md`, `audit.md`, and `testing.md`; no source or assets reused while Q15 remains open.

## Contract requests
- The Agent requires a case-scoped, credential-free inference path through the
  Control Plane. The OpenAPI operation is defined and generated; the Control
  Plane still needs to implement its short-lived case-token issuer/validator,
  endpoint, and private model-proxy client. No provider credential or service
  endpoint is provisioned.

## Blocked
- Publishing: publish workflow (`publish.yml`) and local pre-release check script
  (`scripts/publish-local-check.ps1`) are now in place. Two GitHub Actions
  secrets must be added before the first tag push will publish:
  `NPM_TOKEN` (npm automation token with publish access to `@jamesadewara` scope)
  and `PYPI_TOKEN` (PyPI API token). Both are set in GitHub repo Settings ->
  Secrets -> Actions. Once added, push a tag (`git tag v0.1.0 && git push origin v0.1.0`)
  to trigger the publish workflow.
- Live staging checks: staging endpoints, per-service tokens, and a staging
  media UUID are not configured.

## Decisions made (link ADRs)
- [ADR 001: Auth-issued organization-scoped tokens](docs/adr/001-auth-organization-token-selection.md)
- [ADR 002: Platform-issued service delegation](docs/adr/002-platform-issued-service-delegation.md)

## Open questions needing the owner
See `../atunse-docs/OPEN_QUESTIONS.md`. Blocking now: (none yet)

## Notes for the next session
CT1–CT4 are complete and locally validated. Auth/Platform token-context contract is validated locally; the contract definitions and ADR are already present in the current branch. CT5 local package builds and sample consumers are implemented and pass; publishing and live staging criteria remain blocked on the external prerequisites above. The next product task is reconciling Atunse's owner-confirmed Auth/Platform split in the shared architecture docs before adapting Auth. Keep unrelated parent workspace changes untouched. Do not copy source or assets from prior-art repositories while Q15 remains open.

## Known issues and risks
- Initial CI breaking check had no existing default-branch Buf schema to compare against; after the first contract branch merges, future changes will compare to `main`.
- Q9, Q15, Q21, and Q25 remain owner-gated; CT3 must not imply they are resolved.
