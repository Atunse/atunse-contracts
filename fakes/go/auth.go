package fakes

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"connectrpc.com/connect/v2"
	platformv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/platform/v1"
)

type claimsKey struct{}

func newError(code connect.Code, cause error) *connect.Error {
	return connect.NewError(code, cause.Error())
}

func WithVerifiedClaims(ctx context.Context, claims *platformv1.TokenClaims) context.Context {
	return context.WithValue(ctx, claimsKey{}, claims)
}

func requireScope(ctx context.Context, scope string) (*platformv1.TokenClaims, error) {
	claims, ok := ctx.Value(claimsKey{}).(*platformv1.TokenClaims)
	if !ok || claims == nil || claims.GetTokenScope() != platformv1.TokenScope_TOKEN_SCOPE_ORGANIZATION || claims.GetOrgId().GetValue() == "" {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("verified organization claims are required"))
	}
	if claims.GetExpiresAt() == nil || !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("access token is expired"))
	}
	for _, permission := range claims.GetPermissions() {
		if permission == scope {
			return claims, nil
		}
	}
	return nil, newError(connect.CodePermissionDenied, fmt.Errorf("required scope is missing"))
}

func requireServiceScope(ctx context.Context, scope string) (*platformv1.TokenClaims, error) {
	claims, ok := ctx.Value(claimsKey{}).(*platformv1.TokenClaims)
	if !ok || claims == nil || claims.GetRealm() != platformv1.IdentityRealm_IDENTITY_REALM_SERVICE ||
		claims.GetTokenScope() != platformv1.TokenScope_TOKEN_SCOPE_UNSPECIFIED || claims.GetOrgId() != nil {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("verified global service identity is required"))
	}
	if claims.GetExpiresAt() == nil || !claims.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, newError(connect.CodeUnauthenticated, fmt.Errorf("service identity is expired"))
	}
	for _, permission := range claims.GetPermissions() {
		if permission == scope {
			return claims, nil
		}
	}
	return nil, newError(connect.CodePermissionDenied, fmt.Errorf("required service scope is missing"))
}

func deterministicUUID(namespace, seed string) string {
	sum := sha256.Sum256([]byte(namespace + ":" + seed))
	raw := sum[:16]
	raw[6] = (raw[6] & 0x0f) | 0x50
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

func required(value, field string) error {
	if value == "" {
		return newError(connect.CodeInvalidArgument, fmt.Errorf("%s is required", field))
	}
	return nil
}
