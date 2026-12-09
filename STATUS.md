# STATUS.md: atunse-contracts

The agent updates this file after every milestone and whenever it stops. Keep it short and factual. If it disagrees with git or the tests, fix this file.

Last updated: 2026-12-09 by Copilot

## Current position
- Current milestone: CT1 Repo setup (in progress)
- Next milestone: CT2 Core and event schemas

## Budgets for auto mode (editable by the owner)
- Per milestone: about 3 hours or 300 tool calls before stopping to report.
- Retry limit on the same failure: 3 attempts.

## Done (with evidence)
| Milestone | Date | Evidence (commands, test counts, notes) |
| --- | --- | --- |

## In progress
- CT1 scaffolding, versioned Buf workspace, language generation config, Make targets and CI are implemented; local Buf format, lint, build and generation pass with Buf 1.76.0.
- CT1's configured CI has not run because the owner's feature branch is not present on `origin`; do not claim remote CI evidence.
- CT2 schemas are implemented locally and validated against the locally verified CT1 toolchain; keep CT2 acceptance pending the CT1 CI gate.
- Core UUID identifiers, money/time/errors/pagination/trace, sensitive-field annotations, case domain models, and versioned case/audit event envelopes are covered.
- `buf format`, `buf lint`, `buf build`, and `buf generate` pass; generated Go compiles, Python fixtures and sensitive annotations validate, and TypeScript compiles.
- Three JSON fixtures validate against generated message types. No prior-art source was copied while Q15 remains open.
- GNU Make is unavailable locally, so the Makefile recipes were run individually; the remote CI workflow remains unverified.

## Reuse decisions
- Reviewed `../atunse-docs/reuse/PRIOR_ART.md`, `audit.md`, and `testing.md`; no source or assets reused while Q15 remains open.

## Contract requests
(Changes needed in `atunse-contracts` from this repo; never edit contracts from here.)

## Blocked
- CT1 CI validation: the owner's branch is not on `origin`; the only remote branch is `main`. A local `mCT1-ct2-contracts` branch now holds the changes. Unblock by publishing that branch and running its configured workflow.

## Decisions made (link ADRs)
(None yet.)

## Open questions needing the owner
See `../atunse-docs/OPEN_QUESTIONS.md`. Blocking now: (none yet)

## Notes for the next session
The contracts directory is now a separate Git repository. The only remote branch is `main`; current local work is on `mCT1-ct2-contracts`. Run `make lint breaking generate test` in CI before marking CT1/CT2 done. The parent workspace has unrelated user changes in `dev-services.json` and `atunse-contents/day-4.md`; preserve them.

## Known issues and risks
- CI results remain unverified until the workflow runs on a branch containing these changes.
- Remote `main` does not yet contain a Buf module to use as a breaking baseline.
