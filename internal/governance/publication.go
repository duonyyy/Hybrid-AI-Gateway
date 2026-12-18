// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/publication.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Coordinate atomic versioned policy publication and audit.
//
// Boundaries / invariants:
// No in-place mutation of published snapshots; reject stale writes.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test concurrent publication and rollback.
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
	"github.com/jackc/pgx/v5"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
	"time"
	"unicode/utf8"
)

func (s *Store) Create(ctx context.Context, a tenant.AuthContext, project, name string) (Policy, error) {
	if !tenant.ValidName(name) || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 || project != "" && !tenant.ValidID(project) {
		return Policy{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return Policy{}, err
	}
	var out Policy
	err = s.tenants.AuthorizedTxWithAudit(ctx, a, tenant.ScopePolicyWrite, project, "policy.create", id, func() tenant.AuditDetails { return tenant.AuditDetails{ProjectID: project, NewVersion: "1"} }, func(ctx context.Context, tx pgx.Tx) error {
		if project != "" {
			var active bool
			if err := tx.QueryRow(ctx, "SELECT active FROM identity.projects WHERE tenant_id=$1 AND id=$2", a.TenantID(), project).Scan(&active); err != nil {
				return storageError(err)
			}
			if !active {
				return tenant.ErrForbidden
			}
		}
		row, err := db.New(tx).CreatePolicy(ctx, db.CreatePolicyParams{TenantID: a.TenantID(), ID: id, ProjectID: ptr(project), Name: name})
		if err != nil {
			return storageError(err)
		}
		out = policyRow(row)
		return nil
	})
	if err != nil {
		return Policy{}, err
	}
	return out, nil
}
func (s *Store) CreateVersion(ctx context.Context, a tenant.AuthContext, policyID string, expected int64, spec PolicySpec) (Version, Policy, error) {
	spec = spec.Clone()
	if !tenant.ValidID(policyID) || expected < 1 || Validate(spec) != nil {
		return Version{}, Policy{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return Version{}, Policy{}, err
	}
	var out Version
	var next Policy
	var details tenant.AuditDetails
	err = s.tenants.AuthorizedTxWithAudit(ctx, a, tenant.ScopePolicyWrite, a.ProjectID(), "policy.version.create", policyID, func() tenant.AuditDetails { return details }, func(ctx context.Context, tx pgx.Tx) error {
		p, err := s.policy(ctx, tx, a, policyID, tenant.ScopePolicyWrite)
		if err != nil {
			return err
		}
		if p.Revision != expected {
			return ErrConflict
		}
		if _, err = s.validateTargets(ctx, tx, a, p, spec, tenant.ScopePolicyWrite); err != nil {
			return err
		}
		var ordinal int64
		if err = tx.QueryRow(ctx, "SELECT COALESCE(max(ordinal),0)+1 FROM routing.policy_versions WHERE tenant_id=$1 AND policy_id=$2", a.TenantID(), policyID).Scan(&ordinal); err != nil {
			return storageError(err)
		}
		raw, err := json.Marshal(spec)
		if err != nil || len(raw) > 32768 {
			return tenant.ErrInvalid
		}
		digest := sha256.Sum256(raw)
		q := db.New(tx)
		row, err := q.CreatePolicyVersion(ctx, db.CreatePolicyVersionParams{TenantID: a.TenantID(), PolicyID: policyID, ID: id, Ordinal: ordinal, Spec: raw, Digest: digest[:]})
		if err != nil {
			return storageError(err)
		}
		out, err = versionRow(row)
		if err != nil {
			return err
		}
		for _, c := range spec.Candidates {
			if err = q.InsertPolicyTarget(ctx, db.InsertPolicyTargetParams{TenantID: a.TenantID(), PolicyID: policyID, VersionID: id, EndpointID: c.EndpointID, ProviderID: c.ProviderID, ModelID: c.ModelID, ModelVersionID: c.ModelVersionID, PricingID: c.PricingID}); err != nil {
				return storageError(err)
			}
		}
		next, err = updatePolicy(ctx, q, p, p.ActiveVersionID, p.PublishedAt, p.RevocationEpoch)
		if err != nil {
			return err
		}
		details = tenant.AuditDetails{ProjectID: p.ProjectID, PreviousVersion: p.ActiveVersionID, NewVersion: id}
		return nil
	})
	if err != nil {
		return Version{}, Policy{}, err
	}
	return out, next, nil
}
func updatePolicy(ctx context.Context, q *db.Queries, p Policy, version string, published *time.Time, epoch int64) (Policy, error) {
	r, err := q.UpdatePolicy(ctx, db.UpdatePolicyParams{TenantID: p.TenantID, ID: p.ID, ActiveVersionID: ptr(version), PublishedAt: published, RevocationEpoch: epoch, Revision: p.Revision})
	if err != nil {
		if err == pgx.ErrNoRows {
			return Policy{}, ErrConflict
		}
		return Policy{}, storageError(err)
	}
	return policyRow(r), nil
}
func (s *Store) Publish(ctx context.Context, a tenant.AuthContext, policyID, versionID string, expected int64) (Policy, error) {
	return s.changeActive(ctx, a, policyID, versionID, expected, false)
}
func (s *Store) Revoke(ctx context.Context, a tenant.AuthContext, policyID string, expected int64) (Policy, error) {
	return s.changeActive(ctx, a, policyID, "", expected, true)
}
func (s *Store) changeActive(ctx context.Context, a tenant.AuthContext, policyID, versionID string, expected int64, revoke bool) (Policy, error) {
	if !tenant.ValidID(policyID) || !revoke && !tenant.ValidID(versionID) || expected < 1 {
		return Policy{}, tenant.ErrInvalid
	}
	action := "policy.publish"
	if revoke {
		action = "policy.revoke"
	}
	var out Policy
	var details tenant.AuditDetails
	err := s.tenants.AuthorizedTxWithAudit(ctx, a, tenant.ScopePolicyWrite, a.ProjectID(), action, policyID, func() tenant.AuditDetails { return details }, func(ctx context.Context, tx pgx.Tx) error {
		p, err := s.policy(ctx, tx, a, policyID, tenant.ScopePolicyWrite)
		if err != nil {
			return err
		}
		if p.Revision != expected || revoke && p.ActiveVersionID == "" || !revoke && p.ActiveVersionID == versionID {
			return ErrConflict
		}
		q := db.New(tx)
		var published *time.Time
		epoch := p.RevocationEpoch
		if !revoke {
			row, err := q.GetPolicyVersion(ctx, db.GetPolicyVersionParams{TenantID: a.TenantID(), PolicyID: policyID, ID: versionID})
			if err != nil {
				return storageError(err)
			}
			v, err := versionRow(row)
			if err != nil {
				return err
			}
			if _, err = s.validateTargets(ctx, tx, a, p, v.Spec, tenant.ScopePolicyWrite); err != nil {
				return err
			}
			if err = q.DeletePolicyAliases(ctx, db.DeletePolicyAliasesParams{TenantID: a.TenantID(), PolicyID: policyID}); err != nil {
				return storageError(err)
			}
			for _, alias := range v.Spec.Aliases {
				if err = q.CreatePolicyAlias(ctx, db.CreatePolicyAliasParams{TenantID: a.TenantID(), PolicyID: policyID, VersionID: versionID, Name: alias}); err != nil {
					return storageError(err)
				}
			}
			var stamp time.Time
			if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&stamp); err != nil {
				return tenant.ErrUnavailable
			}
			stamp = stamp.UTC()
			published = &stamp
		} else {
			epoch++
			if err = q.DeletePolicyAliases(ctx, db.DeletePolicyAliasesParams{TenantID: a.TenantID(), PolicyID: policyID}); err != nil {
				return storageError(err)
			}
		}
		out, err = updatePolicy(ctx, q, p, versionID, published, epoch)
		if err != nil {
			return err
		}
		details = tenant.AuditDetails{ProjectID: p.ProjectID, PreviousVersion: p.ActiveVersionID, NewVersion: versionID}
		return nil
	})
	if err != nil {
		return Policy{}, err
	}
	return out, nil
}
