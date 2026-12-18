// FILE SPECIFICATION — L2 STANDARD
// Path: internal/identity/store.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Persist scoped key metadata, verifier and revocation state.
//
// Boundaries / invariants:
// No plaintext keys or unscoped reads.
//
// Dependency boundary:
// Scoped tenant context, cryptographic verification and persistence; no routing or provider dispatch.
//
// Verification expectations:
// Test RLS, ownership and concurrent rotation.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package identity

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/identity/db"
)

type Store struct {
	pool    *pgxpool.Pool
	tenants *tenant.Store
}

func NewStore(pool *pgxpool.Pool, tenants *tenant.Store) (*Store, error) {
	if pool == nil || tenants == nil {
		return nil, tenant.ErrInvalid
	}
	return &Store{pool, tenants}, nil
}

type keyState struct {
	credential
	epoch int64
	valid bool
}

func (s *Store) lookup(ctx context.Context, id string) (keyState, error) {
	var state keyState
	if !tenant.ValidID(id) {
		return state, tenant.ErrUnauthenticated
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var digest []byte
	var project *string
	// sqlc v1.30 cannot infer the RETURNS TABLE shape of SQL functions. Keep
	// this single indexed bootstrap query explicit; CRUD uses generated queries.
	err := s.pool.QueryRow(ctx, `SELECT id,tenant_id,project_id,verifier,scopes,created_at,expires_at,revoked_at,revocation_epoch,
 tenant_active AND project_active AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>clock_timestamp())
 FROM identity.lookup_key($1)`, id).Scan(&state.key.ID, &state.key.TenantID, &project, &digest, &state.key.Scopes, &state.key.CreatedAt, &state.key.ExpiresAt, &state.key.RevokedAt, &state.epoch, &state.valid)
	if errors.Is(err, pgx.ErrNoRows) {
		return keyState{}, tenant.ErrUnauthenticated
	}
	if err != nil || len(digest) != 32 {
		return keyState{}, tenant.ErrUnavailable
	}
	if project != nil {
		state.key.ProjectID = *project
	}
	copy(state.digest[:], digest)
	return state, nil
}

func keyFromRow(r db.CreateKeyRow) Key {
	p := ""
	if r.ProjectID != nil {
		p = *r.ProjectID
	}
	return Key{r.ID, r.TenantID, p, slices.Clone(r.Scopes), r.CreatedAt.UTC(), utcTime(r.ExpiresAt), utcTime(r.RevokedAt)}
}
func utcTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type IssueRequest struct {
	ProjectID string     `json:"project_id"`
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func validateIssue(a tenant.AuthContext, r IssueRequest) error {
	if (r.ProjectID != "" && !tenant.ValidID(r.ProjectID)) || !tenant.ValidScopes(r.Scopes) {
		return tenant.ErrInvalid
	}
	if err := a.Require(tenant.ScopeKeysWrite, a.TenantID(), r.ProjectID); err != nil {
		return err
	}
	for _, scope := range r.Scopes {
		if !a.HasScope(scope) {
			return tenant.ErrForbidden
		}
	}
	// A delegated credential cannot outlive its issuer (enforced in SQL as well
	// as this request check). Zero is represented as NULL, never an empty date.
	if r.ExpiresAt != nil && !r.ExpiresAt.After(time.Now().UTC()) {
		return tenant.ErrInvalid
	}
	return nil
}

func (s *Store) Issue(ctx context.Context, a tenant.AuthContext, r IssueRequest) (Key, Secret, error) {
	if err := validateIssue(a, r); err != nil {
		return Key{}, Secret{}, err
	}
	secret, id, digest, err := generateKey()
	if err != nil {
		return Key{}, Secret{}, err
	}
	var result Key
	err = s.tenants.AuthorizedTx(ctx, a, tenant.ScopeKeysWrite, r.ProjectID, "key.issue", id, func(ctx context.Context, tx pgx.Tx) error {
		var expires *time.Time
		if err := tx.QueryRow(ctx, "SELECT expires_at FROM identity.api_keys WHERE tenant_id=$1 AND id=$2", a.TenantID(), a.KeyID()).Scan(&expires); err != nil {
			return tenant.ErrUnavailable
		}
		if expires != nil && (r.ExpiresAt == nil || r.ExpiresAt.After(*expires)) {
			return tenant.ErrForbidden
		}
		if r.ProjectID != "" {
			project, err := db.New(tx).GetProject(ctx, db.GetProjectParams{TenantID: a.TenantID(), ID: r.ProjectID})
			if err != nil || !project.Active {
				return tenant.ErrNotFound
			}
		}
		row, err := db.New(tx).CreateKey(ctx, db.CreateKeyParams{ID: id, TenantID: a.TenantID(), ProjectID: nullable(r.ProjectID), Verifier: digest[:], Scopes: r.Scopes, ExpiresAt: r.ExpiresAt})
		if err != nil {
			return tenant.ErrUnavailable
		}
		result = keyFromRow(row)
		return nil
	})
	if err != nil {
		return Key{}, Secret{}, err
	}
	return result, secret, nil
}

func (s *Store) Rotate(ctx context.Context, a tenant.AuthContext, id string) (Key, Secret, error) {
	if !tenant.ValidID(id) {
		return Key{}, Secret{}, tenant.ErrInvalid
	}
	secret, newID, digest, err := generateKey()
	if err != nil {
		return Key{}, Secret{}, err
	}
	var result Key
	err = s.tenants.AuthorizedTx(ctx, a, tenant.ScopeKeysWrite, a.ProjectID(), "key.rotate", newID, func(ctx context.Context, tx pgx.Tx) error {
		q := db.New(tx)
		old, err := q.GetKey(ctx, db.GetKeyParams{TenantID: a.TenantID(), ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return tenant.ErrNotFound
		}
		if err != nil {
			return tenant.ErrUnavailable
		}
		p := ""
		if old.ProjectID != nil {
			p = *old.ProjectID
		}
		if err = a.Require(tenant.ScopeKeysWrite, a.TenantID(), p); err != nil {
			return err
		}
		if old.RevokedAt != nil || old.ExpiresAt != nil && !old.ExpiresAt.After(time.Now().UTC()) {
			return tenant.ErrForbidden
		}
		for _, scope := range old.Scopes {
			if !a.HasScope(scope) {
				return tenant.ErrForbidden
			}
		}
		// Rotation preserves the target key's scope and expiry, and also cannot
		// mint credentials outliving the actor performing the rotation.
		var actorExpiry *time.Time
		if err = tx.QueryRow(ctx, "SELECT expires_at FROM identity.api_keys WHERE tenant_id=$1 AND id=$2", a.TenantID(), a.KeyID()).Scan(&actorExpiry); err != nil {
			return tenant.ErrUnavailable
		}
		if actorExpiry != nil && (old.ExpiresAt == nil || old.ExpiresAt.After(*actorExpiry)) {
			return tenant.ErrForbidden
		}
		if _, err = q.RevokeKey(ctx, db.RevokeKeyParams{TenantID: a.TenantID(), ID: id}); err != nil {
			return tenant.ErrUnavailable
		}
		row, err := q.CreateKey(ctx, db.CreateKeyParams{ID: newID, TenantID: a.TenantID(), ProjectID: old.ProjectID, Verifier: digest[:], Scopes: old.Scopes, ExpiresAt: old.ExpiresAt})
		if err != nil {
			return tenant.ErrUnavailable
		}
		result = keyFromRow(row)
		return nil
	})
	if err != nil {
		return Key{}, Secret{}, err
	}
	return result, secret, nil
}

func (s *Store) Revoke(ctx context.Context, a tenant.AuthContext, id string) error {
	if !tenant.ValidID(id) {
		return tenant.ErrInvalid
	}
	return s.tenants.AuthorizedTx(ctx, a, tenant.ScopeKeysWrite, a.ProjectID(), "key.revoke", id, func(ctx context.Context, tx pgx.Tx) error {
		q := db.New(tx)
		old, err := q.GetKey(ctx, db.GetKeyParams{TenantID: a.TenantID(), ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return tenant.ErrNotFound
		}
		if err != nil {
			return tenant.ErrUnavailable
		}
		p := ""
		if old.ProjectID != nil {
			p = *old.ProjectID
		}
		if err = a.Require(tenant.ScopeKeysWrite, a.TenantID(), p); err != nil {
			return err
		}
		_, err = q.RevokeKey(ctx, db.RevokeKeyParams{TenantID: a.TenantID(), ID: id})
		if err != nil {
			return tenant.ErrUnavailable
		}
		return nil
	})
}

func (s *Store) List(ctx context.Context, a tenant.AuthContext) ([]Key, error) {
	var result = []Key{}
	err := s.tenants.Read(ctx, a, tenant.ScopeRead, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := db.New(tx).ListKeys(ctx, db.ListKeysParams{TenantID: a.TenantID(), ProjectID: nullable(a.ProjectID())})
		if err != nil {
			return tenant.ErrUnavailable
		}
		for _, row := range rows {
			result = append(result, keyFromRow(db.CreateKeyRow(row)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Provision is an offline operator bootstrap, using a distinct non-owner login
// with only hgw_identity_bootstrap membership. No application route calls it.
func Provision(ctx context.Context, pool *pgxpool.Pool, name string) (tenant.Tenant, Key, Secret, error) {
	if pool == nil || !tenant.ValidName(name) {
		return tenant.Tenant{}, Key{}, Secret{}, tenant.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var allowed bool
	err := pool.QueryRow(ctx, `SELECT pg_has_role(current_user,'hgw_identity_bootstrap','USAGE')
 AND NOT pg_has_role(current_user,'hgw_app','MEMBER')
 AND NOT EXISTS(SELECT FROM pg_roles r WHERE (r.rolsuper OR r.rolbypassrls OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication) AND pg_has_role(current_user,r.oid,'MEMBER'))
 AND NOT pg_has_role(current_user,'hgw_identity_owner','MEMBER')
 AND NOT pg_has_role(current_user,'hgw_identity_lookup','MEMBER')`).Scan(&allowed)
	if err != nil || !allowed {
		return tenant.Tenant{}, Key{}, Secret{}, tenant.ErrForbidden
	}
	tid, err := tenant.NewID()
	if err != nil {
		return tenant.Tenant{}, Key{}, Secret{}, err
	}
	secret, id, digest, err := generateKey()
	if err != nil {
		return tenant.Tenant{}, Key{}, Secret{}, err
	}
	tx, err := persistence.BeginTenant(ctx, pool, tid)
	if err != nil {
		return tenant.Tenant{}, Key{}, Secret{}, tenant.ErrUnavailable
	}
	defer persistence.Rollback(tx)
	q := db.New(tx)
	t, err := q.CreateTenant(ctx, db.CreateTenantParams{ID: tid, Name: name})
	if err != nil {
		return tenant.Tenant{}, Key{}, Secret{}, tenant.ErrUnavailable
	}
	row, err := q.CreateKey(ctx, db.CreateKeyParams{ID: id, TenantID: tid, Verifier: digest[:], Scopes: []string{tenant.ScopeRead, tenant.ScopeProjectsWrite, tenant.ScopeKeysWrite, tenant.ScopeTenantWrite, tenant.ScopeInference, tenant.ScopeCatalogRead, tenant.ScopeCatalogWrite, tenant.ScopePolicyRead, tenant.ScopePolicyWrite, tenant.ScopeAuditRead}})
	if err != nil {
		return tenant.Tenant{}, Key{}, Secret{}, tenant.ErrUnavailable
	}
	if err = tx.Commit(ctx); err != nil {
		readCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		// The exact ID and verifier are generated once; a readback match proves the
		// entire atomic bootstrap committed. No token is persisted or regenerated.
		var stored []byte
		if e := pool.QueryRow(readCtx, "SELECT verifier FROM identity.api_keys WHERE tenant_id=$1 AND id=$2", tid, id).Scan(&stored); e != nil || len(stored) != 32 {
			return tenant.Tenant{}, Key{}, Secret{}, &tenant.UnknownOutcome{TenantID: tid, ResourceID: id}
		}
		var got [32]byte
		copy(got[:], stored)
		if !verifyDigest(got, digest) {
			return tenant.Tenant{}, Key{}, Secret{}, &tenant.UnknownOutcome{TenantID: tid, ResourceID: id}
		}
	}
	resultTenant := tenant.Tenant(t)
	resultTenant.CreatedAt = resultTenant.CreatedAt.UTC()
	return resultTenant, keyFromRow(row), secret, nil
}
