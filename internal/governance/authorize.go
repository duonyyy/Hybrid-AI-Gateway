// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/authorize.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Evaluate scoped authorization and revalidate applicable policy at attempt boundary.
//
// Boundaries / invariants:
// Do not infer permission from a routing plan or semantic signal.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test revocation, wrong tenant, stale policy and local-only restrictions.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package governance

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
	"slices"
	"time"
)

// BudgetChecker is a future owner-supplied feasibility boundary, not accounting.
// A spending-constrained attempt is denied without an explicit current result.
type BudgetCheck struct {
	TenantID, ProjectID, KeyID, PolicyVersion, EndpointID string
	Constraints                                           configuration.Spending
}
type BudgetDecision struct {
	TenantID, ProjectID, KeyID, PolicyVersion, EndpointID string
	Allowed                                               bool
	ValidUntil                                            time.Time
}
type BudgetChecker interface {
	Feasible(context.Context, BudgetCheck) (BudgetDecision, error)
}

func (s *Store) build(ctx context.Context, tx pgx.Tx, a tenant.AuthContext, policyID, scope string) (*configuration.PolicySnapshot, error) {
	p, err := s.policy(ctx, tx, a, policyID, scope)
	if err != nil {
		return nil, err
	}
	if p.ActiveVersionID == "" || p.PublishedAt == nil {
		return nil, tenant.ErrForbidden
	}
	row, err := db.New(tx).GetPolicyVersion(ctx, db.GetPolicyVersionParams{TenantID: a.TenantID(), PolicyID: p.ID, ID: p.ActiveVersionID})
	if err != nil {
		return nil, storageError(err)
	}
	v, err := versionRow(row)
	if err != nil {
		return nil, err
	}
	targets, err := s.validateTargets(ctx, tx, a, p, v.Spec, scope)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(v.Spec)
	stamp := time.Now().UTC()
	return configuration.NewSnapshot(configuration.SnapshotIdentity{TenantID: a.TenantID(), ProjectID: p.ProjectID, ActorKeyID: a.KeyID(), PolicyID: p.ID, VersionID: v.ID, Revision: p.Revision, PolicyEpoch: p.RevocationEpoch, PrincipalEpoch: a.RevocationEpoch(), Digest: sha256.Sum256(raw), PublishedAt: p.PublishedAt.UTC(), LoadedAt: stamp, ValidUntil: stamp.Add(configuration.MaxFreshness)}, v.Spec, targets)
}
func (s *Store) Snapshot(ctx context.Context, a tenant.AuthContext, policyID string) (*configuration.PolicySnapshot, error) {
	var snap *configuration.PolicySnapshot
	err := s.tenants.Read(ctx, a, tenant.ScopeInference, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		snap, err = s.build(ctx, tx, a, policyID, tenant.ScopeInference)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err = s.cache.Put(snap); err != nil {
		return nil, configuration.ErrSnapshot
	}
	return snap, nil
}

// CachedSnapshot remains subject to authoritative principal, policy and catalog
// revalidation. The cache never grants access using an old AuthContext alone.
func (s *Store) CachedSnapshot(ctx context.Context, a tenant.AuthContext, policyID string) (*configuration.PolicySnapshot, error) {
	var cached *configuration.PolicySnapshot
	err := s.tenants.Read(ctx, a, tenant.ScopeInference, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.build(ctx, tx, a, policyID, tenant.ScopeInference)
		if err != nil {
			return err
		}
		cached, err = s.cache.Get(a.TenantID(), a.KeyID(), policyID, time.Now())
		if err != nil {
			return configuration.ErrSnapshot
		}
		if cached == nil || !cached.Fresh(time.Now()) {
			return configuration.ErrSnapshot
		}
		c, n := cached.Identity(), current.Identity()
		if c.TenantID != n.TenantID || c.ProjectID != n.ProjectID || c.ActorKeyID != n.ActorKeyID || c.PolicyID != n.PolicyID || c.VersionID != n.VersionID || c.Revision != n.Revision || c.PolicyEpoch != n.PolicyEpoch || c.PrincipalEpoch != n.PrincipalEpoch || c.Digest != n.Digest || !c.PublishedAt.Equal(n.PublishedAt) {
			return configuration.ErrSnapshot
		}
		payload, err := json.Marshal(cached.Spec())
		if err != nil || sha256.Sum256(payload) != n.Digest || !slices.Equal(cached.Targets(), current.Targets()) {
			return configuration.ErrSnapshot
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cached, nil
}

type Attempt struct {
	EndpointID           string
	Strategy             string
	Fallback             bool
	LocalOnly            bool
	Regions              []string
	RequiredCapabilities inference.Capabilities
}
type AttemptAuthorization struct {
	PolicyID, VersionID, EndpointID       string
	Revision, PolicyEpoch, PrincipalEpoch int64
	DecidedAt                             time.Time
}

// AuthorizeAttempt reads authoritative policy, catalog and principal under a
// tenant shared lock on EVERY call. It does not perform or authorize a future
// unbounded network dispatch. M4 owns the unavoidable decision-to-call gap.
func (s *Store) AuthorizeAttempt(ctx context.Context, a tenant.AuthContext, planned *configuration.PolicySnapshot, in Attempt) (AttemptAuthorization, error) {
	if planned == nil || !planned.Fresh(time.Now()) || !tenant.ValidID(in.EndpointID) || !ValidAlias(in.Strategy) || len(in.Regions) > 32 || in.RequiredCapabilities.ContextTokens < 0 || in.RequiredCapabilities.MaxOutputTokens < 0 {
		return AttemptAuthorization{}, configuration.ErrSnapshot
	}
	id := planned.Identity()
	if id.TenantID != a.TenantID() || id.ActorKeyID != a.KeyID() || id.PrincipalEpoch != a.RevocationEpoch() {
		return AttemptAuthorization{}, tenant.ErrForbidden
	}
	var out AttemptAuthorization
	err := s.tenants.Read(ctx, a, tenant.ScopeInference, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.build(ctx, tx, a, id.PolicyID, tenant.ScopeInference)
		if err != nil {
			return err
		}
		now := current.Identity()
		if id.VersionID != now.VersionID || id.Revision != now.Revision || id.PolicyEpoch != now.PolicyEpoch || id.Digest != now.Digest || !planned.Fresh(time.Now()) {
			return configuration.ErrSnapshot
		}
		spec := current.Spec()
		if !slices.Contains(spec.Strategies, in.Strategy) || in.Fallback && !slices.Contains(spec.FallbackEndpoints, in.EndpointID) {
			return tenant.ErrForbidden
		}
		found := false
		for _, target := range current.Targets() {
			if target.Target.Identity.EndpointID != in.EndpointID {
				continue
			}
			found = true
			caps := inference.EffectiveCapabilities(target.Target.ModelCapabilities, target.Target.EndpointCapabilities)
			if in.LocalOnly && !target.Local || len(in.Regions) > 0 && !slices.Contains(in.Regions, target.Target.Region) || inference.EffectiveCapabilities(caps, in.RequiredCapabilities) != in.RequiredCapabilities {
				return tenant.ErrForbidden
			}
		}
		if !found {
			return tenant.ErrForbidden
		}
		var feasibilityUntil time.Time
		if spec.Spending != nil {
			if s.budget == nil {
				return tenant.ErrUnavailable
			}
			bounded, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			project := id.ProjectID
			if a.ProjectID() != "" {
				project = a.ProjectID()
			}
			decision, err := s.budget.Feasible(bounded, BudgetCheck{TenantID: a.TenantID(), ProjectID: project, KeyID: a.KeyID(), PolicyVersion: id.VersionID, EndpointID: in.EndpointID, Constraints: *spec.Spending})
			if err != nil || bounded.Err() != nil {
				return tenant.ErrUnavailable
			}
			if !decision.Allowed || decision.ProjectID != project || decision.KeyID != a.KeyID() || decision.TenantID != a.TenantID() || decision.PolicyVersion != id.VersionID || decision.EndpointID != in.EndpointID || !decision.ValidUntil.After(time.Now()) || decision.ValidUntil.Sub(time.Now()) > configuration.MaxFreshness {
				return tenant.ErrForbidden
			}
			feasibilityUntil = decision.ValidUntil
		}
		// Expiration advances independently of locks. Check it again at the final
		// decision, after any bounded feasibility IO, while revocation stays locked.
		var valid bool
		var stamp time.Time
		if err := tx.QueryRow(ctx, "SELECT revoked_at IS NULL AND (expires_at IS NULL OR expires_at>clock_timestamp()),clock_timestamp() FROM identity.api_keys WHERE tenant_id=$1 AND id=$2", a.TenantID(), a.KeyID()).Scan(&valid, &stamp); err != nil {
			return tenant.ErrUnavailable
		}
		if !valid {
			return tenant.ErrUnauthenticated
		}
		if ctx.Err() != nil || !planned.Fresh(time.Now()) || !feasibilityUntil.IsZero() && !feasibilityUntil.After(time.Now()) {
			return configuration.ErrSnapshot
		}
		out = AttemptAuthorization{PolicyID: id.PolicyID, VersionID: id.VersionID, EndpointID: in.EndpointID, Revision: id.Revision, PolicyEpoch: id.PolicyEpoch, PrincipalEpoch: a.RevocationEpoch(), DecidedAt: stamp.UTC()}
		return nil
	})
	return out, err
}

type Alias struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

func (s *Store) Aliases(ctx context.Context, a tenant.AuthContext, after string) ([]Alias, string, error) {
	if after != "" && !ValidAlias(after) {
		return nil, "", tenant.ErrInvalid
	}
	out := []Alias{}
	next := ""
	err := s.tenants.Read(ctx, a, tenant.ScopeInference, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := db.New(tx).ListPolicyAliases(ctx, db.ListPolicyAliasesParams{TenantID: a.TenantID(), AfterName: after, ProjectID: ptr(a.ProjectID())})
		if err != nil {
			return storageError(err)
		}
		checked := map[string]*configuration.PolicySnapshot{}
		for _, row := range rows {
			snap, ok := checked[row.PolicyID]
			if !ok {
				snap, err = s.build(ctx, tx, a, row.PolicyID, tenant.ScopeInference)
				if err != nil {
					if errors.Is(err, tenant.ErrForbidden) || errors.Is(err, tenant.ErrNotFound) {
						checked[row.PolicyID] = nil
						continue
					}
					return err
				}
				checked[row.PolicyID] = snap
			}
			if snap == nil {
				continue
			}
			if snap.Identity().VersionID != row.VersionID || !slices.Contains(snap.Spec().Aliases, row.Name) {
				return configuration.ErrSnapshot
			}
			out = append(out, Alias{row.Name, "model", snap.Identity().PublishedAt.Unix(), "tenant"})
		}
		if len(rows) == 100 {
			next = rows[len(rows)-1].Name
		}
		return nil
	})
	return out, next, err
}
func (s *Store) ResolveAlias(ctx context.Context, a tenant.AuthContext, name string) (*configuration.PolicySnapshot, error) {
	if !ValidAlias(name) {
		return nil, tenant.ErrInvalid
	}
	var snap *configuration.PolicySnapshot
	err := s.tenants.Read(ctx, a, tenant.ScopeInference, func(ctx context.Context, tx pgx.Tx) error {
		row, err := db.New(tx).GetPolicyAlias(ctx, db.GetPolicyAliasParams{TenantID: a.TenantID(), Name: name})
		if err != nil {
			return storageError(err)
		}
		snap, err = s.build(ctx, tx, a, row.PolicyID, tenant.ScopeInference)
		if err != nil {
			return err
		}
		if snap == nil {
			return configuration.ErrSnapshot
		}
		if snap.Identity().VersionID != row.VersionID || !slices.Contains(snap.Spec().Aliases, name) {
			return configuration.ErrSnapshot
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err = s.cache.Put(snap); err != nil {
		return nil, configuration.ErrSnapshot
	}
	return snap, nil
}
