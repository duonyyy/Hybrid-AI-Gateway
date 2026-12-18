// FILE SPECIFICATION — L2 STANDARD
// Path: internal/tenant/context.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Carry immutable tenant/project/principal authorization context.
//
// Boundaries / invariants:
// No client-controlled tenant override or global mutable tenant state.
//
// Dependency boundary:
// Scoped identity contracts and PostgreSQL persistence; no global tenant state.
//
// Verification expectations:
// Test missing context and mismatched tenant.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

// Package tenant owns tenant identity and immutable authorization decisions.
package tenant

import (
	"context"
	"errors"
	"slices"
)

var (
	ErrUnauthenticated = errors.New("authentication required")
	ErrForbidden       = errors.New("access denied")
	ErrInvalid         = errors.New("invalid identity input")
	ErrUnavailable     = errors.New("identity storage unavailable")
	ErrUnknownOutcome  = errors.New("identity transaction outcome unknown; read back before retry")
	ErrNotFound        = errors.New("identity resource not found")
)

const (
	ScopeRead          = "identity:read"
	ScopeProjectsWrite = "projects:write"
	ScopeKeysWrite     = "keys:write"
	ScopeTenantWrite   = "tenant:write"
	ScopeInference     = "inference:invoke"
	ScopeCatalogRead   = "catalog:read"
	ScopeCatalogWrite  = "catalog:write"
	ScopePolicyRead    = "policy:read"
	ScopePolicyWrite   = "policy:write"
	ScopeAuditRead     = "audit:read"
)

// AuthContext is immutable: fields are private and slice access copies values.
// Only trusted authentication code should construct this value.
type AuthContext struct {
	tenantID, projectID, keyID string
	scopes                     []string
	epoch                      int64
}

func NewAuthContext(tenantID, projectID, keyID string, scopes []string, epoch int64) (AuthContext, error) {
	if !ValidID(tenantID) || !ValidID(keyID) || (projectID != "" && !ValidID(projectID)) || epoch < 0 || !ValidScopes(scopes) {
		return AuthContext{}, ErrInvalid
	}
	return AuthContext{tenantID, projectID, keyID, slices.Clone(scopes), epoch}, nil
}

func (a AuthContext) TenantID() string       { return a.tenantID }
func (a AuthContext) ProjectID() string      { return a.projectID }
func (a AuthContext) KeyID() string          { return a.keyID }
func (a AuthContext) RevocationEpoch() int64 { return a.epoch }
func (a AuthContext) Scopes() []string       { return slices.Clone(a.scopes) }
func (a AuthContext) HasScope(scope string) bool {
	return a.tenantID != "" && slices.Contains(a.scopes, scope)
}

// Require never treats an empty target as a wildcard tenant. Tenant-wide keys
// may manage projects; project-bound keys may only act on their own project.
func (a AuthContext) Require(scope, tenantID, projectID string) error {
	if a.tenantID == "" {
		return ErrUnauthenticated
	}
	if !a.HasScope(scope) || tenantID != a.tenantID || (a.projectID != "" && projectID != a.projectID) {
		return ErrForbidden
	}
	return nil
}

func ValidScopes(scopes []string) bool {
	if len(scopes) == 0 || len(scopes) > 10 {
		return false
	}
	seen := make(map[string]bool, len(scopes))
	for _, s := range scopes {
		switch s {
		case ScopeRead, ScopeProjectsWrite, ScopeKeysWrite, ScopeTenantWrite, ScopeInference, ScopeCatalogRead, ScopeCatalogWrite, ScopePolicyRead, ScopePolicyWrite, ScopeAuditRead:
		default:
			return false
		}
		if seen[s] {
			return false
		}
		seen[s] = true
	}
	return true
}

type authContextKey struct{}

func WithAuth(ctx context.Context, a AuthContext) context.Context {
	return context.WithValue(ctx, authContextKey{}, a)
}
func FromContext(ctx context.Context) (AuthContext, error) {
	a, ok := ctx.Value(authContextKey{}).(AuthContext)
	if !ok || a.tenantID == "" {
		return AuthContext{}, ErrUnauthenticated
	}
	return a, nil
}

// UnknownOutcome exposes only identifiers needed for operator reconciliation.
// Its Error text intentionally contains no database details or credentials.
type UnknownOutcome struct{ TenantID, OperationID, ResourceID string }

func (e *UnknownOutcome) Error() string { return ErrUnknownOutcome.Error() }
func (e *UnknownOutcome) Unwrap() error { return ErrUnknownOutcome }
