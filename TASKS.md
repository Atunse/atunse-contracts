# TASKS.md: atunse-contracts

Pick the first milestone that is not done and whose `Depends` are done. Read only its `Read` docs. Finish with the `Done when` evidence. `Auto: continue` means go on; `Auto: STOP` means stop and report. Update this file and `STATUS.md` after each milestone. Protocol: `../atunse-docs/AUTO_MODE.md`.

Keep this repo small and stable. Everything else depends on it.

Status key: [ ] not started, [~] in progress, [x] done, [!] blocked.

## Wave 0
- [x] **CT1 Repo setup.** Depends: none. Read: `../atunse-docs/CONTRACTS.md`, `../atunse-docs/reuse/starter-template.md`. Do: Set up buf, directory layout, OpenAPI folder, codegen scripts for Go, Python and TypeScript, CI with lint and breaking checks, release tagging. Done when: `make lint`, `make breaking`, `make gen` run green on an empty contract set. Auto: continue.
- [x] **CT2 Core and case schemas.** Depends: CT1. Read: `../atunse-docs/CONTRACTS.md`, `../atunse-docs/ARCHITECTURE.md`, `../atunse-docs/PRD.md`. Do: Define `core` (ids, money, time, errors, pagination, trace), case events, `DiagnosisReport`, `FixProposal`, `Plan`, `Grant`, cost updates, `AuditEvent`. Done when: Generated clients compile in Go, Python and TypeScript; fixtures validate. Auto: continue.
- [x] **CT3 Service APIs.** Depends: CT2. Read: `../atunse-docs/CONTRACTS.md`, `../atunse-docs/ARCHITECTURE.md`, `../atunse-docs/BILLING.md`, `../atunse-docs/CONNECTORS.md`. Do: Define `audit.v1`, `gateway.v1` (public checks, provider reads, plan, snapshot, apply, verify, restore), `billing.v1`, `media.v1`, platform token claims and authorization check, control-plane public API. Done when: Fakes exist for every service; breaking check passes. Auto: continue.
- [x] **CT4 Contract tests and release.** Depends: CT3. Read: `../atunse-docs/CONTRACTS.md`. Do: Add contract test helpers for consumers and providers; publish packages and tag v0.1.0. Done when: Packages installable from the three ecosystems; release notes written. Auto: STOP for review before v1.0.
- [~] **CT5 Publishing and package readiness.** Depends: CT4. Read: `../atunse-docs/CONTRACTS.md`. Do: Publish or package the Go, Python and TypeScript artifacts after registry ownership and trusted-publisher configuration are verified; keep package consumers and contract fake tests green. Done when: All three packages are installable from approved registries, release notes and tags exist, and live staging checks pass only with configured test credentials. Publishing and live staging remain blocked until their external prerequisites are resolved. Auto: STOP for release review.
