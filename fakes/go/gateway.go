package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	casesv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/cases/v1"
	corev1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/core/v1"
	gatewayv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/gateway/v1"
	gatewayv1connect "github.com/jamesadewara/atunse-contracts/gen/go/atunse/gateway/v1/gatewayv1connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ gatewayv1connect.GatewayServiceHandler = (*GatewayFake)(nil)

type approvedPlan struct {
	hash       string
	approvalID string
}

type GatewayFake struct {
	mu           sync.Mutex
	plans        map[string]*casesv1.Plan
	snapshots    map[string]string
	approvals    map[string]approvedPlan
	applied      map[string]bool
	restored     map[string]bool
	idempotency  map[string]*gatewayv1.SnapshotPlanResponse
	applyResults map[string]*gatewayv1.ApplyPlanResponse
	restoreKeys  map[string]*gatewayv1.RestoreSnapshotResponse
}

func NewGatewayFake() *GatewayFake {
	return &GatewayFake{
		plans:        make(map[string]*casesv1.Plan),
		snapshots:    make(map[string]string),
		approvals:    make(map[string]approvedPlan),
		applied:      make(map[string]bool),
		restored:     make(map[string]bool),
		idempotency:  make(map[string]*gatewayv1.SnapshotPlanResponse),
		applyResults: make(map[string]*gatewayv1.ApplyPlanResponse),
		restoreKeys:  make(map[string]*gatewayv1.RestoreSnapshotResponse),
	}
}

func (f *GatewayFake) PublicCheck(ctx context.Context, request *gatewayv1.PublicCheckRequest) (*gatewayv1.PublicCheckResponse, error) {
	if _, err := requireScope(ctx, "gateway.public-check"); err != nil {
		return nil, err
	}
	hostname := strings.TrimSpace(request.GetHostname())
	if hostname == "" || strings.ContainsAny(hostname, "/:@?#") || net.ParseIP(hostname) != nil {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("a hostname, not a URL or IP address, is required"))
	}
	if request.GetKind() == gatewayv1.PublicCheckKind_PUBLIC_CHECK_KIND_UNSPECIFIED {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("check kind is required"))
	}
	return &gatewayv1.PublicCheckResponse{
		Completed: true,
		Observations: []*gatewayv1.PublicObservation{{
			Name:   "fake-mode",
			Value:  "no network request was made",
			Status: "fixture-only",
		}},
		CheckedAt: timestamppb.Now(),
	}, nil
}

func (f *GatewayFake) ReadProvider(ctx context.Context, request *gatewayv1.ReadProviderRequest) (*gatewayv1.ReadProviderResponse, error) {
	if _, err := requireScope(ctx, "gateway.provider:read"); err != nil {
		return nil, err
	}
	if request.GetGrantId().GetValue() == "" || request.GetResourceType() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("grant_id and resource_type are required"))
	}
	return &gatewayv1.ReadProviderResponse{Resources: []*gatewayv1.ProviderResource{}, PageInfo: &corev1.PageInfo{}}, nil
}

func (f *GatewayFake) CreatePlan(ctx context.Context, request *gatewayv1.CreatePlanRequest) (*gatewayv1.CreatePlanResponse, error) {
	claims, err := requireScope(ctx, "gateway.plan:create")
	if err != nil {
		return nil, err
	}
	if request.GetCaseId().GetValue() == "" || strings.TrimSpace(request.GetGoal()) == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("case_id and goal are required"))
	}
	seed := claims.GetOrgId().GetValue() + ":" + request.GetCaseId().GetValue() + ":" + request.GetGoal()
	sum := sha256.Sum256([]byte(seed))
	plan := &casesv1.Plan{
		PlanId:    &corev1.PlanId{Value: deterministicUUID("plan", seed)},
		OrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
		CaseId:    proto.Clone(request.GetCaseId()).(*corev1.CaseId),
		PlanHash:  hex.EncodeToString(sum[:]),
		Actions:   []*casesv1.PlanAction{},
		CreatedAt: timestamppb.Now(),
		ExpiresAt: timestamppb.New(time.Now().Add(15 * time.Minute)),
	}
	f.mu.Lock()
	f.plans[plan.GetPlanId().GetValue()] = proto.Clone(plan).(*casesv1.Plan)
	f.mu.Unlock()
	return &gatewayv1.CreatePlanResponse{Plan: plan}, nil
}

func (f *GatewayFake) ApprovePlan(planID, hash string, approvalID *corev1.ApprovalId) error {
	if planID == "" || hash == "" || approvalID == nil || approvalID.GetValue() == "" {
		return fmt.Errorf("plan id, hash and approval id are required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	plan, exists := f.plans[planID]
	if !exists || plan.GetPlanHash() != hash {
		return fmt.Errorf("plan does not exist or hash does not match")
	}
	f.approvals[planID] = approvedPlan{hash: hash, approvalID: approvalID.GetValue()}
	return nil
}

func (f *GatewayFake) SnapshotPlan(ctx context.Context, request *gatewayv1.SnapshotPlanRequest) (*gatewayv1.SnapshotPlanResponse, error) {
	claims, err := requireScope(ctx, "gateway.snapshot")
	if err != nil {
		return nil, err
	}
	if err := required(request.GetPlanId().GetValue(), "plan_id"); err != nil {
		return nil, err
	}
	if err := required(request.GetIdempotencyKey(), "idempotency_key"); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "snapshot", request.GetIdempotencyKey())
	if previous, ok := f.idempotency[key]; ok {
		return proto.Clone(previous).(*gatewayv1.SnapshotPlanResponse), nil
	}
	plan, exists := f.plans[request.GetPlanId().GetValue()]
	if !exists || plan.GetOrgId().GetValue() != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("plan not found"))
	}
	if plan.GetPlanHash() != request.GetPlanHash() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("plan hash does not match"))
	}
	snapshotID := deterministicUUID("snapshot", key)
	f.snapshots[snapshotID] = plan.GetPlanId().GetValue()
	response := &gatewayv1.SnapshotPlanResponse{SnapshotId: &corev1.SnapshotId{Value: snapshotID}, TakenAt: timestamppb.Now()}
	f.idempotency[key] = proto.Clone(response).(*gatewayv1.SnapshotPlanResponse)
	return response, nil
}

func (f *GatewayFake) ApplyPlan(ctx context.Context, request *gatewayv1.ApplyPlanRequest) (*gatewayv1.ApplyPlanResponse, error) {
	claims, err := requireScope(ctx, "gateway.apply")
	if err != nil {
		return nil, err
	}
	if request.GetPlanId().GetValue() == "" || request.GetApprovalId().GetValue() == "" || request.GetSnapshotId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("plan, approval, snapshot and idempotency identifiers are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "apply", request.GetIdempotencyKey())
	if previous, ok := f.applyResults[key]; ok {
		return proto.Clone(previous).(*gatewayv1.ApplyPlanResponse), nil
	}
	plan, exists := f.plans[request.GetPlanId().GetValue()]
	if !exists || plan.GetOrgId().GetValue() != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("plan not found"))
	}
	if plan.GetPlanHash() != request.GetPlanHash() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("plan hash does not match"))
	}
	approval, approved := f.approvals[request.GetPlanId().GetValue()]
	if !approved || approval.hash != request.GetPlanHash() || approval.approvalID != request.GetApprovalId().GetValue() {
		return nil, newError(connect.CodePermissionDenied, fmt.Errorf("matching plan approval is required"))
	}
	if f.snapshots[request.GetSnapshotId().GetValue()] != request.GetPlanId().GetValue() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("snapshot for this plan is required"))
	}
	f.applied[request.GetPlanId().GetValue()] = true
	response := &gatewayv1.ApplyPlanResponse{Accepted: true, OperationId: deterministicUUID("operation", key)}
	f.applyResults[key] = proto.Clone(response).(*gatewayv1.ApplyPlanResponse)
	return response, nil
}

func (f *GatewayFake) VerifyPlan(ctx context.Context, request *gatewayv1.VerifyPlanRequest) (*gatewayv1.VerifyPlanResponse, error) {
	claims, err := requireScope(ctx, "gateway.verify")
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	plan, exists := f.plans[request.GetPlanId().GetValue()]
	if !exists || plan.GetOrgId().GetValue() != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("plan not found"))
	}
	if plan.GetPlanHash() != request.GetPlanHash() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("plan hash does not match"))
	}
	return &gatewayv1.VerifyPlanResponse{
		Passed: f.applied[request.GetPlanId().GetValue()] && !f.restored[request.GetPlanId().GetValue()],
		Evidence: []*casesv1.EvidenceRef{{
			EvidenceId: &corev1.EvidenceId{Value: deterministicUUID("verification", request.GetPlanId().GetValue())},
			Source:     "fake-gateway",
			Summary:    "fixture-only verification; no provider was contacted",
		}},
	}, nil
}

func (f *GatewayFake) RestoreSnapshot(ctx context.Context, request *gatewayv1.RestoreSnapshotRequest) (*gatewayv1.RestoreSnapshotResponse, error) {
	claims, err := requireScope(ctx, "gateway.restore")
	if err != nil {
		return nil, err
	}
	if request.GetSnapshotId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("snapshot_id and idempotency_key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "restore", request.GetIdempotencyKey())
	if previous, ok := f.restoreKeys[key]; ok {
		return proto.Clone(previous).(*gatewayv1.RestoreSnapshotResponse), nil
	}
	planID, exists := f.snapshots[request.GetSnapshotId().GetValue()]
	if !exists {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("snapshot not found"))
	}
	plan := f.plans[planID]
	if plan.GetOrgId().GetValue() != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("snapshot not found"))
	}
	f.restored[planID] = true
	response := &gatewayv1.RestoreSnapshotResponse{Restored: true, Verified: true}
	f.restoreKeys[key] = proto.Clone(response).(*gatewayv1.RestoreSnapshotResponse)
	return response, nil
}
