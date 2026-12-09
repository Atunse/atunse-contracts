# TASKS.md: atunse-contracts

How to read this: pick the first milestone that is not done and whose `Depends` are done. Read only its `Read` docs (shared docs are in `../atunse-docs/`). Finish it with the `Done when` evidence. `Auto: continue` means go on; `Auto: STOP` means stop and report (a gate or an owner review). Update this file and `STATUS.md` after each milestone. See `../atunse-docs/AUTO_MODE.md`.

Status key: [ ] not started, [~] in progress, [x] done, [!] blocked.

Commands: `make lint` (buf lint and format), `make breaking` (buf breaking against last tag), `make generate`, `make test` (build schemas, validate fixtures, and compile generated clients).

## Milestones

- [~] **CT1 Repo setup.** Depends: none. Read: CONTRACTS.md, SETUP.md. Do: buf workspace, folder layout (`proto/`, `openapi/`, `gen/`), codegen scripts for Go, Python and TypeScript, CI with lint and breaking check, tagging scheme. Done when: `make lint breaking generate` run green in CI. Auto: continue.
- [~] **CT2 Core and event schemas.** Depends: CT1 local setup validated; CT1 CI remains pending. Read: CONTRACTS.md, ARCHITECTURE.md. Do: Core types (ids, money, time, errors, pagination, trace), case events, DiagnosisReport, FixProposal, Plan, Grant, CostUpdate, AuditEvent. Done when: Generated code compiles in all three languages; fixtures validate. Auto: continue.
- [ ] **CT3 Service contracts and fakes.** Depends: CT2. Read: CONTRACTS.md, SECURITY.md. Do: `audit.v1`, `gateway.v1` (public checks, provider reads, plan, snapshot, apply, verify, restore), `billing.v1`, `media.v1`, platform token claims and authorization API, with fakes. Done when: Each service has a contract and a working fake; owner reviews the contracts. Auto: STOP.
- [ ] **CT4 Public OpenAPI.** Depends: CT3. Read: ARCHITECTURE.md, UX_BRIEF.md. Do: OpenAPI for control-plane, platform and media public endpoints; TypeScript client generation for the frontends. Done when: OpenAPI validates; TS clients generate. Auto: continue.
- [ ] **CT5 Publishing and contract tests.** Depends: CT4. Read: CONTRACTS.md. Do: Publish Go module, Python package and npm package per tag; contract test harness consumers can run against staging. Done when: A tagged release is consumable by a sample repo in each language. Auto: continue.

## Gates
Wave gates (G1 agent core, G2 platform, G3 launch) are defined in `../atunse-docs/PROGRAM.md`. Never pass a gate without the owner's review.

