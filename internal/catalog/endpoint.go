// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/endpoint.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Define registered endpoint identity, model/version, region and shared capacity domain.
//
// Boundaries / invariants:
// Do not permit client-supplied upstream URL or secret values.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test endpoint compatibility, ownership and historical resolution.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"fmt"
	"hybrid-ai-gateway/internal/inference"
	"time"
)

type Endpoint struct {
	ID             string                 `json:"id"`
	TenantID       string                 `json:"-"`
	ProviderID     string                 `json:"provider_id"`
	ModelID        string                 `json:"model_id"`
	VersionID      string                 `json:"version_id"`
	CredentialID   string                 `json:"-"`
	BaseURL        string                 `json:"-"`
	PolicyID       string                 `json:"-"`
	Region         string                 `json:"region"`
	CapacityDomain string                 `json:"-"`
	Capabilities   inference.Capabilities `json:"capabilities"`
	UsageReporting UsageReporting         `json:"usage_reporting"`
	Active         bool                   `json:"active"`
	Revision       int64                  `json:"revision"`
	CreatedAt      time.Time              `json:"created_at"`
}

func (e Endpoint) String() string {
	return fmt.Sprintf("endpoint %s [INTERNAL DETAILS REDACTED]", e.ID)
}
func (e Endpoint) GoString() string { return e.String() }

// ResolvedTarget is an internal composition value, never a public response.
type ResolvedTarget struct {
	Target     inference.Target    `json:"-"`
	Provider   Provider            `json:"-"`
	Model      Model               `json:"-"`
	Version    ModelVersion        `json:"-"`
	Endpoint   Endpoint            `json:"-"`
	Credential CredentialReference `json:"-"`
}

func (ResolvedTarget) String() string     { return "catalog target [REDACTED]" }
func (r ResolvedTarget) GoString() string { return r.String() }
