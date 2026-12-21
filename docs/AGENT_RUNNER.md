# Internal Agent Runner Contract

The messages in `atunse.agent.v1` define the payload shared by Control Plane
runner adapters and Agent execution environments. They are internal contract
types, not a public HTTP API or a long-running Runner service.

## Launch

1. The Control Plane creates a durable run record and issues a short-lived
   token bound to the organization, case, user, session, and run.
2. The adapter passes one `AgentRunInvocation` to the selected runner. The
   callback base URL must come from validated Control Plane configuration,
   never from a case message or model output.
3. The runner must reject expired tokens and malformed or incomplete scope.
   The token may be held in memory only for the run; it must not be logged,
   persisted in runner metadata, or included in an error or outcome.
4. `AgentRunStarted` is returned only after the runner has accepted the work
   and can be stopped through its durable `AgentRunExecution` handle. A failed
   launch must not return a success-shaped handle.

## Stop and completion

- `StopAgentRun` is an idempotent request. Repeating it for an already stopped
  run succeeds without starting or affecting another run. It may target only
  the supplied execution handle and run ID.
- A runner returns exactly one `AgentRunOutcome` for a completed run. The
  outcome must match the persisted run, organization, and case. A diagnosis is
  internal data; it is not automatically a customer report or authorization
  to make changes.
- Failures use the bounded `AgentRunFailureCode` enum and a safe message. Do
  not return prompt content, provider credentials, raw exception details, or
  unredacted tool output.
- The Control Plane remains authoritative for access revocation, case state,
  inference limits, report projection, approvals, and execution. A runner must
  not write directly to service databases or contact providers.

## Transport and rollout

The adapter owns transport-specific delivery and response collection:
in-process development may use direct typed calls; a Modal adapter uses its
authenticated runner API and a private result channel. Do not expose these
payloads through a customer endpoint. Keep a runner implementation disabled
until its transport, token handling, stop behavior, network restrictions, and
result validation are verified. Additive protobuf changes remain subject to
the normal contract generation and release process.
