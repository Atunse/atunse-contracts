package fakes

import (
	"context"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	auditv1 "atunse-contracts/atunse/audit/v1"
	billingv1 "atunse-contracts/atunse/billing/v1"
	corev1 "atunse-contracts/atunse/core/v1"
	eventsv1 "atunse-contracts/atunse/events/v1"
	gatewayv1 "atunse-contracts/atunse/gateway/v1"
	mediav1 "atunse-contracts/atunse/media/v1"
	platformv1 "atunse-contracts/atunse/platform/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"strings"
)

const (
	orgA = "ef913cb1-23a5-43d6-a93d-23775122a891"
	orgB = "d60b20e1-2be2-4cce-b23d-7eb1cf70e97d"
)

func testContext(orgID string, scopes ...string) context.Context {
	return WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-test",
		SubjectId:   "test-service",
		OrgId:       &corev1.OrgId{Value: orgID},
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
		Permissions: scopes,
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	})
}

func TestAuditFakeStampsTenantAndVerifiesChain(t *testing.T) {
	fake := NewAuditFake()
	request := &auditv1.AppendEventRequest{
		Event: &auditv1.AuditEventDraft{
			EventId:      &corev1.EventId{Value: "a61f5c13-e9df-4e8d-a5e7-8808862fb922"},
			ActorType:    eventsv1.AuditActorType_AUDIT_ACTOR_TYPE_SYSTEM,
			ActorId:      "control-plane",
			Action:       "case.created",
			ResourceType: "case",
			ResourceId:   "c809ec05-5b58-462b-94f1-38d13e59ee31",
			OccurredAt:   timestamppb.Now(),
		},
		IdempotencyKey: "audit-1",
	}
	ctx := testContext(orgA, "audit.event:append", "audit.event:read", "audit.chain:verify")
	first, err := fake.AppendEvent(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fake.AppendEvent(ctx, &auditv1.AppendEventRequest{
		Event:          &auditv1.AuditEventDraft{EventId: &corev1.EventId{Value: "bfe732ca-61a8-4a02-a8b8-2f2c8206f2f1"}},
		IdempotencyKey: "audit-2",
	}); err != nil {
		t.Fatalf("append with optional timestamp and trace omitted: %v", err)
	}
	replayed, err := fake.AppendEvent(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if first.GetChainHash() != replayed.GetChainHash() {
		t.Fatal("idempotent append returned a different chain hash")
	}
	if first.GetStatus() != auditv1.AppendEventStatus_APPEND_EVENT_STATUS_PERSISTED {
		t.Fatalf("in-memory audit fake status = %v, want PERSISTED", first.GetStatus())
	}
	if first.GetEvent().GetOrgId().GetValue() != orgA {
		t.Fatal("audit fake did not derive org_id from verified claims")
	}
	listed, err := fake.ListEvents(ctx, &auditv1.ListEventsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetEvents()) != 2 {
		t.Fatalf("got %d events, want 2", len(listed.GetEvents()))
	}
	verified, err := fake.VerifyChain(ctx, &auditv1.VerifyChainRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !verified.GetValid() {
		t.Fatal("audit chain did not verify")
	}

	otherTenant, err := fake.ListEvents(testContext(orgB, "audit.event:read"), &auditv1.ListEventsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(otherTenant.GetEvents()) != 0 {
		t.Fatal("audit fake leaked events across tenants")
	}
}

func TestAuditFakeListsResourceEventsAfterSequenceInOrder(t *testing.T) {
	fake := NewAuditFake()
	ctx := testContext(orgA, "audit.event:append", "audit.event:read")
	caseID := "c809ec05-5b58-462b-94f1-38d13e59ee31"
	otherCaseID := "9fd730a6-7824-4f98-9920-aeaee09f3bc8"
	for index, resourceID := range []string{caseID, otherCaseID, caseID, caseID} {
		_, err := fake.AppendEvent(ctx, &auditv1.AppendEventRequest{
			Event: &auditv1.AuditEventDraft{
				EventId:      &corev1.EventId{Value: fmt.Sprintf("event-%d", index+1)},
				Action:       "case.activity",
				ResourceType: "case",
				ResourceId:   resourceID,
				OccurredAt:   timestamppb.Now(),
			},
			IdempotencyKey: fmt.Sprintf("event-%d", index+1),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	response, err := fake.ListEvents(ctx, &auditv1.ListEventsRequest{
		Page:          &corev1.PageRequest{PageSize: 1},
		ResourceType:  "case",
		ResourceId:    caseID,
		AfterSequence: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.GetEvents()) != 1 || response.GetEvents()[0].GetSequence() != 3 {
		t.Fatalf("case-scoped cursor page = %+v, want sequence 3", response.GetEvents())
	}
	if response.GetNextAfterSequence() != 3 || !response.GetPageInfo().GetHasMore() {
		t.Fatalf("cursor metadata = %+v, want next sequence 3 and more events", response)
	}

	response, err = fake.ListEvents(ctx, &auditv1.ListEventsRequest{
		Page:          &corev1.PageRequest{PageSize: 10},
		ResourceType:  "case",
		ResourceId:    caseID,
		AfterSequence: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.GetEvents()) != 1 || response.GetEvents()[0].GetSequence() != 4 ||
		response.GetNextAfterSequence() != 4 {
		t.Fatalf("next cursor page = %+v, want sequence 4", response)
	}
	empty, err := fake.ListEvents(ctx, &auditv1.ListEventsRequest{
		ResourceType:  "case",
		ResourceId:    caseID,
		AfterSequence: 4,
	})
	if err != nil || len(empty.GetEvents()) != 0 || empty.GetNextAfterSequence() != 4 {
		t.Fatalf("empty cursor page = (%+v, %v), want an unchanged cursor", empty, err)
	}
	if _, err := fake.ListEvents(ctx, &auditv1.ListEventsRequest{AfterSequence: 1}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("unscoped sequence cursor error = %v, want invalid argument", err)
	}
}

func TestGatewayFakeRequiresApprovalAndSnapshot(t *testing.T) {
	fake := NewGatewayFake()
	ctx := testContext(orgA,
		"gateway.public-check",
		"gateway.plan:create",
		"gateway.snapshot",
		"gateway.apply",
		"gateway.verify",
		"gateway.restore",
	)
	check, err := fake.PublicCheck(ctx, &gatewayv1.PublicCheckRequest{
		Hostname: "example.test",
		Kind:     gatewayv1.PublicCheckKind_PUBLIC_CHECK_KIND_DNS,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !check.GetCompleted() || check.GetObservations()[0].GetStatus() != "fixture-only" {
		t.Fatal("public check fake should return fixture-only output")
	}
	if _, err := fake.PublicCheck(ctx, &gatewayv1.PublicCheckRequest{
		Hostname: "http://127.0.0.1",
		Kind:     gatewayv1.PublicCheckKind_PUBLIC_CHECK_KIND_DNS,
	}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("URL input error = %v, want invalid argument", err)
	}

	created, err := fake.CreatePlan(ctx, &gatewayv1.CreatePlanRequest{
		CaseId: &corev1.CaseId{Value: "c809ec05-5b58-462b-94f1-38d13e59ee31"},
		Goal:   "fix the test fixture",
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := created.GetPlan()
	snapshot, err := fake.SnapshotPlan(ctx, &gatewayv1.SnapshotPlanRequest{
		PlanId:         plan.GetPlanId(),
		PlanHash:       plan.GetPlanHash(),
		IdempotencyKey: "snapshot-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	approval := &corev1.ApprovalId{Value: "b018c7ba-5b85-4be6-b267-a43e5a6829a3"}
	if _, err := fake.ApplyPlan(ctx, &gatewayv1.ApplyPlanRequest{
		PlanId:         plan.GetPlanId(),
		PlanHash:       plan.GetPlanHash(),
		ApprovalId:     approval,
		SnapshotId:     snapshot.GetSnapshotId(),
		IdempotencyKey: "apply-before-approval",
	}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("apply without approval error = %v, want permission denied", err)
	}
	if err := fake.ApprovePlan(plan.GetPlanId().GetValue(), plan.GetPlanHash(), approval); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.ApplyPlan(ctx, &gatewayv1.ApplyPlanRequest{
		PlanId:         plan.GetPlanId(),
		PlanHash:       plan.GetPlanHash(),
		ApprovalId:     approval,
		SnapshotId:     &corev1.SnapshotId{Value: "a2f50e5f-b941-49f6-aebb-2196ace68692"},
		IdempotencyKey: "apply-without-snapshot",
	}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("apply without snapshot error = %v, want failed precondition", err)
	}
	applied, err := fake.ApplyPlan(ctx, &gatewayv1.ApplyPlanRequest{
		PlanId:         plan.GetPlanId(),
		PlanHash:       plan.GetPlanHash(),
		ApprovalId:     approval,
		SnapshotId:     snapshot.GetSnapshotId(),
		IdempotencyKey: "apply-1",
	})
	if err != nil || !applied.GetAccepted() {
		t.Fatalf("ApplyPlan = (%v, %v), want accepted", applied, err)
	}
	verified, err := fake.VerifyPlan(ctx, &gatewayv1.VerifyPlanRequest{PlanId: plan.GetPlanId(), PlanHash: plan.GetPlanHash()})
	if err != nil || !verified.GetPassed() {
		t.Fatalf("VerifyPlan = (%v, %v), want passed", verified, err)
	}
	restored, err := fake.RestoreSnapshot(ctx, &gatewayv1.RestoreSnapshotRequest{
		SnapshotId:     snapshot.GetSnapshotId(),
		IdempotencyKey: "restore-1",
	})
	if err != nil || !restored.GetRestored() || !restored.GetVerified() {
		t.Fatalf("RestoreSnapshot = (%v, %v), want verified restore", restored, err)
	}
}

func TestBillingFakeIsIdempotentAndTenantScoped(t *testing.T) {
	fake, err := NewBillingFake(
		&corev1.Money{MinorUnits: 100, CurrencyCode: "USD"},
		&corev1.Money{MinorUnits: 1000, CurrencyCode: "USD"},
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx := testContext(orgA, "billing.quote:read", "billing.hold:create", "billing.hold:release", "billing.hold:capture", "billing.wallet:read", "billing.payment:refund")
	quote, err := fake.Quote(ctx, &billingv1.QuoteRequest{
		CaseId:       &corev1.CaseId{Value: "c809ec05-5b58-462b-94f1-38d13e59ee31"},
		ProblemClass: "dns",
	})
	if err != nil {
		t.Fatal(err)
	}
	createRequest := &billingv1.CreateHoldRequest{QuoteId: quote.GetQuoteId(), IdempotencyKey: "hold-1"}
	first, err := fake.CreateHold(ctx, createRequest)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := fake.CreateHold(ctx, createRequest)
	if err != nil {
		t.Fatal(err)
	}
	if first.GetHoldId().GetValue() != replayed.GetHoldId().GetValue() {
		t.Fatal("idempotent hold creation returned different hold ids")
	}
	if first.GetOrgId().GetValue() != orgA {
		t.Fatal("hold fake did not stamp the verified organization")
	}
	otherBalance, err := fake.WalletBalance(testContext(orgB, "billing.wallet:read"), &billingv1.WalletBalanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if otherBalance.GetAvailable().GetMinorUnits() != 1000 {
		t.Fatal("wallet balance was shared across organizations")
	}
	if _, err := fake.ReleaseHold(testContext(orgB, "billing.hold:release"), &billingv1.ReleaseHoldRequest{
		HoldId:         first.GetHoldId(),
		IdempotencyKey: "wrong-org",
	}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("cross-tenant release error = %v, want not found", err)
	}
	if _, err := fake.ReleaseHold(ctx, &billingv1.ReleaseHoldRequest{
		HoldId:         first.GetHoldId(),
		IdempotencyKey: "release-1",
	}); err != nil {
		t.Fatal(err)
	}
	balance, err := fake.WalletBalance(ctx, &billingv1.WalletBalanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if balance.GetAvailable().GetMinorUnits() != 1000 || balance.GetHeld().GetMinorUnits() != 0 {
		t.Fatalf("balance after hold release = (%d, %d), want (1000, 0)",
			balance.GetAvailable().GetMinorUnits(), balance.GetHeld().GetMinorUnits())
	}
	secondHold, err := fake.CreateHold(ctx, &billingv1.CreateHoldRequest{
		QuoteId:        quote.GetQuoteId(),
		IdempotencyKey: "hold-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	captured, err := fake.CaptureHold(ctx, &billingv1.CaptureHoldRequest{
		HoldId:         secondHold.GetHoldId(),
		ActualAmount:   &corev1.Money{MinorUnits: 60, CurrencyCode: "USD"},
		IdempotencyKey: "capture-1",
	})
	if err != nil || captured.GetState() != billingv1.HoldState_HOLD_STATE_CAPTURED {
		t.Fatalf("CaptureHold = (%v, %v), want captured", captured, err)
	}
	balance, err = fake.WalletBalance(ctx, &billingv1.WalletBalanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if balance.GetAvailable().GetMinorUnits() != 940 || balance.GetHeld().GetMinorUnits() != 0 {
		t.Fatalf("balance after partial capture = (%d, %d), want (940, 0)",
			balance.GetAvailable().GetMinorUnits(), balance.GetHeld().GetMinorUnits())
	}
	paymentID := &corev1.PaymentId{Value: "029ed5cc-7863-4431-93b1-4f90adf0db3d"}
	if err := fake.RegisterPayment(orgA, paymentID, &corev1.Money{MinorUnits: 100, CurrencyCode: "USD"}); err != nil {
		t.Fatal(err)
	}
	refund, err := fake.RefundPayment(ctx, &billingv1.RefundPaymentRequest{
		PaymentId:      paymentID,
		Amount:         &corev1.Money{MinorUnits: 80, CurrencyCode: "USD"},
		IdempotencyKey: "refund-1",
	})
	if err != nil || refund.GetAmount().GetMinorUnits() != 80 {
		t.Fatalf("RefundPayment = (%v, %v), want an 80-unit refund", refund, err)
	}
	if _, err := fake.RefundPayment(ctx, &billingv1.RefundPaymentRequest{
		PaymentId:      paymentID,
		Amount:         &corev1.Money{MinorUnits: 30, CurrencyCode: "USD"},
		IdempotencyKey: "refund-2",
	}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("refund above remaining payment error = %v, want failed precondition", err)
	}
}

func TestMediaFakeQuarantinesAndScopesUploads(t *testing.T) {
	fake := NewMediaFake()
	ctx := testContext(orgA, "media.upload:create", "media.upload:confirm", "media.read", "media.delete")
	upload, err := fake.IssueUpload(ctx, &mediav1.IssueUploadRequest{
		Purpose:             "case-evidence",
		DeclaredContentType: "image/png",
		DeclaredSizeBytes:   128,
		IdempotencyKey:      "upload-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := upload.GetUploadUrl(); !strings.HasPrefix(got, "https://upload.invalid/") {
		t.Fatalf("upload URL = %q, want .invalid fake URL", got)
	}
	if got := upload.GetRequiredHeaders()["Content-Type"]; got != "image/png" {
		t.Fatalf("required upload Content-Type = %q, want image/png", got)
	}
	confirmed, err := fake.ConfirmUpload(ctx, &mediav1.ConfirmUploadRequest{
		UploadId:       upload.GetUploadId(),
		IdempotencyKey: "confirm-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	mediaID := confirmed.GetMedia().GetMediaId().GetValue()
	if confirmed.GetMedia().GetState() != mediav1.MediaState_MEDIA_STATE_QUARANTINED {
		t.Fatal("confirmed uploads must remain quarantined")
	}
	if _, err := fake.GetDownloadUrl(ctx, &mediav1.GetDownloadUrlRequest{
		MediaId: confirmed.GetMedia().GetMediaId(),
	}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("download from quarantined object error = %v, want failed precondition", err)
	}
	if _, err := fake.GetDownloadUrl(testContext(orgB, "media.read"), &mediav1.GetDownloadUrlRequest{
		MediaId: confirmed.GetMedia().GetMediaId(),
	}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("cross-tenant media read error = %v, want not found", err)
	}
	if err := fake.MarkReady(orgA, mediaID); err != nil {
		t.Fatal(err)
	}
	download, err := fake.GetDownloadUrl(ctx, &mediav1.GetDownloadUrlRequest{
		MediaId: confirmed.GetMedia().GetMediaId(),
	})
	if err != nil || download.GetDownloadUrl() == "" {
		t.Fatalf("GetDownloadUrl = (%v, %v), want fake URL", download, err)
	}
}

func TestPlatformFakeChecksPermissionFromRegisteredToken(t *testing.T) {
	fake := NewPlatformFake()
	ctx := testContext(orgA, "platform.permission:check", "platform.membership:read", "platform.grant:read")
	accessToken := "fixture-user-access-token"
	userClaims := &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-app",
		SubjectId:   "user-1",
		OrgId:       &corev1.OrgId{Value: orgA},
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_CUSTOMER,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
		Permissions: []string{"case:read"},
		IssuedAt:    timestamppb.Now(),
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	}
	if err := fake.RegisterUserAccessToken(accessToken, userClaims); err != nil {
		t.Fatal(err)
	}
	allowed, err := fake.CheckPermission(ctx, &platformv1.CheckPermissionRequest{
		PermissionKey:   "case:read",
		UserAccessToken: accessToken,
	})
	if err != nil || !allowed.GetAllowed() {
		t.Fatalf("CheckPermission = (%v, %v), want allowed", allowed, err)
	}
	denied, err := fake.CheckPermission(ctx, &platformv1.CheckPermissionRequest{
		PermissionKey:   "billing:refund",
		UserAccessToken: accessToken,
	})
	if err != nil || denied.GetAllowed() {
		t.Fatalf("CheckPermission = (%v, %v), want denied", denied, err)
	}
	otherTenantToken := "fixture-other-tenant-token"
	otherTenantClaims := &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-app",
		SubjectId:   "user-2",
		OrgId:       &corev1.OrgId{Value: orgB},
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
		Permissions: []string{"case:read"},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	}
	if err := fake.RegisterUserAccessToken(otherTenantToken, otherTenantClaims); err != nil {
		t.Fatal(err)
	}
	crossTenantDecision, err := fake.CheckPermission(ctx, &platformv1.CheckPermissionRequest{
		PermissionKey:   "case:read",
		UserAccessToken: otherTenantToken,
	})
	if err != nil || crossTenantDecision.GetAllowed() {
		t.Fatalf("cross-tenant permission check = (%v, %v), want denied", crossTenantDecision, err)
	}
	userScopedToken := "fixture-user-scoped-token"
	userScopedClaims := &platformv1.TokenClaims{
		Issuer:     "https://identity.invalid",
		Audience:   "atunse-platform",
		SubjectId:  "user-1",
		Realm:      platformv1.IdentityRealm_IDENTITY_REALM_CUSTOMER,
		TokenScope: platformv1.TokenScope_TOKEN_SCOPE_USER,
		ExpiresAt:  timestamppb.New(time.Now().Add(time.Hour)),
	}
	if err := fake.RegisterUserAccessToken(userScopedToken, userScopedClaims); err != nil {
		t.Fatal(err)
	}
	userScopedDecision, err := fake.CheckPermission(ctx, &platformv1.CheckPermissionRequest{
		PermissionKey:   "case:read",
		UserAccessToken: userScopedToken,
	})
	if err != nil || userScopedDecision.GetAllowed() {
		t.Fatalf("user-scoped token permission check = (%v, %v), want denied", userScopedDecision, err)
	}
	membership := &platformv1.Membership{
		MembershipId: &corev1.MembershipId{Value: "4e4877f9-25a8-46ae-bcb0-a3a1c3539aa8"},
		UserId:       &corev1.UserId{Value: "user-1"},
		Roles:        []string{"owner"},
		Active:       true,
	}
	if err := fake.AddMembership(orgA, membership); err != nil {
		t.Fatal(err)
	}
	got, err := fake.GetMembership(ctx, &platformv1.GetMembershipRequest{UserId: membership.GetUserId()})
	if err != nil || got.GetMembership().GetOrgId().GetValue() != orgA {
		t.Fatalf("GetMembership = (%v, %v), want tenant-scoped membership", got, err)
	}
	if _, err := fake.GetMembership(testContext(orgB, "platform.membership:read"), &platformv1.GetMembershipRequest{
		UserId: membership.GetUserId(),
	}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("cross-tenant membership lookup error = %v, want not found", err)
	}
	if err := fake.AddMembership(orgA, &platformv1.Membership{
		MembershipId: &corev1.MembershipId{Value: "28e4f389-7962-4c48-bfaa-5f836de58938"},
		UserId:       &corev1.UserId{Value: "user-1"},
		Roles:        []string{"owner"},
		Permissions:  []string{"case:read", "billing:read"},
		Active:       true,
	}); err != nil {
		t.Fatal(err)
	}
	resolved, err := fake.ResolveOrganizationAccess(
		WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
			Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
			Permissions: []string{"platform.membership:resolve"},
			ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
		}),
		&platformv1.ResolveOrganizationAccessRequest{
			UserId: &corev1.UserId{Value: "user-1"},
			OrgId:  &corev1.OrgId{Value: orgA},
		},
	)
	if err != nil || !resolved.GetMembership().GetActive() ||
		resolved.GetMembership().GetOrgId().GetValue() != orgA ||
		len(resolved.GetMembership().GetRoles()) != 1 ||
		len(resolved.GetMembership().GetPermissions()) != 2 {
		t.Fatalf("ResolveOrganizationAccess = (%v, %v), want current active membership, roles and permissions", resolved, err)
	}
	if _, err := fake.ResolveOrganizationAccess(
		WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
			Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
			Permissions: []string{"platform.membership:resolve"},
			ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
		}),
		&platformv1.ResolveOrganizationAccessRequest{
			UserId: &corev1.UserId{Value: "user-1"},
			OrgId:  &corev1.OrgId{Value: orgB},
		},
	); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("selected organization without membership error = %v, want not found", err)
	}
	if err := fake.AddMembership(orgB, &platformv1.Membership{
		MembershipId: &corev1.MembershipId{Value: "3eb8137b-4980-4b7f-963d-187721b26372"},
		UserId:       &corev1.UserId{Value: "user-1"},
		Roles:        []string{"owner"},
		Active:       false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.ResolveOrganizationAccess(
		WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
			Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
			Permissions: []string{"platform.membership:resolve"},
			ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
		}),
		&platformv1.ResolveOrganizationAccessRequest{
			UserId: &corev1.UserId{Value: "user-1"},
			OrgId:  &corev1.OrgId{Value: orgB},
		},
	); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("inactive membership resolution error = %v, want not found", err)
	}
	if _, err := fake.ResolveOrganizationAccess(
		testContext(orgA, "platform.membership:resolve"),
		&platformv1.ResolveOrganizationAccessRequest{
			UserId: &corev1.UserId{Value: "user-1"},
			OrgId:  &corev1.OrgId{Value: orgA},
		},
	); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("organization-bound caller on global resolver error = %v, want unauthenticated", err)
	}
	grantID := &corev1.GrantId{Value: "66750536-5380-4b67-875a-48b87d7cc4be"}
	if err := fake.AddGrant(orgA, grantID, &platformv1.GetGrantResponse{
		Provider:    "fixture-provider",
		ResourceRef: "resource-1",
		Scopes:      []string{"read"},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	grant, err := fake.GetGrant(ctx, &platformv1.GetGrantRequest{GrantId: grantID})
	if err != nil || grant.GetOrgId().GetValue() != orgA {
		t.Fatalf("GetGrant = (%v, %v), want tenant-scoped grant", grant, err)
	}
}

func TestPlatformFakeIssuesNarrowServiceDelegation(t *testing.T) {
	fake := NewPlatformFake()
	accessToken := "fixture-user-access-token"
	if err := fake.RegisterUserAccessToken(accessToken, &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-app",
		SubjectId:   "user-1",
		OrgId:       &corev1.OrgId{Value: orgA},
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_CUSTOMER,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
		Permissions: []string{"case:events:read"},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	serviceContext := WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		Issuer:      "spiffe://atunse/control-plane-delegation",
		Audience:    "atunse-platform",
		SubjectId:   "urn:atunse:service:control-plane-delegation",
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
		Permissions: []string{"platform.delegation:issue"},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	})
	request := &platformv1.IssueServiceDelegationRequest{
		UserAccessToken:        accessToken,
		Audience:               "urn:atunse:service:audit-forwarder",
		SourcePermissionKey:    "case:events:read",
		DelegatedPermissionKey: "audit.event:read",
		ResourceType:           "case",
		ResourceId:             "c809ec05-5b58-462b-94f1-38d13e59ee31",
	}
	response, err := fake.IssueServiceDelegation(serviceContext, request)
	if err != nil || response.GetDelegationToken() == "" ||
		response.GetExpiresAt().AsTime().After(time.Now().Add(2*time.Minute)) {
		t.Fatalf("IssueServiceDelegation = (%v, %v), want short-lived synthetic fixture token", response, err)
	}

	deniedRequests := []*platformv1.IssueServiceDelegationRequest{
		{
			UserAccessToken:        accessToken,
			Audience:               "urn:atunse:service:billing",
			SourcePermissionKey:    "case:events:read",
			DelegatedPermissionKey: "billing.quote:read",
			ResourceType:           "case",
			ResourceId:             request.GetResourceId(),
		},
		{
			UserAccessToken:        accessToken,
			Audience:               request.GetAudience(),
			SourcePermissionKey:    request.GetSourcePermissionKey(),
			DelegatedPermissionKey: request.GetDelegatedPermissionKey(),
			ResourceType:           "organization",
			ResourceId:             orgA,
		},
	}
	for _, deniedRequest := range deniedRequests {
		if _, err := fake.IssueServiceDelegation(serviceContext, deniedRequest); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Fatalf("IssueServiceDelegation invalid mapping error = %v, want permission denied", err)
		}
	}
	serviceActorToken := "fixture-service-actor-token"
	if err := fake.RegisterUserAccessToken(serviceActorToken, &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-app",
		SubjectId:   "service-1",
		OrgId:       &corev1.OrgId{Value: orgA},
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
		Permissions: []string{"case:events:read"},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	serviceActorRequest := proto.Clone(request).(*platformv1.IssueServiceDelegationRequest)
	serviceActorRequest.UserAccessToken = serviceActorToken
	if _, err := fake.IssueServiceDelegation(serviceContext, serviceActorRequest); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("service actor token error = %v, want unauthenticated", err)
	}
	if _, err := fake.IssueServiceDelegation(testContext(orgA, "platform.delegation:issue"), request); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("organization-bound caller error = %v, want unauthenticated", err)
	}
}

func TestFakesRejectMissingScopeAndExpiredClaims(t *testing.T) {
	fake := NewAuditFake()
	_, err := fake.ListEvents(testContext(orgA), &auditv1.ListEventsRequest{})
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("missing scope error = %v, want permission denied", err)
	}
	expired := WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		OrgId:       &corev1.OrgId{Value: orgA},
		ExpiresAt:   timestamppb.New(time.Now().Add(-time.Minute)),
		Permissions: []string{"audit.event:read"},
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION,
	})
	_, err = fake.ListEvents(expired, &auditv1.ListEventsRequest{})
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("expired claims error = %v, want unauthenticated", err)
	}
}
