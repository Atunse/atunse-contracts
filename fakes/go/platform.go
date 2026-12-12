package fakes

import (
	"context"
	"fmt"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	corev1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/core/v1"
	platformv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/platform/v1"
	platformv1connect "github.com/jamesadewara/atunse-contracts/gen/go/atunse/platform/v1/platformv1connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ platformv1connect.AuthorizationServiceHandler = (*PlatformFake)(nil)

type PlatformFake struct {
	mu            sync.RWMutex
	userTokens    map[string]*platformv1.TokenClaims
	memberships   map[string]*platformv1.Membership
	grants        map[string]*platformv1.GetGrantResponse
	policyVersion string
}

func NewPlatformFake() *PlatformFake {
	return &PlatformFake{
		userTokens:    make(map[string]*platformv1.TokenClaims),
		memberships:   make(map[string]*platformv1.Membership),
		grants:        make(map[string]*platformv1.GetGrantResponse),
		policyVersion: "fixture-v1",
	}
}

func (f *PlatformFake) RegisterUserAccessToken(token string, claims *platformv1.TokenClaims) error {
	if token == "" || claims == nil || claims.GetSubjectId() == "" || claims.GetIssuer() == "" || claims.GetAudience() == "" || claims.GetExpiresAt() == nil {
		return fmt.Errorf("token and complete verified claims are required")
	}
	switch claims.GetTokenScope() {
	case platformv1.TokenScope_TOKEN_SCOPE_USER:
		if claims.GetOrgId() != nil || len(claims.GetRoles()) != 0 || len(claims.GetPermissions()) != 0 {
			return fmt.Errorf("user-scoped tokens cannot contain organization, role, or permission claims")
		}
	case platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION:
		if claims.GetOrgId().GetValue() == "" {
			return fmt.Errorf("organization-scoped tokens require an organization")
		}
	default:
		return fmt.Errorf("a supported token scope is required")
	}
	if !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return fmt.Errorf("user access token is already expired")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userTokens[token] = proto.Clone(claims).(*platformv1.TokenClaims)
	return nil
}

func (f *PlatformFake) AddMembership(orgID string, membership *platformv1.Membership) error {
	if orgID == "" || membership == nil || membership.GetMembershipId().GetValue() == "" || membership.GetUserId().GetValue() == "" {
		return fmt.Errorf("organization, membership and user identifiers are required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	record := proto.Clone(membership).(*platformv1.Membership)
	record.OrgId = &corev1.OrgId{Value: orgID}
	f.memberships[idempotencyKey(orgID, "membership", record.GetUserId().GetValue())] = record
	return nil
}

func (f *PlatformFake) AddGrant(orgID string, grantID *corev1.GrantId, response *platformv1.GetGrantResponse) error {
	if orgID == "" || grantID == nil || grantID.GetValue() == "" || response == nil {
		return fmt.Errorf("organization, grant identifier and response are required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	record := proto.Clone(response).(*platformv1.GetGrantResponse)
	record.GrantId = proto.Clone(grantID).(*corev1.GrantId)
	record.OrgId = &corev1.OrgId{Value: orgID}
	f.grants[idempotencyKey(orgID, "grant", grantID.GetValue())] = record
	return nil
}

func (f *PlatformFake) CheckPermission(ctx context.Context, request *platformv1.CheckPermissionRequest) (*platformv1.CheckPermissionResponse, error) {
	caller, err := requireScope(ctx, "platform.permission:check")
	if err != nil {
		return nil, err
	}
	if request.GetPermissionKey() == "" || request.GetUserAccessToken() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("permission_key and user_access_token are required"))
	}
	f.mu.RLock()
	claims := f.userTokens[request.GetUserAccessToken()]
	if claims != nil {
		claims = proto.Clone(claims).(*platformv1.TokenClaims)
	}
	f.mu.RUnlock()
	if claims == nil || claims.GetTokenScope() != platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION ||
		claims.GetOrgId().GetValue() != caller.GetOrgId().GetValue() || !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return &platformv1.CheckPermissionResponse{Allowed: false, PolicyVersion: f.policyVersion}, nil
	}
	allowed := false
	for _, permission := range claims.GetPermissions() {
		if permission == request.GetPermissionKey() {
			allowed = true
			break
		}
	}
	return &platformv1.CheckPermissionResponse{
		Allowed:       allowed,
		PolicyVersion: f.policyVersion,
		EvaluatedAt:   timestamppb.Now(),
	}, nil
}

func (f *PlatformFake) GetMembership(ctx context.Context, request *platformv1.GetMembershipRequest) (*platformv1.GetMembershipResponse, error) {
	claims, err := requireScope(ctx, "platform.membership:read")
	if err != nil {
		return nil, err
	}
	if request.GetUserId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("user_id is required"))
	}
	f.mu.RLock()
	membership := f.memberships[idempotencyKey(claims.GetOrgId().GetValue(), "membership", request.GetUserId().GetValue())]
	if membership != nil {
		membership = proto.Clone(membership).(*platformv1.Membership)
	}
	f.mu.RUnlock()
	if membership == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("membership not found"))
	}
	return &platformv1.GetMembershipResponse{Membership: membership}, nil
}

func (f *PlatformFake) ResolveOrganizationAccess(ctx context.Context, request *platformv1.ResolveOrganizationAccessRequest) (*platformv1.ResolveOrganizationAccessResponse, error) {
	if _, err := requireServiceScope(ctx, "platform.membership:resolve"); err != nil {
		return nil, err
	}
	if request.GetUserId().GetValue() == "" || request.GetOrgId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("user_id and org_id are required"))
	}
	f.mu.RLock()
	membership := f.memberships[idempotencyKey(request.GetOrgId().GetValue(), "membership", request.GetUserId().GetValue())]
	if membership != nil {
		membership = proto.Clone(membership).(*platformv1.Membership)
	}
	f.mu.RUnlock()
	if membership == nil || !membership.GetActive() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("active membership not found"))
	}
	return &platformv1.ResolveOrganizationAccessResponse{Membership: membership}, nil
}

func (f *PlatformFake) GetGrant(ctx context.Context, request *platformv1.GetGrantRequest) (*platformv1.GetGrantResponse, error) {
	claims, err := requireScope(ctx, "platform.grant:read")
	if err != nil {
		return nil, err
	}
	if request.GetGrantId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("grant_id is required"))
	}
	f.mu.RLock()
	grant := f.grants[idempotencyKey(claims.GetOrgId().GetValue(), "grant", request.GetGrantId().GetValue())]
	if grant != nil {
		grant = proto.Clone(grant).(*platformv1.GetGrantResponse)
	}
	f.mu.RUnlock()
	if grant == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("grant not found"))
	}
	return grant, nil
}
