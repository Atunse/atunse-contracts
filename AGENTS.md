# AGENTS.md: atunse-contracts

Rules for any coding agent working in this repo (Claude Code, Codex, Cursor, opencode, Antigravity, Devin, Copilot and others). Read this first in every session. Shared docs live in `../atunse-docs/` (clone side by side).

## What this repo is
Versioned protobuf and OpenAPI contracts, generated clients and fakes. The only place interfaces change.

## Start here (every session)
1. Read this file.
2. Read `STATUS.md` (where we are) and `TASKS.md` (what is next).
3. If I said "run auto mode" or "continue this repo", follow `../atunse-docs/AUTO_MODE.md`.
4. Read only the docs in the current milestone's `Read:` line. Do not read everything every time.
5. Program map and cross-repo rules: `../atunse-docs/PROGRAM.md`.

## Stack
buf (protobuf), OpenAPI, code generation for Go, Python and TypeScript; CI breaking-change checks.

## Commands (create in the first milestone; every milestone must leave them green)
`make lint` (buf lint and format), `make breaking` (buf breaking against last tag), `make generate`, `make test` (contract and fake tests).

## Rules for this repo
- Additive changes only within a major version; breaking changes need a new major and a migration plan.
- Every contract ships a generated fake or in-memory server.
- Money is int64 minor units plus ISO currency; ids are UUIDs; org id comes from token claims, never the request body.
- Mark fields that may hold secrets so servers redact them.

## Rules for every Atunse repo
1. Contracts first: talk to other services only through `atunse-contracts` (generated clients and fakes). No shared database, no shared source code. Never edit another repo from this one.
2. Every record, event, log line and storage key carries `org_id`; tenant isolation is tested. Go services use forced Postgres RLS, a non-owner application role without bypass, and a per-transaction tenant setting.
3. No secrets in code, logs, prompts, events or images. Never use real customer credentials or data. Never commit secrets.
4. Prior art first: check `../atunse-docs/reuse/`, then (read-only) my earlier projects, then current online docs. Verify versions and behavior online before relying on old code. Never open `.env`, keys or Terraform state.
5. The model never writes; changes happen only through the gateway executor with an approved plan hash, snapshot, verification and rollback.
6. Everything is evidence-based: a milestone is done only with passing commands and recorded evidence in `STATUS.md`.

## How to work
1. Plan first in `STATUS.md`; ask only what blocks you, otherwise record the question with a safe default and continue.
2. One milestone at a time in `TASKS.md` order; small commits; tests first.
3. Do not add a dependency or framework you cannot explain; pin versions.
4. Do not invent provider API behavior; check current docs and record unverified items.
5. Write an ADR (`docs/adr/NNN-title.md`) for decisions that are costly to reverse.
6. Update `TASKS.md` and `STATUS.md` after each milestone.

## Definition of done (any change)
Commands pass; no secrets; isolation proven where data is stored; contract checks pass; docs and ADRs updated; `STATUS.md` updated with evidence.

## Do not
Weaken or delete tests to pass; edit other repos; build outside the current milestone; deploy, touch DNS or use live payment keys; route code or keys through unofficial proxy tools.
