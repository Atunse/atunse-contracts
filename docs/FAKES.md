# Contract fakes

The Go fakes in `fakes/go` implement the generated Connect handlers and are safe for
local development and contract tests only:

- Organization-scoped methods require a test `TokenClaims` context with an
  organization and the required method scope. The Platform organization-access
  resolver instead requires a global service identity with its dedicated scope.
- User-scoped tokens have no organization, role, or permission claims and cannot
  authorize organization-scoped methods.
- Platform delegation fakes issue visibly synthetic fixture tokens only after
  checking the calling service scope, user permission, audience, and approved
  source-to-service permission mapping. Those tokens are not signed and are
  never valid credentials outside tests.
- Gateway public checks and provider reads return fixture-only data and never make
  network calls. Plan execution is an in-memory state machine that requires a
  registered matching approval and snapshot.
- Billing quotes use test-configured prices; refunds update only fake state and
  never contact a payment provider.
- Upload URLs use the reserved `.invalid` domain. Newly confirmed media remains
  quarantined until a test explicitly marks it ready.
- Audit events are tenant-stamped from verified fake claims and chained in memory.

Do not use these fakes as production service implementations or with real customer
data, credentials, providers, storage, or payment accounts.
