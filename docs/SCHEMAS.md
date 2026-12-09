# Core and event schemas

- IDs are distinct protobuf message types whose `value` is a UUID string. Service authentication remains responsible for deriving the trusted organization ID; event records carry that ID for tenant scoping.
- Monetary values use signed integer minor units and an ISO 4217 currency code. They are never represented as floating-point numbers.
- Timestamps use `google.protobuf.Timestamp` and are expected to be UTC.
- `CaseEvent` and `AuditEvent` carry `schema_version`; increment it only when the event payload format changes incompatibly.
- `Plan.plan_hash` is opaque to this schema. Approval must bind to the exact hash of the plan that the executor will apply.
- Fields marked with `(atunse.core.v1.sensitive) = true` may contain secrets or customer data. Services must redact their values in logs and events; the annotation is metadata, not encryption or authorization.
- A `Grant` contains scope and lifecycle metadata only. It must never contain a token, password, private key, or other credential.
- Generation intentionally preserves the Go, Python, and TypeScript package manifests stored beside generated output.
