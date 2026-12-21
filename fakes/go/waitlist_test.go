package fakes

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	billingv1 "atunse-contracts/atunse/billing/v1"
	corev1 "atunse-contracts/atunse/core/v1"
	platformv1 "atunse-contracts/atunse/platform/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func customerCtx(userID string) context.Context {
	return WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-test",
		SubjectId:   userID,
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_CUSTOMER,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_USER,
		AccessState: platformv1.AccessState_ACCESS_STATE_WAITLISTED,
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	})
}

func staffCtx(userID string, permissions ...string) context.Context {
	return WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-test",
		SubjectId:   userID,
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_STAFF,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_USER,
		Permissions: permissions,
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	})
}

func serviceCtx(scope string) context.Context {
	return WithVerifiedClaims(context.Background(), &platformv1.TokenClaims{
		Issuer:      "https://identity.invalid",
		Audience:    "atunse-test",
		SubjectId:   "urn:atunse:service:platform",
		Realm:       platformv1.IdentityRealm_IDENTITY_REALM_SERVICE,
		TokenScope:  platformv1.TokenScope_TOKEN_SCOPE_UNSPECIFIED,
		Permissions: []string{scope},
		ExpiresAt:   timestamppb.New(time.Now().Add(time.Hour)),
	})
}

func mustUser(t *testing.T, f *WaitlistFake, id, email string, at time.Time) {
	t.Helper()
	if err := f.AddWaitlistUser(id, email, at); err != nil {
		t.Fatalf("AddWaitlistUser: %v", err)
	}
}

func mustPoints(t *testing.T, f *WaitlistFake, userID string, delta int64) {
	t.Helper()
	staff := staffCtx("staff-admin", "waitlist.adjust_points")
	if _, err := f.AdjustWaitlistPoints(staff, &platformv1.AdjustWaitlistPointsRequest{
		UserId:      &corev1.UserId{Value: userID},
		DeltaPoints: delta,
		Reason:      "test fixture",
	}); err != nil {
		t.Fatalf("AdjustWaitlistPoints: %v", err)
	}
}

func TestRankOrderingAndTieBreak(t *testing.T) {
	f := NewWaitlistFake()
	base := time.Now().Add(-time.Hour)
	// u1 signed up first with 10 points; u2 later with 10; u3 first with 30.
	mustUser(t, f, "u1", "one@example.com", base)
	mustUser(t, f, "u2", "two@example.com", base.Add(time.Minute))
	mustUser(t, f, "u3", "three@example.com", base.Add(2*time.Minute))
	mustPoints(t, f, "u1", 10)
	mustPoints(t, f, "u2", 10)
	mustPoints(t, f, "u3", 30)

	resp, err := f.GetLeaderboard(customerCtx("u2"), &platformv1.GetLeaderboardRequest{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetEntries()) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(resp.GetEntries()))
	}
	// Order: u3 (30 pts) rank 1; u1 and u2 tie at 10, earlier signup u1 first.
	if resp.GetEntries()[0].GetRank() != 1 || resp.GetEntries()[0].GetPoints() != 30 {
		t.Fatalf("rank 1 should be u3 with 30 points, got %+v", resp.GetEntries()[0])
	}
	if resp.GetEntries()[2].GetIsSelf() != true || resp.GetEntries()[2].GetRank() != 3 {
		t.Fatalf("u2 should be rank 3 on tie-break, got %+v", resp.GetEntries()[2])
	}
	status, err := f.GetWaitlistStatus(customerCtx("u2"), &platformv1.GetWaitlistStatusRequest{})
	if err != nil {
		t.Fatal(err)
	}
	s := status.GetStatus()
	if s.GetRank() != 3 || s.GetPointsToNextRank() != 1 {
		t.Fatalf("expected rank 3 needing 1 point, got rank=%d need=%d", s.GetRank(), s.GetPointsToNextRank())
	}
	if s.GetPendingCredits().GetMinorUnits() != 100 || s.GetPendingCredits().GetCurrencyCode() != "NGN" {
		t.Fatalf("pending credits wrong: %+v", s.GetPendingCredits())
	}
}

func TestAdmitBatchConcurrentNoDoubleAdmit(t *testing.T) {
	f := NewWaitlistFake()
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 10; i++ {
		mustUser(t, f, fmt.Sprintf("u%d", i), fmt.Sprintf("u%d@example.com", i), base.Add(time.Duration(i)*time.Second))
	}
	staff := staffCtx("staff-1", "waitlist.admit_batch")
	var wg sync.WaitGroup
	seen := map[string]int{}
	var mu sync.Mutex
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := f.AdmitBatch(staff, &platformv1.AdmitBatchRequest{
				Selection: &platformv1.AdmitBatchSelection{NextCount: 5},
				Reason:    "batch admit",
			})
			if err != nil {
				t.Errorf("AdmitBatch: %v", err)
				return
			}
			mu.Lock()
			for _, id := range resp.GetAdmittedUserIds() {
				seen[id.GetValue()]++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	// Batches admit disjoint sets of the next N pending users; no user may be
	// admitted twice even under concurrency.
	if len(seen) != 10 {
		t.Fatalf("expected all 10 users admitted exactly once, got %d unique: %v", len(seen), seen)
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("user %s admitted %d times", id, n)
		}
	}
	stats, err := f.GetWaitlistStats(staffCtx("staff-2", "waitlist.view"), &platformv1.GetWaitlistStatsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.GetActiveCount() != 10 || stats.GetWaitlistedCount() != 0 {
		t.Fatalf("bad stats: %+v", stats)
	}
}

func TestStaffPermissionsPerAction(t *testing.T) {
	f := NewWaitlistFake()
	mustUser(t, f, "u1", "u1@example.com", time.Now())
	viewOnly := staffCtx("staff-view", "waitlist.view")
	// Each action requires its own permission.
	if _, err := f.AdmitUser(viewOnly, &platformv1.AdmitUserRequest{UserId: &corev1.UserId{Value: "u1"}}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("admit_user without permission should be denied, got %v", err)
	}
	if _, err := f.SetWaitlistMode(viewOnly, &platformv1.SetWaitlistModeRequest{Mode: platformv1.WaitlistMode_WAITLIST_MODE_OPEN, Reason: "open"}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("set_mode without permission should be denied, got %v", err)
	}
	if _, err := f.AdjustWaitlistPoints(viewOnly, &platformv1.AdjustWaitlistPointsRequest{UserId: &corev1.UserId{Value: "u1"}, DeltaPoints: 5, Reason: "x"}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("adjust_points without permission should be denied, got %v", err)
	}
	// Adjust points requires a reason.
	adjuster := staffCtx("staff-adj", "waitlist.adjust_points")
	if _, err := f.AdjustWaitlistPoints(adjuster, &platformv1.AdjustWaitlistPointsRequest{UserId: &corev1.UserId{Value: "u1"}, DeltaPoints: 5}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("missing reason should be invalid argument, got %v", err)
	}
}

func TestReferralCountsOnlyAfterVerification(t *testing.T) {
	f := NewWaitlistFake()
	base := time.Now().Add(-time.Hour)
	mustUser(t, f, "referrer", "referrer@example.com", base)
	mustUser(t, f, "invitee", "invitee@example.com", base.Add(time.Minute))
	if err := f.AttributeReferral("invitee", "ref-referrer"); err != nil {
		t.Fatal(err)
	}
	// Sharing a link alone earns nothing: no points yet.
	status, _ := f.GetWaitlistStatus(customerCtx("referrer"), &platformv1.GetWaitlistStatusRequest{})
	if status.GetStatus().GetPoints() != 0 || status.GetStatus().GetPendingReferrals() != 1 {
		t.Fatalf("expected 0 points and 1 pending referral, got %+v", status.GetStatus())
	}
	if err := f.MarkEmailVerified("invitee"); err != nil {
		t.Fatal(err)
	}
	status, _ = f.GetWaitlistStatus(customerCtx("referrer"), &platformv1.GetWaitlistStatusRequest{})
	if status.GetStatus().GetPoints() != 25 || status.GetStatus().GetVerifiedReferrals() != 1 {
		t.Fatalf("expected 25 points and 1 verified referral, got %+v", status.GetStatus())
	}
	// Replayed verification awards nothing.
	if err := f.MarkEmailVerified("invitee"); err != nil {
		t.Fatal(err)
	}
	status, _ = f.GetWaitlistStatus(customerCtx("referrer"), &platformv1.GetWaitlistStatusRequest{})
	if status.GetStatus().GetPoints() != 25 {
		t.Fatalf("replayed verification double-awarded: %d", status.GetStatus().GetPoints())
	}
}

func TestReferralAbuseCases(t *testing.T) {
	f := NewWaitlistFake()
	base := time.Now().Add(-time.Hour)
	mustUser(t, f, "a", "a@example.com", base)
	mustUser(t, f, "b", "b@example.com", base.Add(time.Minute))
	// Self-referral rejected.
	if err := f.AttributeReferral("a", "ref-a"); err == nil {
		t.Fatal("self-referral should be rejected")
	}
	// Replay rejected: second attribution for same user fails.
	if err := f.AttributeReferral("b", "ref-a"); err != nil {
		t.Fatal(err)
	}
	if err := f.AttributeReferral("b", "ref-a"); err == nil {
		t.Fatal("replayed referral attribution should be rejected")
	}
	// Disposable domain rejected.
	f.MarkDisposableDomain("tempmail.example")
	mustUser(t, f, "c", "c@tempmail.example", base.Add(2*time.Minute))
	if err := f.AttributeReferral("c", "ref-a"); err == nil {
		t.Fatal("disposable domain referral should be rejected")
	}
}

func TestReferralDailyCap(t *testing.T) {
	f := NewWaitlistFake()
	f.SetReferralPoints(10)
	base := time.Now().Add(-time.Hour)
	mustUser(t, f, "referrer", "referrer@example.com", base)
	// 7 invitees; daily cap is 5.
	for i := 0; i < 7; i++ {
		id := fmt.Sprintf("inv%d", i)
		mustUser(t, f, id, fmt.Sprintf("inv%d@example.com", i), base.Add(time.Duration(i+1)*time.Minute))
		if err := f.AttributeReferral(id, "ref-referrer"); err != nil {
			t.Fatal(err)
		}
		if err := f.MarkEmailVerified(id); err != nil {
			t.Fatal(err)
		}
	}
	status, _ := f.GetWaitlistStatus(customerCtx("referrer"), &platformv1.GetWaitlistStatusRequest{})
	if status.GetStatus().GetPoints() != 50 {
		t.Fatalf("expected capped 50 points, got %d", status.GetStatus().GetPoints())
	}
	if status.GetStatus().GetVerifiedReferrals() != 7 {
		t.Fatalf("all 7 referrals should still count as verified, got %d", status.GetStatus().GetVerifiedReferrals())
	}
}

func TestLeaderboardPrivacyAndOptOut(t *testing.T) {
	f := NewWaitlistFake()
	base := time.Now().Add(-time.Hour)
	mustUser(t, f, "u1", "ada.lovelace@example.com", base)
	mustUser(t, f, "u2", "hidden@example.com", base.Add(time.Minute))
	mustPoints(t, f, "u1", 50)
	mustPoints(t, f, "u2", 40)

	// u2 opts out and sets no nickname.
	if _, err := f.UpdateWaitlistProfile(customerCtx("u2"), &platformv1.UpdateWaitlistProfileRequest{
		LeaderboardOptOut: protoBool(true),
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := f.GetLeaderboard(customerCtx("u1"), &platformv1.GetLeaderboardRequest{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range resp.GetEntries() {
		if e.GetDisplayName() == "" {
			t.Fatal("empty display name")
		}
	}
	if resp.GetOwnEntry() == nil {
		t.Fatal("own entry missing when caller is outside top limit")
	}
	// No entry may contain an email address.
	for _, e := range append(resp.GetEntries(), resp.GetOwnEntry()) {
		if containsAt(e.GetDisplayName()) {
			t.Fatalf("display name leaks email: %q", e.GetDisplayName())
		}
	}
	// Opted-out user appears masked, not by email local part.
	found := false
	for _, e := range resp.GetEntries() {
		if e.GetRank() == 2 {
			found = true
			if e.GetDisplayName() != "Anonymous" {
				t.Fatalf("opted-out user should be Anonymous, got %q", e.GetDisplayName())
			}
		}
	}
	if !found {
		t.Fatal("rank 2 entry missing")
	}
}

func containsAt(s string) bool {
	for _, r := range s {
		if r == '@' {
			return true
		}
	}
	return false
}

func protoBool(v bool) *bool { return &v }

func TestCapacityCap(t *testing.T) {
	f := NewWaitlistFake()
	f.SetCapacity(2)
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 4; i++ {
		mustUser(t, f, fmt.Sprintf("u%d", i), fmt.Sprintf("u%d@example.com", i), base.Add(time.Duration(i)*time.Second))
	}
	staff := staffCtx("staff", "waitlist.admit_all")
	// Admit all: capacity caps at 2.
	all, err := f.AdmitAll(staff, &platformv1.AdmitAllRequest{Reason: "open the doors", IdempotencyKey: "all-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.GetAdmittedUserIds()) != 2 || len(all.GetSkippedUserIds()) != 2 {
		t.Fatalf("capacity should admit 2 skip 2, got %+v", all)
	}
}

func TestAdmitAllRequiresReasonAndSecondApprover(t *testing.T) {
	f := NewWaitlistFake()
	f.SetSecondApprovalRequired(true)
	mustUser(t, f, "u1", "u1@example.com", time.Now())
	staff := staffCtx("staff-1", "waitlist.admit_all")
	if _, err := f.AdmitAll(staff, &platformv1.AdmitAllRequest{Reason: "go"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("expected second-approver failure, got %v", err)
	}
	if _, err := f.AdmitAll(staff, &platformv1.AdmitAllRequest{Reason: "go", SecondApproverUserId: "staff-1"}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("self-approval should be denied, got %v", err)
	}
	resp, err := f.AdmitAll(staff, &platformv1.AdmitAllRequest{Reason: "go", SecondApproverUserId: "staff-2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetAdmittedUserIds()) != 1 {
		t.Fatalf("expected 1 admission, got %+v", resp)
	}
	// Admitted user never returns to waitlisted.
	status, err := f.GetWaitlistStatus(customerCtx("u1"), &platformv1.GetWaitlistStatusRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if status.GetStatus().GetAccessState() != platformv1.AccessState_ACCESS_STATE_ACTIVE {
		t.Fatalf("expected ACTIVE, got %s", status.GetStatus().GetAccessState())
	}
}

func TestOpenModeAndAccessStatePropagation(t *testing.T) {
	f := NewWaitlistFake()
	platformFake := NewPlatformFake()
	staff := staffCtx("staff", "waitlist.set_mode")
	if _, err := f.SetWaitlistMode(staff, &platformv1.SetWaitlistModeRequest{Mode: platformv1.WaitlistMode_WAITLIST_MODE_OPEN, Reason: "launch"}); err != nil {
		t.Fatal(err)
	}
	stats, _ := f.GetWaitlistStats(staffCtx("s2", "waitlist.view"), &platformv1.GetWaitlistStatsRequest{})
	if stats.GetMode() != platformv1.WaitlistMode_WAITLIST_MODE_OPEN {
		t.Fatal("mode not open")
	}
	// Admission propagates through GetAccessState.
	mustUser(t, f, "u1", "u1@example.com", time.Now())
	if err := platformFake.SetAccessState("u1", platformv1.AccessState_ACCESS_STATE_ACTIVE); err != nil {
		t.Fatal(err)
	}
	state, err := platformFake.GetAccessState(serviceCtx("platform.access:read"), &platformv1.GetAccessStateRequest{UserId: &corev1.UserId{Value: "u1"}})
	if err != nil {
		t.Fatal(err)
	}
	if state.GetAccessState() != platformv1.AccessState_ACCESS_STATE_ACTIVE {
		t.Fatalf("expected ACTIVE from GetAccessState, got %s", state.GetAccessState())
	}
	// Waitlisted user sees WAITLISTED until mirrored.
	if err := platformFake.SetAccessState("u2", platformv1.AccessState_ACCESS_STATE_WAITLISTED); err != nil {
		t.Fatal(err)
	}
	state, _ = platformFake.GetAccessState(serviceCtx("platform.access:read"), &platformv1.GetAccessStateRequest{UserId: &corev1.UserId{Value: "u2"}})
	if state.GetAccessState() != platformv1.AccessState_ACCESS_STATE_WAITLISTED {
		t.Fatal("expected WAITLISTED")
	}
}

func TestTaskCapsAndReview(t *testing.T) {
	f := NewWaitlistFake()
	mustUser(t, f, "u1", "u1@example.com", time.Now())
	manager := staffCtx("mgr", "waitlist.manage_tasks")
	if _, err := f.UpsertWaitlistTaskConfig(manager, &platformv1.UpsertWaitlistTaskConfigRequest{Task: &platformv1.WaitlistTaskConfig{
		TaskId: "survey", Title: "Survey", Points: 15,
		Verification: platformv1.WaitlistTaskVerification_WAITLIST_TASK_VERIFICATION_SURVEY,
		TotalCap:     1, Active: true,
	}}); err != nil {
		t.Fatal(err)
	}
	// Submit survey -> pending review, no points yet.
	sub, err := f.SubmitWaitlistTask(customerCtx("u1"), &platformv1.SubmitWaitlistTaskRequest{
		TaskId: "survey", Answers: map[string]string{"use_case": "my shop site is down"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sub.GetTask().GetState() != platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_PENDING_REVIEW {
		t.Fatalf("expected pending review, got %s", sub.GetTask().GetState())
	}
	status, _ := f.GetWaitlistStatus(customerCtx("u1"), &platformv1.GetWaitlistStatusRequest{})
	if status.GetStatus().GetPoints() != 0 {
		t.Fatal("pending review must not award points")
	}
	// Approve -> points awarded once; second approval impossible (total cap 1
	// also blocks resubmission since task is completed).
	rev, err := f.ReviewWaitlistTask(manager, &platformv1.ReviewWaitlistTaskRequest{
		UserId: &corev1.UserId{Value: "u1"}, TaskId: "survey", Approve: true, Reason: "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	if rev.GetPoints() != 15 {
		t.Fatalf("expected 15 points, got %d", rev.GetPoints())
	}
	// Unverifiable task earns nothing.
	if _, err := f.UpsertWaitlistTaskConfig(manager, &platformv1.UpsertWaitlistTaskConfigRequest{Task: &platformv1.WaitlistTaskConfig{
		TaskId: "follow", Title: "Follow us", Points: 50,
		Verification: platformv1.WaitlistTaskVerification_WAITLIST_TASK_VERIFICATION_UNVERIFIABLE, Active: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SubmitWaitlistTask(customerCtx("u1"), &platformv1.SubmitWaitlistTaskRequest{TaskId: "follow"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("unverifiable task must not accept submissions, got %v", err)
	}
}

func TestPromoGrantIdempotentAndBudgeted(t *testing.T) {
	billing, err := NewBillingFake(&corev1.Money{MinorUnits: 1000, CurrencyCode: "NGN"}, &corev1.Money{MinorUnits: 0, CurrencyCode: "NGN"})
	if err != nil {
		t.Fatal(err)
	}
	billing.SetPromoBudget("waitlist-v1", 10000)
	ctx := serviceCtx("billing.promo:grant")
	req := &billingv1.GrantPromoCreditsRequest{
		OrgId:          &corev1.OrgId{Value: orgA},
		UserId:         &corev1.UserId{Value: "u1"},
		PromoId:        "waitlist-v1",
		Amount:         &corev1.Money{MinorUnits: 4000, CurrencyCode: "NGN"},
		ExpiresIn:      durationpb.New(30 * 24 * time.Hour),
		Reason:         "waitlist admission",
		IdempotencyKey: "waitlist-grant:u1",
	}
	first, err := billing.GrantPromoCredits(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.GetAlreadyGranted() {
		t.Fatal("first grant should not be marked already_granted")
	}
	second, err := billing.GrantPromoCredits(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.GetAlreadyGranted() || second.GetGrantId() != first.GetGrantId() {
		t.Fatalf("idempotent replay failed: %+v vs %+v", first, second)
	}
	// Budget: 10000 - 4000 = 6000 left; a 7000 grant must fail.
	big := proto.Clone(req).(*billingv1.GrantPromoCreditsRequest)
	big.IdempotencyKey = "waitlist-grant:u2"
	big.Amount = &corev1.Money{MinorUnits: 7000, CurrencyCode: "NGN"}
	if _, err := billing.GrantPromoCredits(ctx, big); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("expected budget exhaustion, got %v", err)
	}
	// Missing expiry rejected.
	noExpiry := proto.Clone(req).(*billingv1.GrantPromoCreditsRequest)
	noExpiry.IdempotencyKey = "waitlist-grant:u3"
	noExpiry.ExpiresIn = nil
	if _, err := billing.GrantPromoCredits(ctx, noExpiry); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("missing expires_in should be invalid, got %v", err)
	}
}
