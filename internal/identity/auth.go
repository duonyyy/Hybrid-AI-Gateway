// FILE SPECIFICATION — L2 STANDARD
// Path: internal/identity/auth.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Authenticate keys and derive scoped authorization context.
//
// Boundaries / invariants:
// Constant-time verification, revocation and no raw key logging.
//
// Dependency boundary:
// Scoped tenant context, cryptographic verification and persistence; no routing or provider dispatch.
//
// Verification expectations:
// Test invalid/revoked keys and cross-tenant access.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package identity

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"hybrid-ai-gateway/internal/tenant"
)

type Authenticator struct{ store *Store }

func NewAuthenticator(store *Store) (*Authenticator, error) {
	if store == nil {
		return nil, tenant.ErrInvalid
	}
	return &Authenticator{store}, nil
}

func (a *Authenticator) Authenticate(ctx context.Context, raw string) (tenant.AuthContext, error) {
	id, digest, err := parseKey(raw)
	if err != nil {
		return tenant.AuthContext{}, tenant.ErrUnauthenticated
	}
	state, err := a.store.lookup(ctx, id)
	if err != nil {
		return tenant.AuthContext{}, err
	}
	if !verifyDigest(state.digest, digest) || !state.valid {
		return tenant.AuthContext{}, tenant.ErrUnauthenticated
	}
	return tenant.NewAuthContext(state.key.TenantID, state.key.ProjectID, state.key.ID, state.key.Scopes, state.epoch)
}

// Revalidate always reads PostgreSQL. No cache can grant authorization, and a
// database failure cannot be masked by a cached identity. Call per attempt.
func (a *Authenticator) Revalidate(ctx context.Context, decision tenant.AuthContext) error {
	if decision.TenantID() == "" {
		return tenant.ErrUnauthenticated
	}
	state, err := a.store.lookup(ctx, decision.KeyID())
	if err != nil {
		return err
	}
	if !state.valid || state.epoch != decision.RevocationEpoch() || state.key.TenantID != decision.TenantID() || state.key.ProjectID != decision.ProjectID() || !slices.Equal(state.key.Scopes, decision.Scopes()) {
		return tenant.ErrUnauthenticated
	}
	return nil
}

func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("Authorization")
		if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") || strings.Count(values[0], " ") != 1 {
			tenant.WriteError(w, tenant.ErrUnauthenticated)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		decision, err := a.Authenticate(ctx, strings.TrimPrefix(values[0], "Bearer "))
		if err != nil {
			tenant.WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(tenant.WithAuth(r.Context(), decision)))
	})
}

// RequireScope applies an exact operation scope after authentication. It also
// denies direct invocation without a trusted AuthContext.
func RequireScope(scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := tenant.FromContext(r.Context())
		if err == nil {
			err = a.Require(scope, a.TenantID(), a.ProjectID())
		}
		if err != nil {
			tenant.WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}
