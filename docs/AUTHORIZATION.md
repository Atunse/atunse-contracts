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
| `billing.v1.BillingService/ListPacks` | `billing.pack:read` |
| `billing.v1.BillingService/CreatePackPurchase` | `billing.purchase:create` |
| `billing.v1.BillingService/GetPurchaseStatus` | `billing.purchase:read` |
| `billing.v1.BillingService/CreateGift` | `billing.gift:create` |
| `billing.v1.BillingService/CreateCreditRequest` | `billing.creditrequest:create` |
| `billing.v1.BillingService/ListCreditRequests` | `billing.creditrequest:read` |
| `billing.v1.BillingService/RevokeCreditRequest` | `billing.creditrequest:revoke` |
| `billing.v1.BillingService/ListCreditHistory` | `billing.ledger:read` |
| `billing.v1.BillingService/GetWalletSummary` | `billing.wallet:read` |
| `media.v1.MediaService/IssueUpload` | `media.upload:create` |
| `media.v1.MediaService/ConfirmUpload` | `media.upload:confirm` |
| `media.v1.MediaService/GetDownloadUrl` | `media.read` |
| `media.v1.MediaService/DeleteMedia` | `media.delete` |
| `platform.v1.AuthorizationService/CheckPermission` | `platform.permission:check` |
| `platform.v1.AuthorizationService/IssueServiceDelegation` | `platform.delegation:issue` |
| `platform.v1.AuthorizationService/GetMembership` | `platform.membership:read` |
| `platform.v1.AuthorizationService/ResolveOrganizationAccess` | `platform.membership:resolve` |
| `platform.v1.AuthorizationService/GetGrant` | `platform.grant:read` |
| `platform.v1.AuthorizationService/GetAccessState` | `platform.access:read` |
| `platform.v1.WaitlistService/*` | `platform.waitlist:self` |
| `platform.v1.WaitlistAdminService/GetWaitlistStats` | staff permission `waitlist.view` |
| `platform.v1.WaitlistAdminService/ListWaitlistEntries` | staff permission `waitlist.view` |
| `platform.v1.WaitlistAdminService/GetWaitlistEntry` | staff permission `waitlist.view` |
| `platform.v1.WaitlistAdminService/PreviewAdmitBatch` | staff permission `waitlist.admit_batch` |
| `platform.v1.WaitlistAdminService/AdmitUser` | staff permission `waitlist.admit_user` |
| `platform.v1.WaitlistAdminService/AdmitBatch` | staff permission `waitlist.admit_batch` |
| `platform.v1.WaitlistAdminService/AdmitAll` | staff permission `waitlist.admit_all` |
| `platform.v1.WaitlistAdminService/SetWaitlistMode` | staff permission `waitlist.set_mode` |
| `platform.v1.WaitlistAdminService/SetWaitlistCapacity` | staff permission `waitlist.set_capacity` |
| `platform.v1.WaitlistAdminService/AdjustWaitlistPoints` | staff permission `waitlist.adjust_points` |
| `platform.v1.WaitlistAdminService/SetWaitlistFlag` | staff permission `waitlist.moderate` |
| `platform.v1.WaitlistAdminService/SetWaitlistUserState` | staff permission `waitlist.moderate` |
| `platform.v1.WaitlistAdminService/ExportWaitlist` | staff permission `waitlist.moderate` |
| `platform.v1.WaitlistAdminService/ListWaitlistTaskConfigs` | staff permission `waitlist.manage_tasks` |
| `platform.v1.WaitlistAdminService/UpsertWaitlistTaskConfig` | staff permission `waitlist.manage_tasks` |
| `platform.v1.WaitlistAdminService/ReviewWaitlistTask` | staff permission `waitlist.manage_tasks` |
| `billing.v1.BillingService/GrantPromoCredits` | `billing.promo:grant` |

These are authorization contract labels, not role names. Implementations must
also enforce certificate validity/rotation, identity-to-org mapping, and any
finer policy described in the security docs.

## Auth notification-preferences RPC

`auth.v1.NotificationPreferencesService/GetNotificationPreferences` is
available only over mTLS to the Notification workload identity
`urn:atunse:service:notification`, with scope
`auth.notification-preferences:read`. Auth must reject unmapped certificate
identities and return preferences for only the requested user identifier.

## Platform-issued service delegation

The Control Plane uses a dedicated mTLS identity with only
`platform.delegation:issue` to request `IssueServiceDelegation`. It does not
reuse its `CheckPermission` certificate for this RPC or for downstream calls.
The request carries the user's organization-scoped access token, the user's
permission, the downstream permission, an exact service audience, and one
resource. It contains no organization or caller identity fields: Platform
derives the actor and organization from the verified user token and the caller
from the verified mTLS identity.

Platform issues a dedicated RS256 JWT only when its policy explicitly permits
the caller, user-permission-to-service-permission mapping, audience, resource
type, and resource. It is limited to one audience, one permission, and one
resource, and expires within 120 seconds. The signing key is separate from
Auth's token-signing key and is published through Platform's
`/.well-known/delegation-jwks.json` endpoint. Rotation keeps prior public keys
published until all tokens signed by them have expired.

The JWT uses the `ServiceDelegationClaims` shape, including `iss`, `aud`,
`sub` (the calling service identity), `actor_sub`, `org_id`, `scope`,
`resource_type`, `resource_id`, `jti`, `iat`, and `exp`. Audit and Billing
must validate the signature, issuer, exact audience, time claims, one
permission, and resource binding; they must also require `sub` to match the
verified caller mTLS identity. Tenant authority comes only from the signed
claim. The user token is presented only to Platform and must never be forwarded
to Audit or Billing.

Initial allowed mappings are `case:events:read` to `audit.event:read` for the
case-scoped Audit forwarder, and `case:quote:create` to `billing.quote:read`
for the Billing service. Platform must enforce these mappings rather than
trusting requested scopes. Downstream services remain unavailable to the
Control Plane until they implement and verify this contract.

## Control Plane operations

The `x-authorization` metadata on every Control Plane operation is authoritative
for its permission key, resource type/identifier, and token context. Collection
operations use the organization ID from the validated organization-scoped
access token; a query filter such as `projectId` never changes that authority.
Case operations use the path `caseId` only as a resource selector and must
confirm the case belongs to the authenticated organization before returning or
mutating it.

| Operation | Permission key | Resource | Token context |
| --- | --- | --- | --- |
| `listProjects` | `project:read` | authenticated organization | organization access token |
| `createProject` | `project:create` | authenticated organization | organization access token |
| `listCases` | `case:read` | authenticated organization | organization access token |
| `createCase` | `case:create` | authenticated organization | organization access token |
| `getCase` | `case:read` | path `caseId` | organization access token |
| `listCaseMessages` | `case:read` | path `caseId` | organization access token |
| `sendCaseMessage` | `case:message:send` | path `caseId` | organization access token |
| `createTaskQuote` | `case:quote:create` | path `caseId` | organization access token |
| `startTask` | `case:task:start` | path `caseId` | organization access token |
| `pauseCase` | `case:pause` | path `caseId` | organization access token |
| `resumeCase` | `case:resume` | path `caseId` | organization access token |
| `stopCase` | `case:stop` | path `caseId` | organization access token |
| `revokeCaseAccess` | `case:access:revoke` | path `caseId` | organization access token |
| `getCaseReport` | `case:report:read` | path `caseId` | organization access token |
| `getCasePlan` | `case:plan:read` | path `caseId` | organization access token |
| `decideCasePlan` | `case:plan:decide` | path `caseId` | organization access token |
| `issueCaseStreamToken` | `case:events:read` | path `caseId` | organization access token |
| `streamCaseEvents` | `case:events:read` | path `caseId` | short-lived case stream token |
| `runCaseAgentInference` | `case:agent:inference` | path `caseId` | short-lived case agent token |

The Control Plane workload calls
`platform.v1.AuthorizationService/CheckPermission` with the user's
organization-scoped access token and the operation metadata above. Its mTLS
client certificate uses the exact URI SAN
`urn:atunse:service:control-plane` and is authorized only for
`platform.permission:check`. This is a global workload identity, not an
organization grant: Platform derives user and organization authority from the
validated user token and checks the requested resource. The SSE operation
validates a short-lived token issued for one organization, case, and
`case:events:read`; it does not accept or repeat the long-lived user token.

`runCaseAgentInference` is an internal sandbox operation and does not use a
customer access token or Platform `CheckPermission`. The Control Plane issues
its short-lived bearer token only to the runner for one case and organization,
with audience `atunse-control-plane` and scope `case:agent:inference`. The
endpoint verifies the token's case against the path, confirms the case is
still active and not revoked, and derives organization authority from the
verified token and stored case. It never trusts an organization ID in the
request body. The endpoint accepts only the tier, step, bounded messages, and
output limit; model aliases are selected by trusted server configuration.
Provider credentials stay in the private model proxy, not the runner.

The URI SAN and RPC scope define the logical service principal; they do not
constitute proof that a certificate has been issued or deployed. Do not enable
the protected API until the presented certificate, trust roots, and Platform
mapping have been verified in the target environment.

Customer/staff tokens have an explicit `token_scope`. User-scoped tokens have
no `org_id`, roles, or permissions and are limited to account and organization
discovery operations. Organization-scoped tokens require an `org_id`; Auth may
issue one only after Platform resolves an active membership and returns the
current role and permission keys. The organization ID submitted during
selection is an untrusted selector, not authorization evidence. The
`ResolveOrganizationAccess` RPC is a narrowly scoped, mTLS-authenticated
cross-organization lookup for Auth; inactive or missing memberships must not
produce a token.

## Waitlist admission and access state

Customer tokens carry an `access_state` claim (`waitlisted`, `active`,
`suspended`). Waitlisted users may call only `WaitlistService` and auth/session
endpoints; Platform, Billing, Media and Control Plane reject non-active access
on every other operation. Services revalidate through
`AuthorizationService/GetAccessState` (mTLS scope `platform.access:read`) when
the claim is stale, so admission takes effect at token refresh or the next
status check rather than at token expiry. Admitted users never return to
`waitlisted`; suspension is a separate state applied by staff.

`WaitlistAdminService` requires staff-realm tokens; each RPC maps to exactly
one `waitlist.*` permission key resolved by Platform. `AdmitAll` and
`SetWaitlistMode(OPEN)` additionally require a recorded reason and, when the
deployment flag is enabled, a second approver. Leaderboard and waitlist-status
responses are user-scoped and never contain email addresses.
