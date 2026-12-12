# Service authorization scopes

Each RPC authenticates from transport credentials validated by the receiving service.
The organization identifier comes from those verified token claims, never from a
request-body field. `TokenClaims` is the documented claims shape; services must not
trust claims supplied as an ordinary RPC message. The scope names below are the
initial least-privilege contract scopes. The service-token mechanism remains open
(Q9).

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
| `platform.v1.AuthorizationService/GetGrant` | `platform.grant:read` |

These are authorization contract labels, not a decision on role names or token
transport. Implementations must also enforce case/resource ownership, expiry,
revocation, and any finer policy described in the security docs.
