// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/policy.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Define hard constraints, allowed strategies and immutable policy semantics.
//
// Boundaries / invariants:
// Never turn privacy/region/capability restrictions into optional scores.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test invalid policies and hard constraint preservation.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package governance

import (
	"errors"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/tenant"
	"regexp"
	"slices"
	"time"
)

var ErrConflict = errors.New("policy version or alias conflict")

type PolicySpec = configuration.PolicySpec
type Candidate = configuration.Candidate
type Policy struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"-"`
	ProjectID       string     `json:"project_id,omitempty"`
	Name            string     `json:"name"`
	Revision        int64      `json:"revision"`
	RevocationEpoch int64      `json:"revocation_epoch"`
	ActiveVersionID string     `json:"active_version_id,omitempty"`
	PublishedAt     *time.Time `json:"published_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}
type Version struct {
	ID        string     `json:"id"`
	PolicyID  string     `json:"policy_id"`
	Ordinal   int64      `json:"ordinal"`
	Spec      PolicySpec `json:"spec"`
	CreatedAt time.Time  `json:"created_at"`
}

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

func ValidAlias(s string) bool { return aliasPattern.MatchString(s) }
func unique(values []string, max int, valid func(string) bool) bool {
	if len(values) > max {
		return false
	}
	seen := map[string]bool{}
	for _, v := range values {
		if !valid(v) || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func Validate(s PolicySpec) error {
	if len(s.Aliases) == 0 || !unique(s.Aliases, 32, ValidAlias) || len(s.Candidates) == 0 || len(s.Candidates) > 32 || !unique(s.AllowedProviders, 32, tenant.ValidID) || !unique(s.AllowedModels, 32, tenant.ValidID) || !unique(s.AllowedEndpoints, 32, tenant.ValidID) || len(s.Regions) == 0 || !unique(s.Regions, 32, ValidAlias) || !catalog.ValidCapabilities(s.RequiredCapabilities) || s.LocalOnly && s.AllowCloud {
		return tenant.ErrInvalid
	}
	strategies := []string{"direct", "weighted_random", "least_connections", "local_first"}
	if len(s.Strategies) == 0 || !unique(s.Strategies, 4, func(v string) bool { return slices.Contains(strategies, v) }) || !unique(s.FallbackEndpoints, 32, tenant.ValidID) {
		return tenant.ErrInvalid
	}
	providers, models, endpoints := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range s.Candidates {
		if !tenant.ValidID(c.ModelVersionID) || !tenant.ValidID(c.PricingID) || !slices.Contains(s.AllowedProviders, c.ProviderID) || !slices.Contains(s.AllowedModels, c.ModelID) || !slices.Contains(s.AllowedEndpoints, c.EndpointID) || endpoints[c.EndpointID] {
			return tenant.ErrInvalid
		}
		providers[c.ProviderID] = true
		models[c.ModelID] = true
		endpoints[c.EndpointID] = true
	}
	if len(providers) != len(s.AllowedProviders) || len(models) != len(s.AllowedModels) || len(endpoints) != len(s.AllowedEndpoints) {
		return tenant.ErrInvalid
	}
	for _, id := range s.FallbackEndpoints {
		if !endpoints[id] {
			return tenant.ErrInvalid
		}
	}
	if b := s.Spending; b != nil {
		if !slices.Contains([]string{"USD", "EUR", "GBP", "JPY", "CNY", "VND", "KRW", "SGD", "AUD", "CAD"}, b.Currency) || b.MaxRequestMicros < 1 || b.MaxPeriodMicros < 1 || b.MaxRequestMicros > b.MaxPeriodMicros || b.PeriodSeconds < 1 || b.PeriodSeconds > 31536000 {
			return tenant.ErrInvalid
		}
	}
	return nil
}
