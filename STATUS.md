# STATUS.md: atunse-contracts

The agent updates this file after every milestone and whenever it stops. Keep it short and factual. If it disagrees with git or the tests, fix this file.

Last updated: 2026-12-09 by Copilot

## Current position
- Current milestone: CT5 Publishing and contract tests (in progress)
- Next milestone: None defined

## Budgets for auto mode (editable by the owner)
- Per milestone: about 3 hours or 300 tool calls before stopping to report.
- Retry limit on the same failure: 3 attempts.

## Done (with evidence)
| Milestone | Date | Evidence (commands, test counts, notes) |
| --- | --- | --- |
| CT1 Repo setup | 2026-12-09 | GitHub Actions Contracts run [48258259743](https://github.com/jamesadewara/atunse-contracts/actions/runs/48258259743) passed; local `make lint breaking generate test` passed with Buf 1.76.0. Breaking check correctly reported no default-branch schema baseline yet. |
| CT2 Core and event schemas | 2026-12-09 | Generated clients compile in Go (`go test ./...`), Python fixture/redaction checks pass, TypeScript `tsc --noEmit` passes; three JSON fixtures validated locally and `make test` passed in CI run 48258259743. |
| CT3 Service contracts and fakes | 2026-12-09 | Owner authorized proceeding past the review gate; local `make lint breaking generate test` passed, including deterministic fake tests. Buf breaking check skipped because no default-branch schema or release baseline exists. |
| CT4 Public OpenAPI | 2026-12-09 | `make lint breaking generate test` passed; generated TypeScript contracts for 17 control-plane, 37 platform, and 5 media operations; `tsc --noEmit` passed. `git diff --check` passed. Buf breaking check still has no baseline schema or release. |

## In progress
- Owner-requested Auth token-context contract update:
  - Login issues a user-scoped token with no organization, roles, or permissions.
  - Organization selection treats the submitted org ID only as an untrusted selector.
  - Auth verifies active membership and receives current roles/permissions from Platform over a narrowly scoped internal RPC before issuing an org-scoped token.
  - Add the token scope claim, the membership-resolution RPC, and the public organization-token endpoint.
  - Extend the generated-contract fake and test authorized, unauthorized, inactive, and cross-org cases; regenerate and run contract validation.
- CT5 local package readiness: Go, Python, and TypeScript sample consumers are present; Python wheel/source archives and npm package contents build locally.
- Validation passed: format check, Buf lint/build/generation, Python fixture and consumer tests, generated Go/consumer/fake tests, TypeScript build/package dry-run/consumer type-check, and `git diff --check`. Buf breaking check skipped because no release/default-branch baseline exists.
- The current PowerShell PATH does not expose `make`; the Makefile steps were run individually instead.
- No packages were published, no release tag was created, and no live staging requests were made.

## Reuse decisions
- Reviewed `../atunse-docs/reuse/PRIOR_ART.md`, `audit.md`, and `testing.md`; no source or assets reused while Q15 remains open.

## Contract requests
(Changes needed in `atunse-contracts` from this repo; never edit contracts from here.)

## Blocked
- Publishing: read-only npm and PyPI registry lookups for the exact package names returned 404 on 2026-12-09; this confirms they are not currently published, but not that the names are available or owned by the intended publisher. Trusted publisher/provenance configuration and release approval remain unverified.
- Live staging checks: staging endpoints, per-service tokens, and a staging media UUID are not configured.

## Decisions made (link ADRs)
(None yet.)

## Open questions needing the owner
See `../atunse-docs/OPEN_QUESTIONS.md`. Blocking now: (none yet)

## Notes for the next session
CT1–CT4 are complete and locally validated. CT5 local package builds and sample consumers are implemented and pass; its publishing and live staging criteria remain blocked on the external prerequisites above. The next code wave in the program is `AG1 Foundations` in the separate `atunse-agent` repository; do not edit that sibling repo from this contracts workspace. Keep unrelated parent workspace changes untouched. Do not copy source or assets from prior-art repositories while Q15 remains open.

## Known issues and risks
- Initial CI breaking check had no existing default-branch Buf schema to compare against; after the first contract branch merges, future changes will compare to `main`.
- Q9, Q15, Q21, and Q25 remain owner-gated; CT3 must not imply they are resolved.
