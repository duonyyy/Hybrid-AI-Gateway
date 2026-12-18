// FILE SPECIFICATION — L2 STANDARD
// Path: internal/tenant/tenant.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Define tenant identity, ownership and lifecycle constraints.
//
// Boundaries / invariants:
// No API key verification or policy execution.
//
// Dependency boundary:
// Scoped identity contracts and PostgreSQL persistence; no global tenant state.
//
// Verification expectations:
// Test valid identity and state transitions.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package tenant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	identitydb "hybrid-ai-gateway/queries/identity/db"
	"strings"
	"time"
)

type Tenant struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Active          bool      `json:"active"`
	RevocationEpoch int64     `json:"revocation_epoch"`
	CreatedAt       time.Time `json:"created_at"`
}

func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", ErrUnavailable
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}

func ValidID(id string) bool {
	if len(id) != 36 || id == "00000000-0000-0000-0000-000000000000" {
		return false
	}
	for i, c := range id {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func ValidName(name string) bool {
	return len(name) > 0 && len(name) <= 200 && strings.TrimSpace(name) == name && !strings.ContainsAny(name, "\x00\r\n")
}

func (s *Store) Get(ctx context.Context, a AuthContext) (Tenant, error) {
	var result Tenant
	err := s.Read(ctx, a, ScopeRead, func(ctx context.Context, tx pgx.Tx) error {
		row, err := identitydb.New(tx).GetTenant(ctx, a.TenantID())
		if err != nil {
			return databaseError(err)
		}
		result = Tenant(row)
		result.CreatedAt = result.CreatedAt.UTC()
		return nil
	})
	if err != nil {
		return Tenant{}, err
	}
	return result, nil
}
func (s *Store) Update(ctx context.Context, a AuthContext, name string, active bool) (Tenant, error) {
	if !ValidName(name) {
		return Tenant{}, ErrInvalid
	}
	var result Tenant
	err := s.AuthorizedTx(ctx, a, ScopeTenantWrite, "", "tenant.update", a.TenantID(), func(ctx context.Context, tx pgx.Tx) error {
		row, err := identitydb.New(tx).UpdateTenant(ctx, identitydb.UpdateTenantParams{ID: a.TenantID(), Name: name, Active: active})
		if err != nil {
			return databaseError(err)
		}
		result = Tenant(row)
		result.CreatedAt = result.CreatedAt.UTC()
		return nil
	})
	if err != nil {
		return Tenant{}, err
	}
	return result, nil
}
