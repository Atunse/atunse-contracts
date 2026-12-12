# Service authorization scopes

Each RPC authenticates from transport credentials validated by the receiving
service. Atunse uses mTLS for service-to-service RPCs (Q9). The receiving service
maps a verified client-certificate identity to the allowed organization and
permissions; it never trusts an organization identifier from a request body or
ordinary header. `TokenClaims` is the in-process claims shape populated only
after transport identity verification. The scope names below are the initial
least-privilege contract scopes.

| RPC | Required permission/scope |
| --- | --- |
| `audit.v1.AuditService/AppendEvent` | `audit.event:append` |
| `audit.v1.AuditService/ListEvents` | `audit.event:read` |
| `audit.v1.AuditService/VerifyChain` | `audit.chain:verify` |
| `gateway.v1.GatewayService/PublicCheck` | `gateway.public-check` |
| `gateway.v1.GatewayService/ReadProvider` | `gateway.provider:read` |
| `gateway.v1.GatewayService/CreatePlan` | `gateway.plan:create` |
| `gateway.v1.GatewayService/SnapshotPlan` | `gateway.snapshot` |
| `gateway.v1.GatewayService/ApplyPlan` | `gateway.apply` |
| `gateway.v1.GatewayService/VerifyPlan` | `gateway.verify` |
| `gateway.v1.GatewayService/RestoreSnapshot` | `gateway.restore` |
| `billing.v1.BillingService/Quote` | `billing.quote:read` |
| `billing.v1.BillingService/CreateHold` | `billing.hold:create` |
| `billing.v1.BillingService/CaptureHold` | `billing.hold:capture` |
| `billing.v1.BillingService/ReleaseHold` | `billing.hold:release` |
| `billing.v1.BillingService/RefundPayment` | `billing.payment:refund` |
| `billing.v1.BillingService/WalletBalance` | `billing.wallet:read` |
| `media.v1.MediaService/IssueUpload` | `media.upload:create` |
| `media.v1.MediaService/ConfirmUpload` | `media.upload:confirm` |
| `media.v1.MediaService/GetDownloadUrl` | `media.read` |
| `media.v1.MediaService/DeleteMedia` | `media.delete` |
| `platform.v1.AuthorizationService/CheckPermission` | `platform.permission:check` |
| `platform.v1.AuthorizationService/GetMembership` | `platform.membership:read` |
| `platform.v1.AuthorizationService/ResolveOrganizationAccess` | `platform.membership:resolve` |
| `platform.v1.AuthorizationService/GetGrant` | `platform.grant:read` |

These are authorization contract labels, not role names. Implementations must
also enforce certificate validity/rotation, identity-to-org mapping, and any
finer policy described in the security docs.

Customer/staff tokens have an explicit `token_scope`. User-scoped tokens have
no `org_id`, roles, or permissions and are limited to account and organization
discovery operations. Organization-scoped tokens require an `org_id`; Auth may
issue one only after Platform resolves an active membership and returns the
current role and permission keys. The organization ID submitted during
selection is an untrusted selector, not authorization evidence. The
`ResolveOrganizationAccess` RPC is a narrowly scoped, mTLS-authenticated
cross-organization lookup for Auth; inactive or missing memberships must not
produce a token.
