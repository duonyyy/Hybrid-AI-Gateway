// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/store.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Persist scoped policy versions and publication state.
//
// Boundaries / invariants:
// Preserve immutable history and transaction consistency with audit.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test real DB tenant isolation and atomic update.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package governance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
	"slices"
	"time"
)

type Store struct {
	tenants *tenant.Store
	catalog *catalog.Store
	cache   configuration.Cache
	budget  BudgetChecker
}

func NewStore(t *tenant.Store, c *catalog.Store, cache configuration.Cache, budget BudgetChecker) (*Store, error) {
	if t == nil || c == nil || cache == nil {
		return nil, tenant.ErrInvalid
	}
	return &Store{t, c, cache, budget}, nil
}
func CheckDatabase(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE (n.nspname,c.relname) IN (('routing','policies'),('routing','policy_versions'),('routing','policy_targets'),('routing','aliases'),('audit','events')) AND c.relkind='r' AND c.relrowsecurity AND c.relforcerowsecurity AND NOT pg_has_role(current_user,c.relowner,'MEMBER')`).Scan(&n)
	if err != nil || n != 5 {
		return tenant.ErrUnavailable
	}
	return nil
}
func storageError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return tenant.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		switch p.Code {
		case "23505", "40001", "40P01":
			return ErrConflict
		case "23503", "23514", "22P02", "22003":
			return tenant.ErrInvalid
		}
	}
	return tenant.ErrUnavailable
}
func ptr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
func str(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func policyRow(r db.RoutingPolicy) Policy {
	return Policy{ID: r.ID, TenantID: r.TenantID, ProjectID: str(r.ProjectID), Name: r.Name, Revision: r.Revision, RevocationEpoch: r.RevocationEpoch, ActiveVersionID: str(r.ActiveVersionID), PublishedAt: r.PublishedAt, CreatedAt: r.CreatedAt.UTC()}
}
func versionRow(r db.RoutingPolicyVersion) (Version, error) {
	var spec PolicySpec
	if json.Unmarshal(r.Spec, &spec) != nil || Validate(spec) != nil {
		return Version{}, tenant.ErrInvalid
	}
	raw, _ := json.Marshal(spec)
	sum := sha256.Sum256(raw)
	if !slices.Equal(sum[:], r.Digest) {
		// jsonb does not preserve key order. Reconstruct the historical typed
		// serialization only for records actually stored with legacy capabilities.
		// Retain the exact digest check; never rewrite immutable policy history.
		var stored struct {
			Capabilities map[string]json.RawMessage `json:"required_capabilities"`
		}
		if json.Unmarshal(r.Spec, &stored) != nil {
			return Version{}, tenant.ErrInvalid
		}
		for _, names := range [][2]string{
			{"embedding_dimensions", "embedding__dimensions"},
			{"structured_output", "structured__output"},
			{"context_tokens", "context__tokens"},
			{"max_output_tokens", "max__output__tokens"},
		} {
			if _, exists := stored.Capabilities[names[1]]; !exists {
				return Version{}, tenant.ErrInvalid
			}
			if _, exists := stored.Capabilities[names[0]]; exists {
				return Version{}, tenant.ErrInvalid
			}
			raw = bytes.ReplaceAll(raw, []byte(`"`+names[0]+`":`), []byte(`"`+names[1]+`":`))
		}
		sum = sha256.Sum256(raw)
		if !slices.Equal(sum[:], r.Digest) {
			return Version{}, tenant.ErrInvalid
		}
	}
	return Version{ID: r.ID, PolicyID: r.PolicyID, Ordinal: r.Ordinal, Spec: spec, CreatedAt: r.CreatedAt.UTC()}, nil
}
func (s *Store) policy(ctx context.Context, tx pgx.Tx, a tenant.AuthContext, id, scope string) (Policy, error) {
	if !tenant.ValidID(id) {
		return Policy{}, tenant.ErrInvalid
	}
	row, err := db.New(tx).GetPolicy(ctx, db.GetPolicyParams{TenantID: a.TenantID(), ID: id})
	if err != nil {
		return Policy{}, storageError(err)
	}
	p := policyRow(row)
	project := p.ProjectID
	if project == "" && scope != tenant.ScopePolicyWrite {
		project = a.ProjectID()
	}
	if err = a.Require(scope, a.TenantID(), project); err != nil {
		return Policy{}, err
	}
	if p.ProjectID != "" {
		var active bool
		if err = tx.QueryRow(ctx, "SELECT active FROM identity.projects WHERE tenant_id=$1 AND id=$2", a.TenantID(), p.ProjectID).Scan(&active); err != nil {
			return Policy{}, storageError(err)
		}
		if !active {
			return Policy{}, tenant.ErrForbidden
		}
	}
	return p, nil
}
func (s *Store) Get(ctx context.Context, a tenant.AuthContext, id string) (Policy, error) {
	var p Policy
	err := s.tenants.Read(ctx, a, tenant.ScopePolicyRead, func(ctx context.Context, tx pgx.Tx) error {
		var e error
		p, e = s.policy(ctx, tx, a, id, tenant.ScopePolicyRead)
		return e
	})
	return p, err
}
func (s *Store) GetVersion(ctx context.Context, a tenant.AuthContext, policyID, id string) (Version, error) {
	if !tenant.ValidID(id) {
		return Version{}, tenant.ErrInvalid
	}
	var result Version
	err := s.tenants.Read(ctx, a, tenant.ScopePolicyRead, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.policy(ctx, tx, a, policyID, tenant.ScopePolicyRead); err != nil {
			return err
		}
		v, err := db.New(tx).GetPolicyVersion(ctx, db.GetPolicyVersionParams{TenantID: a.TenantID(), PolicyID: policyID, ID: id})
		if err != nil {
			return storageError(err)
		}
		result, err = versionRow(v)
		return err
	})
	return result, err
}

// validateTargets runs under the tenant shared/exclusive lock held by the
// caller. Catalog changes use the same lock; no second connection is acquired.
func (s *Store) validateTargets(ctx context.Context, tx pgx.Tx, a tenant.AuthContext, p Policy, spec PolicySpec, scope string) ([]configuration.ProviderTarget, error) {
	if err := Validate(spec); err != nil {
		return nil, err
	}
	targets := make([]configuration.ProviderTarget, 0, len(spec.Candidates))
	for _, c := range spec.Candidates {
		r, local, err := s.catalog.ResolvePolicyTargetTx(ctx, tx, a, c.EndpointID, scope)
		if err != nil {
			return nil, err
		}
		if r.Provider.ID != c.ProviderID || r.Model.ID != c.ModelID || r.Version.ID != c.ModelVersionID || r.Model.ProjectID != "" && r.Model.ProjectID != p.ProjectID {
			return nil, tenant.ErrForbidden
		}
		effective := inference.EffectiveCapabilities(r.Target.ModelCapabilities, r.Target.EndpointCapabilities)
		if (spec.LocalOnly || !spec.AllowCloud) && !local || !slices.Contains(spec.Regions, r.Target.Region) || inference.EffectiveCapabilities(effective, spec.RequiredCapabilities) != spec.RequiredCapabilities {
			return nil, tenant.ErrForbidden
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT model_id=$3 AND version_id=$4 AND active AND effective_from<=clock_timestamp() AND ($5::text='' OR currency=$5) FROM catalog.pricing WHERE tenant_id=$1 AND id=$2`, a.TenantID(), c.PricingID, c.ModelID, c.ModelVersionID, func() string {
			if spec.Spending != nil {
				return spec.Spending.Currency
			}
			return ""
		}()).Scan(&valid)
		if err != nil {
			return nil, storageError(err)
		}
		if !valid {
			return nil, tenant.ErrForbidden
		}
		targets = append(targets, configuration.ProviderTarget{Target: r.Target, PricingID: c.PricingID, Local: local})
	}
	return targets, nil
}
