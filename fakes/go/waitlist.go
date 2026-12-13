package fakes

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	corev1 "atunse-contracts/atunse/core/v1"
	platformv1 "atunse-contracts/atunse/platform/v1"
	platformv1connect "atunse-contracts/atunse/platform/v1/platformv1connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	_ platformv1connect.WaitlistServiceHandler      = (*WaitlistFake)(nil)
	_ platformv1connect.WaitlistAdminServiceHandler = (*WaitlistFake)(nil)
)

type fakeWaitlistUser struct {
	userID             string
	email              string
	accessState        platformv1.AccessState
	points             int64
	signedUpAt         time.Time
	flagged            bool
	suspended          bool
	nickname           string
	leaderboardOptOut  bool
	referralCode       string
	referredByUserID   string
	emailVerified      bool
	admittedAt         *timestamppb.Timestamp
	verifiedReferrals  int64
	pendingReferrals   int64
	disposableDomain   bool
}

type fakeTaskProgress struct {
	state       platformv1.WaitlistTaskState
	completedAt *timestamppb.Timestamp
}

type fakeTaskAward struct {
	at time.Time
}

type fakePointsEvent struct {
	source       string
	delta        int64
	balanceAfter int64
	reason       string
	createdAt    time.Time
}

// WaitlistFake is an in-memory implementation of the waitlist contract used
// to exercise ranking, admission, leaderboard privacy, referral verification,
// caps and staff permissions without a live Platform. It is deterministic and
// tenant-free: user ids are opaque strings supplied by the test.
type WaitlistFake struct {
	mu sync.Mutex

	mode                platformv1.WaitlistMode
	capacity            int64
	creditsMinorPerPoint int64
	creditCurrency      string
	referralPoints      int64
	referralDailyCap    int64
	secondApproval      bool
	disposableDomains   map[string]bool

	users          map[string]*fakeWaitlistUser
	taskConfigs    map[string]*platformv1.WaitlistTaskConfig
	taskProgress   map[string]map[string]*fakeTaskProgress // userID -> taskID
	taskAwards     map[string]map[string][]fakeTaskAward   // userID -> taskID -> award times
	pointsEvents   map[string][]fakePointsEvent            // userID -> ledger
	admitKeys      map[string]*platformv1.AdmitUserResponse
	reviewRevision int64
}

func NewWaitlistFake() *WaitlistFake {
	return &WaitlistFake{
		mode:                 platformv1.WaitlistMode_WAITLIST_MODE_WAITLIST,
		creditsMinorPerPoint: 10,
		creditCurrency:       "NGN",
		referralPoints:       25,
		referralDailyCap:     5,
		users:                make(map[string]*fakeWaitlistUser),
		taskConfigs:          make(map[string]*platformv1.WaitlistTaskConfig),
		taskProgress:         make(map[string]map[string]*fakeTaskProgress),
		taskAwards:           make(map[string]map[string][]fakeTaskAward),
		pointsEvents:         make(map[string][]fakePointsEvent),
		admitKeys:            make(map[string]*platformv1.AdmitUserResponse),
		disposableDomains:    make(map[string]bool),
	}
}

// --- Test/admin helpers -------------------------------------------------

// AddWaitlistUser registers a user in WAITLISTED state with a deterministic
// referral code. emailVerified=false until MarkEmailVerified is called.
func (f *WaitlistFake) AddWaitlistUser(userID, email string, signedUpAt time.Time) error {
	if userID == "" || email == "" {
		return fmt.Errorf("user_id and email are required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.users[userID]; exists {
		return fmt.Errorf("user %s already exists", userID)
	}
	domain := strings.ToLower(strings.SplitN(email, "@", 2)[1])
	f.users[userID] = &fakeWaitlistUser{
		userID:           userID,
		email:            email,
		accessState:      platformv1.AccessState_ACCESS_STATE_WAITLISTED,
		signedUpAt:       signedUpAt,
		referralCode:     "ref-" + userID,
		disposableDomain: f.disposableDomains[domain],
	}
	return nil
}

// MarkDisposableDomain flags a domain so signups on it are treated as
// disposable for abuse checks.
func (f *WaitlistFake) MarkDisposableDomain(domain string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disposableDomains[strings.ToLower(domain)] = true
	for _, u := range f.users {
		if strings.HasSuffix(strings.ToLower(u.email), "@"+strings.ToLower(domain)) {
			u.disposableDomain = true
		}
	}
}

// AttributeReferral simulates signup-time referral attribution (the OpenAPI
// signup referralCode). It enforces self-referral, replay and disposable
// domain rejection. Points are awarded later by MarkEmailVerified.
func (f *WaitlistFake) AttributeReferral(refereeUserID, referralCode string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	referee, ok := f.users[refereeUserID]
	if !ok {
		return fmt.Errorf("unknown user %s", refereeUserID)
	}
	if referee.referredByUserID != "" {
		return fmt.Errorf("referral already attributed")
	}
	var referrer *fakeWaitlistUser
	for _, u := range f.users {
		if u.referralCode == referralCode {
			referrer = u
			break
		}
	}
	if referrer == nil {
		return fmt.Errorf("unknown referral code")
	}
	if referrer.userID == referee.userID {
		return fmt.Errorf("self-referral is not allowed")
	}
	if referee.disposableDomain {
		return fmt.Errorf("disposable email domain")
	}
	referee.referredByUserID = referrer.userID
	referrer.pendingReferrals++
	return nil
}

// MarkEmailVerified simulates the auth email-verification callback. For a
// referred user it awards the referrer referral points once, subject to the
// per-day cap; replayed verification awards nothing.
func (f *WaitlistFake) MarkEmailVerified(userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[userID]
	if !ok {
		return fmt.Errorf("unknown user %s", userID)
	}
	if u.emailVerified {
		return nil
	}
	u.emailVerified = true
	if u.referredByUserID == "" {
		return nil
	}
	referrer := f.users[u.referredByUserID]
	if referrer == nil {
		return nil
	}
	referrer.pendingReferrals--
	referrer.verifiedReferrals++
	now := time.Now()
	awardedToday := int64(0)
	for _, ev := range f.pointsEvents[referrer.userID] {
		if ev.source == "referral" && ev.createdAt.Format("2006-01-02") == now.Format("2006-01-02") && ev.delta > 0 {
			awardedToday++
		}
	}
	if f.referralDailyCap > 0 && awardedToday >= f.referralDailyCap {
		return nil // capped: referral counts but earns no points today
	}
	f.awardPointsLocked(referrer, "referral", f.referralPoints, "verified referral")
	return nil
}

// SetAccessState lets tests mirror admission into the authorization fake.
func (f *WaitlistFake) SetMode(mode platformv1.WaitlistMode) { f.mu.Lock(); defer f.mu.Unlock(); f.mode = mode }
func (f *WaitlistFake) SetCapacity(capacity int64)           { f.mu.Lock(); defer f.mu.Unlock(); f.capacity = capacity }
func (f *WaitlistFake) SetCreditsRate(minorPerPoint int64, currency string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.creditsMinorPerPoint = minorPerPoint
	f.creditCurrency = currency
}
func (f *WaitlistFake) SetSecondApprovalRequired(required bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secondApproval = required
}
func (f *WaitlistFake) SetReferralPoints(points int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.referralPoints = points
}

func (f *WaitlistFake) userIDsByRankLocked() []*fakeWaitlistUser {
	users := make([]*fakeWaitlistUser, 0, len(f.users))
	for _, u := range f.users {
		if u.accessState == platformv1.AccessState_ACCESS_STATE_WAITLISTED && !u.suspended {
			users = append(users, u)
		}
	}
	sort.Slice(users, func(i, j int) bool {
		if users[i].points != users[j].points {
			return users[i].points > users[j].points
		}
		return users[i].signedUpAt.Before(users[j].signedUpAt)
	})
	return users
}

func (f *WaitlistFake) rankOfLocked(userID string) int64 {
	for i, u := range f.userIDsByRankLocked() {
		if u.userID == userID {
			return int64(i + 1)
		}
	}
	return 0
}

func (f *WaitlistFake) pointsToNextRankLocked(user *fakeWaitlistUser, rank int64) int64 {
	ordered := f.userIDsByRankLocked()
	if rank <= 1 || int(rank) > len(ordered) {
		return 0
	}
	above := ordered[rank-2]
	return above.points - user.points + 1
}

func (f *WaitlistFake) activeCountLocked() int64 {
	var n int64
	for _, u := range f.users {
		if u.accessState == platformv1.AccessState_ACCESS_STATE_ACTIVE {
			n++
		}
	}
	return n
}

func (f *WaitlistFake) awardPointsLocked(u *fakeWaitlistUser, source string, delta int64, reason string) {
	u.points += delta
	f.pointsEvents[u.userID] = append(f.pointsEvents[u.userID], fakePointsEvent{
		source: source, delta: delta, balanceAfter: u.points, reason: reason, createdAt: time.Now(),
	})
}

func (f *WaitlistFake) pendingCreditsLocked(u *fakeWaitlistUser) *corev1.Money {
	if u.accessState != platformv1.AccessState_ACCESS_STATE_WAITLISTED {
		return &corev1.Money{MinorUnits: 0, CurrencyCode: f.creditCurrency}
	}
	return &corev1.Money{MinorUnits: u.points * f.creditsMinorPerPoint, CurrencyCode: f.creditCurrency}
}

func maskName(email, nickname string, optOut bool) string {
	if !optOut && nickname != "" {
		return nickname
	}
	if optOut {
		return "Anonymous"
	}
	local, _, _ := strings.Cut(email, "@")
	if local == "" {
		return "***"
	}
	return string(local[0]) + strings.Repeat("*", max(len(local)-1, 1))
}

func cloneWaitlistUserView(u *fakeWaitlistUser, rank int64) *platformv1.WaitlistEntryView {
	return &platformv1.WaitlistEntryView{
		UserId:             &corev1.UserId{Value: u.userID},
		Email:              u.email,
		AccessState:        u.accessState,
		Rank:               rank,
		Points:             u.points,
		VerifiedReferrals:  u.verifiedReferrals,
		PendingReferrals:   u.pendingReferrals,
		Flagged:            u.flagged,
		Suspended:          u.suspended,
		DisplayName:        maskName(u.email, u.nickname, u.leaderboardOptOut),
		SignedUpAt:         timestamppb.New(u.signedUpAt),
		AdmittedAt:         u.admittedAt,
	}
}

// --- Auth helpers --------------------------------------------------------

func requireWaitlistUser(ctx context.Context) (*platformv1.TokenClaims, error) {
	claims, ok := ctx.Value(claimsKey{}).(*platformv1.TokenClaims)
	if !ok || claims == nil || claims.GetRealm() != platformv1.IdentityRealm_IDENTITY_REALM_CUSTOMER ||
		claims.GetSubjectId() == "" {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("verified customer claims are required"))
	}
	if claims.GetExpiresAt() == nil || !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("access token is expired"))
	}
	return claims, nil
}

func requireStaffPermission(ctx context.Context, permission string) (*platformv1.TokenClaims, error) {
	claims, ok := ctx.Value(claimsKey{}).(*platformv1.TokenClaims)
	if !ok || claims == nil || claims.GetRealm() != platformv1.IdentityRealm_IDENTITY_REALM_STAFF ||
		claims.GetSubjectId() == "" {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("verified staff claims are required"))
	}
	if claims.GetExpiresAt() == nil || !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("access token is expired"))
	}
	for _, p := range claims.GetPermissions() {
		if p == permission {
			return claims, nil
		}
	}
	return nil, newError(connect.CodePermissionDenied, fmt.Errorf("missing staff permission %s", permission))
}

func (f *WaitlistFake) userFor(claims *platformv1.TokenClaims) (*fakeWaitlistUser, error) {
	u := f.users[claims.GetSubjectId()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("waitlist profile not found"))
	}
	return u, nil
}

// --- WaitlistService -----------------------------------------------------

func (f *WaitlistFake) GetWaitlistStatus(ctx context.Context, _ *platformv1.GetWaitlistStatusRequest) (*platformv1.GetWaitlistStatusResponse, error) {
	claims, err := requireWaitlistUser(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.userFor(claims)
	if err != nil {
		return nil, err
	}
	status := &platformv1.WaitlistStatus{
		AccessState:         u.accessState,
		Points:              u.points,
		PendingCredits:      f.pendingCreditsLocked(u),
		ReferralCode:        u.referralCode,
		VerifiedReferrals:   u.verifiedReferrals,
		PendingReferrals:    u.pendingReferrals,
		LeaderboardOptOut:   u.leaderboardOptOut,
		AdmittedAt:          u.admittedAt,
	}
	if u.accessState == platformv1.AccessState_ACCESS_STATE_WAITLISTED {
		status.Rank = f.rankOfLocked(u.userID)
		status.TotalWaitlisted = int64(len(f.userIDsByRankLocked()))
		status.PointsToNextRank = f.pointsToNextRankLocked(u, status.Rank)
	}
	return &platformv1.GetWaitlistStatusResponse{Status: status}, nil
}

func (f *WaitlistFake) GetLeaderboard(ctx context.Context, request *platformv1.GetLeaderboardRequest) (*platformv1.GetLeaderboardResponse, error) {
	claims, err := requireWaitlistUser(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.userFor(claims); err != nil {
		return nil, err
	}
	limit := int(request.GetLimit())
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ordered := f.userIDsByRankLocked()
	response := &platformv1.GetLeaderboardResponse{EvaluatedAt: timestamppb.Now()}
	for i, u := range ordered {
		if i >= limit {
			break
		}
		entry := &platformv1.LeaderboardEntry{
			Rank:        int64(i + 1),
			DisplayName: maskName(u.email, u.nickname, u.leaderboardOptOut),
			Points:      u.points,
			IsSelf:      u.userID == claims.GetSubjectId(),
		}
		response.Entries = append(response.Entries, entry)
	}
	// Always include the caller's own row even outside the top N.
	for i, u := range ordered {
		if u.userID == claims.GetSubjectId() {
			response.OwnEntry = &platformv1.LeaderboardEntry{
				Rank:        int64(i + 1),
				DisplayName: maskName(u.email, u.nickname, u.leaderboardOptOut),
				Points:      u.points,
				IsSelf:      true,
			}
			break
		}
	}
	return response, nil
}

func (f *WaitlistFake) ListWaitlistTasks(ctx context.Context, _ *platformv1.ListWaitlistTasksRequest) (*platformv1.ListWaitlistTasksResponse, error) {
	claims, err := requireWaitlistUser(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.userFor(claims)
	if err != nil {
		return nil, err
	}
	response := &platformv1.ListWaitlistTasksResponse{Points: u.points}
	ids := make([]string, 0, len(f.taskConfigs))
	for id := range f.taskConfigs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		cfg := f.taskConfigs[id]
		if !cfg.GetActive() {
			continue
		}
		progress := f.taskProgress[u.userID][id]
		state := platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_AVAILABLE
		var completedAt *timestamppb.Timestamp
		if progress != nil {
			state = progress.state
			completedAt = progress.completedAt
		}
		response.Tasks = append(response.Tasks, &platformv1.WaitlistTask{
			TaskId:       id,
			Title:        cfg.GetTitle(),
			Description:  cfg.GetDescription(),
			Points:       cfg.GetPoints(),
			Verification: cfg.GetVerification(),
			State:        state,
			CompletedAt:  completedAt,
		})
	}
	return response, nil
}

func (f *WaitlistFake) SubmitWaitlistTask(ctx context.Context, request *platformv1.SubmitWaitlistTaskRequest) (*platformv1.SubmitWaitlistTaskResponse, error) {
	claims, err := requireWaitlistUser(ctx)
	if err != nil {
		return nil, err
	}
	if request.GetTaskId() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("task_id is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.userFor(claims)
	if err != nil {
		return nil, err
	}
	cfg, ok := f.taskConfigs[request.GetTaskId()]
	if !ok || !cfg.GetActive() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("task not found"))
	}
	progress := f.taskProgress[u.userID][request.GetTaskId()]
	if progress != nil && progress.state == platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_COMPLETED {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("task already completed"))
	}
	if progress == nil {
		progress = &fakeTaskProgress{}
		if f.taskProgress[u.userID] == nil {
			f.taskProgress[u.userID] = make(map[string]*fakeTaskProgress)
		}
		f.taskProgress[u.userID][request.GetTaskId()] = progress
	}
	// Only survey tasks accept submissions; automatic tasks complete on their
	// own trigger and staff/unverifiable tasks are not user-submittable.
	switch cfg.GetVerification() {
	case platformv1.WaitlistTaskVerification_WAITLIST_TASK_VERIFICATION_SURVEY:
		if len(request.GetAnswers()) == 0 {
			return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("survey answers are required"))
		}
		progress.state = platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_PENDING_REVIEW
	case platformv1.WaitlistTaskVerification_WAITLIST_TASK_VERIFICATION_AUTOMATIC:
		progress.state = platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_PENDING_REVIEW
	default:
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("task does not accept submissions"))
	}
	return &platformv1.SubmitWaitlistTaskResponse{
		Task: &platformv1.WaitlistTask{
			TaskId:       cfg.GetTaskId(),
			Title:        cfg.GetTitle(),
			Description:  cfg.GetDescription(),
			Points:       cfg.GetPoints(),
			Verification: cfg.GetVerification(),
			State:        progress.state,
		},
		Points: u.points,
	}, nil
}

func (f *WaitlistFake) UpdateWaitlistProfile(ctx context.Context, request *platformv1.UpdateWaitlistProfileRequest) (*platformv1.UpdateWaitlistProfileResponse, error) {
	claims, err := requireWaitlistUser(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, err := f.userFor(claims)
	if err != nil {
		return nil, err
	}
	if request.Nickname != nil {
		// Sanitize: strip control characters and cap length; stored value is
		// rendered as plain text by every consumer.
		nick := strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, strings.TrimSpace(request.GetNickname()))
		if len([]rune(nick)) > 40 {
			nick = string([]rune(nick)[:40])
		}
		u.nickname = nick
	}
	if request.LeaderboardOptOut != nil {
		u.leaderboardOptOut = request.GetLeaderboardOptOut()
	}
	return &platformv1.UpdateWaitlistProfileResponse{
		LeaderboardOptOut: u.leaderboardOptOut,
		DisplayName:       maskName(u.email, u.nickname, u.leaderboardOptOut),
	}, nil
}

// --- WaitlistAdminService ------------------------------------------------

func (f *WaitlistFake) GetWaitlistStats(ctx context.Context, _ *platformv1.GetWaitlistStatsRequest) (*platformv1.GetWaitlistStatsResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.view"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var active, waitlisted, flagged int64
	for _, u := range f.users {
		switch u.accessState {
		case platformv1.AccessState_ACCESS_STATE_ACTIVE:
			active++
		case platformv1.AccessState_ACCESS_STATE_WAITLISTED:
			waitlisted++
		}
		if u.flagged {
			flagged++
		}
	}
	return &platformv1.GetWaitlistStatsResponse{
		Mode:           f.mode,
		ActiveCapacity: f.capacity,
		ActiveCount:    active,
		WaitlistedCount: waitlisted,
		FlaggedCount:   flagged,
	}, nil
}

func (f *WaitlistFake) ListWaitlistEntries(ctx context.Context, request *platformv1.ListWaitlistEntriesRequest) (*platformv1.ListWaitlistEntriesResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.view"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listEntriesLocked(request), nil
}

// listEntriesLocked builds the staff list; caller must hold f.mu.
func (f *WaitlistFake) listEntriesLocked(request *platformv1.ListWaitlistEntriesRequest) *platformv1.ListWaitlistEntriesResponse {
	ordered := f.userIDsByRankLocked()
	// Include non-waitlisted users when a state filter asks for them.
	if request.GetAccessState() != platformv1.AccessState_ACCESS_STATE_UNSPECIFIED &&
		request.GetAccessState() != platformv1.AccessState_ACCESS_STATE_WAITLISTED {
		var extra []*fakeWaitlistUser
		for _, u := range f.users {
			if u.accessState == request.GetAccessState() {
				extra = append(extra, u)
			}
		}
		sort.Slice(extra, func(i, j int) bool { return extra[i].signedUpAt.Before(extra[j].signedUpAt) })
		ordered = append(ordered, extra...)
	}
	search := strings.ToLower(strings.TrimSpace(request.GetSearch()))
	response := &platformv1.ListWaitlistEntriesResponse{Page: &corev1.PageInfo{}}
	pageSize := int(request.GetPage().GetPageSize())
	if pageSize <= 0 {
		pageSize = 50
	}
	matched := 0
	for _, u := range ordered {
		if u.suspended && request.GetAccessState() == platformv1.AccessState_ACCESS_STATE_WAITLISTED {
			// Suspended users are excluded from the default waitlist view.
			continue
		}
		if request.GetFlaggedOnly() && !u.flagged {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(u.email), search) &&
			!strings.Contains(strings.ToLower(u.nickname), search) {
			continue
		}
		if matched >= pageSize {
			response.Page.HasMore = true
			break
		}
		response.Entries = append(response.Entries, cloneWaitlistUserView(u, f.rankOfLocked(u.userID)))
		matched++
	}
	return response
}

func (f *WaitlistFake) GetWaitlistEntry(ctx context.Context, request *platformv1.GetWaitlistEntryRequest) (*platformv1.GetWaitlistEntryResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.view"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	response := &platformv1.GetWaitlistEntryResponse{Entry: cloneWaitlistUserView(u, f.rankOfLocked(u.userID))}
	for i := len(f.pointsEvents[u.userID]) - 1; i >= 0 && len(response.PointsEvents) < 50; i-- {
		ev := f.pointsEvents[u.userID][i]
		response.PointsEvents = append(response.PointsEvents, &platformv1.WaitlistPointsEvent{
			Source: ev.source, DeltaPoints: ev.delta, BalanceAfter: ev.balanceAfter,
			Reason: ev.reason, CreatedAt: timestamppb.New(ev.createdAt),
		})
	}
	return response, nil
}

func (f *WaitlistFake) selectionUsersLocked(selection *platformv1.AdmitBatchSelection) ([]*fakeWaitlistUser, error) {
	if selection == nil {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("selection is required"))
	}
	if selection.GetNextCount() > 0 && len(selection.GetUserIds()) > 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("next_count and user_ids are mutually exclusive"))
	}
	if selection.GetNextCount() > 0 {
		ordered := f.userIDsByRankLocked()
		n := int(selection.GetNextCount())
		if n > len(ordered) {
			n = len(ordered)
		}
		return ordered[:n], nil
	}
	if len(selection.GetUserIds()) > 0 {
		users := make([]*fakeWaitlistUser, 0, len(selection.GetUserIds()))
		for _, id := range selection.GetUserIds() {
			u := f.users[id.GetValue()]
			if u == nil {
				return nil, newError(connect.CodeNotFound, fmt.Errorf("user %s not found", id.GetValue()))
			}
			users = append(users, u)
		}
		return users, nil
	}
	return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("next_count or user_ids is required"))
}

// admitUsersLocked performs the state transition. It runs under f.mu, so a
// batch is atomic: concurrent admissions cannot double-admit a user, and the
// capacity cap is enforced against a consistent active count.
func (f *WaitlistFake) admitUsersLocked(users []*fakeWaitlistUser) (admitted, skipped []*fakeWaitlistUser) {
	for _, u := range users {
		if u.accessState != platformv1.AccessState_ACCESS_STATE_WAITLISTED || u.suspended {
			skipped = append(skipped, u)
			continue
		}
		if f.capacity > 0 && f.activeCountLocked() >= f.capacity {
			skipped = append(skipped, u)
			continue
		}
		u.accessState = platformv1.AccessState_ACCESS_STATE_ACTIVE
		u.admittedAt = timestamppb.Now()
		admitted = append(admitted, u)
	}
	return admitted, skipped
}

func userIDList(users []*fakeWaitlistUser) []*corev1.UserId {
	ids := make([]*corev1.UserId, 0, len(users))
	for _, u := range users {
		ids = append(ids, &corev1.UserId{Value: u.userID})
	}
	return ids
}

func (f *WaitlistFake) PreviewAdmitBatch(ctx context.Context, request *platformv1.PreviewAdmitBatchRequest) (*platformv1.PreviewAdmitBatchResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.admit_batch"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	users, err := f.selectionUsersLocked(request.GetSelection())
	if err != nil {
		return nil, err
	}
	response := &platformv1.PreviewAdmitBatchResponse{}
	for _, u := range users {
		response.Entries = append(response.Entries, cloneWaitlistUserView(u, f.rankOfLocked(u.userID)))
		response.PendingCreditsTotal = &corev1.Money{
			MinorUnits: response.PendingCreditsTotal.GetMinorUnits() + f.pendingCreditsLocked(u).GetMinorUnits(),
			CurrencyCode: f.creditCurrency,
		}
	}
	return response, nil
}

func (f *WaitlistFake) AdmitUser(ctx context.Context, request *platformv1.AdmitUserRequest) (*platformv1.AdmitUserResponse, error) {
	staff, err := requireStaffPermission(ctx, "waitlist.admit_user")
	if err != nil {
		return nil, err
	}
	_ = staff
	if request.GetUserId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("user_id is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	// Idempotent replay: same key returns the recorded response.
	key := request.GetIdempotencyKey()
	if key != "" {
		if previous, ok := f.admitKeys[key]; ok {
			return proto.Clone(previous).(*platformv1.AdmitUserResponse), nil
		}
	}
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	admitted, skipped := f.admitUsersLocked([]*fakeWaitlistUser{u})
	response := &platformv1.AdmitUserResponse{
		AdmittedUserIds: userIDList(admitted),
		SkippedUserIds:  userIDList(skipped),
	}
	if key != "" {
		f.admitKeys[key] = proto.Clone(response).(*platformv1.AdmitUserResponse)
	}
	return response, nil
}

func (f *WaitlistFake) AdmitBatch(ctx context.Context, request *platformv1.AdmitBatchRequest) (*platformv1.AdmitBatchResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.admit_batch"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	users, err := f.selectionUsersLocked(request.GetSelection())
	if err != nil {
		return nil, err
	}
	admitted, skipped := f.admitUsersLocked(users)
	return &platformv1.AdmitBatchResponse{
		AdmittedUserIds: userIDList(admitted),
		SkippedUserIds:  userIDList(skipped),
	}, nil
}

func (f *WaitlistFake) AdmitAll(ctx context.Context, request *platformv1.AdmitAllRequest) (*platformv1.AdmitAllResponse, error) {
	staff, err := requireStaffPermission(ctx, "waitlist.admit_all")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.GetReason()) == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("reason is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.secondApproval && request.GetSecondApproverUserId() == "" {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("second approver is required"))
	}
	if f.secondApproval && request.GetSecondApproverUserId() == staff.GetSubjectId() {
		return nil, newError(connect.CodePermissionDenied, fmt.Errorf("second approver must differ from the requester"))
	}
	users := f.userIDsByRankLocked()
	admitted, skipped := f.admitUsersLocked(users)
	return &platformv1.AdmitAllResponse{
		AdmittedUserIds: userIDList(admitted),
		SkippedUserIds:  userIDList(skipped),
	}, nil
}

func (f *WaitlistFake) SetWaitlistMode(ctx context.Context, request *platformv1.SetWaitlistModeRequest) (*platformv1.SetWaitlistModeResponse, error) {
	staff, err := requireStaffPermission(ctx, "waitlist.set_mode")
	if err != nil {
		return nil, err
	}
	if request.GetMode() != platformv1.WaitlistMode_WAITLIST_MODE_WAITLIST &&
		request.GetMode() != platformv1.WaitlistMode_WAITLIST_MODE_OPEN {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("mode must be waitlist or open"))
	}
	if strings.TrimSpace(request.GetReason()) == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("reason is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if request.GetMode() == platformv1.WaitlistMode_WAITLIST_MODE_OPEN && f.secondApproval {
		if request.GetSecondApproverUserId() == "" {
			return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("second approver is required for open mode"))
		}
		if request.GetSecondApproverUserId() == staff.GetSubjectId() {
			return nil, newError(connect.CodePermissionDenied, fmt.Errorf("second approver must differ from the requester"))
		}
	}
	f.mode = request.GetMode()
	return &platformv1.SetWaitlistModeResponse{Stats: f.statsLocked()}, nil
}

func (f *WaitlistFake) statsLocked() *platformv1.GetWaitlistStatsResponse {
	var active, waitlisted, flagged int64
	for _, u := range f.users {
		switch u.accessState {
		case platformv1.AccessState_ACCESS_STATE_ACTIVE:
			active++
		case platformv1.AccessState_ACCESS_STATE_WAITLISTED:
			waitlisted++
		}
		if u.flagged {
			flagged++
		}
	}
	return &platformv1.GetWaitlistStatsResponse{
		Mode: f.mode, ActiveCapacity: f.capacity, ActiveCount: active,
		WaitlistedCount: waitlisted, FlaggedCount: flagged,
	}
}

func (f *WaitlistFake) SetWaitlistCapacity(ctx context.Context, request *platformv1.SetWaitlistCapacityRequest) (*platformv1.SetWaitlistCapacityResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.set_capacity"); err != nil {
		return nil, err
	}
	if request.GetCapacity() < 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("capacity cannot be negative"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.capacity = request.GetCapacity()
	return &platformv1.SetWaitlistCapacityResponse{Stats: f.statsLocked()}, nil
}

func (f *WaitlistFake) AdjustWaitlistPoints(ctx context.Context, request *platformv1.AdjustWaitlistPointsRequest) (*platformv1.AdjustWaitlistPointsResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.adjust_points"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.GetReason()) == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("reason is required"))
	}
	if request.GetDeltaPoints() == 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("delta_points must be non-zero"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	f.awardPointsLocked(u, "staff_adjustment", request.GetDeltaPoints(), request.GetReason())
	return &platformv1.AdjustWaitlistPointsResponse{
		Points: u.points,
		Rank:   f.rankOfLocked(u.userID),
	}, nil
}

func (f *WaitlistFake) SetWaitlistFlag(ctx context.Context, request *platformv1.SetWaitlistFlagRequest) (*platformv1.SetWaitlistFlagResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.moderate"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	u.flagged = request.GetFlagged()
	return &platformv1.SetWaitlistFlagResponse{Entry: cloneWaitlistUserView(u, f.rankOfLocked(u.userID))}, nil
}

func (f *WaitlistFake) SetWaitlistUserState(ctx context.Context, request *platformv1.SetWaitlistUserStateRequest) (*platformv1.SetWaitlistUserStateResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.moderate"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	if request.GetSuspended() {
		u.suspended = true
		u.accessState = platformv1.AccessState_ACCESS_STATE_SUSPENDED
	} else if u.accessState == platformv1.AccessState_ACCESS_STATE_SUSPENDED {
		// Restore to waitlisted only if never admitted; admitted users go
		// back to ACTIVE, never WAITLISTED.
		if u.admittedAt != nil {
			u.accessState = platformv1.AccessState_ACCESS_STATE_ACTIVE
		} else {
			u.accessState = platformv1.AccessState_ACCESS_STATE_WAITLISTED
		}
		u.suspended = false
	}
	return &platformv1.SetWaitlistUserStateResponse{Entry: cloneWaitlistUserView(u, f.rankOfLocked(u.userID))}, nil
}

func (f *WaitlistFake) ExportWaitlist(ctx context.Context, request *platformv1.ExportWaitlistRequest) (*platformv1.ExportWaitlistResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.moderate"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	listReq := request.GetFilter()
	if listReq == nil {
		listReq = &platformv1.ListWaitlistEntriesRequest{}
	}
	response := f.listEntriesLocked(listReq)
	var b strings.Builder
	b.WriteString("user_id,email,access_state,rank,points,verified_referrals,pending_referrals,flagged,suspended,signed_up_at\n")
	for _, e := range response.Entries {
		fmt.Fprintf(&b, "%s,%s,%s,%d,%d,%d,%d,%t,%t,%s\n",
			e.GetUserId().GetValue(), e.GetEmail(), e.GetAccessState().String(), e.GetRank(),
			e.GetPoints(), e.GetVerifiedReferrals(), e.GetPendingReferrals(),
			e.GetFlagged(), e.GetSuspended(), e.GetSignedUpAt().AsTime().Format(time.RFC3339))
	}
	return &platformv1.ExportWaitlistResponse{Csv: b.String(), RowCount: int64(len(response.Entries))}, nil
}

func (f *WaitlistFake) ListWaitlistTaskConfigs(ctx context.Context, _ *platformv1.ListWaitlistTaskConfigsRequest) (*platformv1.ListWaitlistTaskConfigsResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.manage_tasks"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	response := &platformv1.ListWaitlistTaskConfigsResponse{}
	ids := make([]string, 0, len(f.taskConfigs))
	for id := range f.taskConfigs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		response.Tasks = append(response.Tasks, proto.Clone(f.taskConfigs[id]).(*platformv1.WaitlistTaskConfig))
	}
	return response, nil
}

func (f *WaitlistFake) UpsertWaitlistTaskConfig(ctx context.Context, request *platformv1.UpsertWaitlistTaskConfigRequest) (*platformv1.UpsertWaitlistTaskConfigResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.manage_tasks"); err != nil {
		return nil, err
	}
	cfg := request.GetTask()
	if cfg == nil || cfg.GetTaskId() == "" || cfg.GetTitle() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("task_id and title are required"))
	}
	if cfg.GetPoints() < 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("points cannot be negative"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taskConfigs[cfg.GetTaskId()] = proto.Clone(cfg).(*platformv1.WaitlistTaskConfig)
	return &platformv1.UpsertWaitlistTaskConfigResponse{Task: proto.Clone(cfg).(*platformv1.WaitlistTaskConfig)}, nil
}

func (f *WaitlistFake) ReviewWaitlistTask(ctx context.Context, request *platformv1.ReviewWaitlistTaskRequest) (*platformv1.ReviewWaitlistTaskResponse, error) {
	if _, err := requireStaffPermission(ctx, "waitlist.manage_tasks"); err != nil {
		return nil, err
	}
	if request.GetUserId().GetValue() == "" || request.GetTaskId() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("user_id and task_id are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[request.GetUserId().GetValue()]
	if u == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("user not found"))
	}
	cfg := f.taskConfigs[request.GetTaskId()]
	if cfg == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("task not found"))
	}
	progress := f.taskProgress[u.userID][request.GetTaskId()]
	if progress == nil || progress.state != platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_PENDING_REVIEW {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("task is not pending review"))
	}
	if request.GetApprove() {
		// Enforce total cap: count prior awards for this user+task.
		awards := f.taskAwards[u.userID][request.GetTaskId()]
		if cfg.GetTotalCap() > 0 && int64(len(awards)) >= cfg.GetTotalCap() {
			return nil, newError(connect.CodeResourceExhausted, fmt.Errorf("task total cap reached"))
		}
		progress.state = platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_COMPLETED
		progress.completedAt = timestamppb.Now()
		now := time.Now()
		dayCount := int64(0)
		for _, a := range awards {
			if a.at.Format("2006-01-02") == now.Format("2006-01-02") {
				dayCount++
			}
		}
		if cfg.GetDailyCap() <= 0 || dayCount < cfg.GetDailyCap() {
			if f.taskAwards[u.userID] == nil {
				f.taskAwards[u.userID] = make(map[string][]fakeTaskAward)
			}
			f.taskAwards[u.userID][request.GetTaskId()] = append(f.taskAwards[u.userID][request.GetTaskId()], fakeTaskAward{at: now})
			f.awardPointsLocked(u, "task:"+request.GetTaskId(), cfg.GetPoints(), "task completed")
		}
	} else {
		progress.state = platformv1.WaitlistTaskState_WAITLIST_TASK_STATE_AVAILABLE
	}
	return &platformv1.ReviewWaitlistTaskResponse{
		Task: &platformv1.WaitlistTask{
			TaskId: cfg.GetTaskId(), Title: cfg.GetTitle(), Description: cfg.GetDescription(),
			Points: cfg.GetPoints(), Verification: cfg.GetVerification(), State: progress.state,
			CompletedAt: progress.completedAt,
		},
		Points: u.points,
	}, nil
}
