// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/pricing.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Represent immutable versioned prices, currency and billable units.
//
// Boundaries / invariants:
// No float money or historical price mutation.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test invalid prices, unit compatibility and version resolution.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import "time"

type Pricing struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"-"`
	ModelID         string    `json:"model_id"`
	VersionID       string    `json:"version_id"`
	Version         int64     `json:"version"`
	Currency        string    `json:"currency"`
	UnitTokens      int64     `json:"unit_tokens"`
	InputMicros     int64     `json:"input_micros"`
	OutputMicros    int64     `json:"output_micros"`
	CacheMicros     int64     `json:"cache_micros"`
	ReasoningMicros int64     `json:"reasoning_micros"`
	EffectiveFrom   time.Time `json:"effective_from"`
	Active          bool      `json:"active"`
	Revision        int64     `json:"revision"`
	CreatedAt       time.Time `json:"created_at"`
}

func (p Pricing) Valid() bool {
	switch p.Currency {
	case "USD", "VND", "EUR", "GBP", "JPY", "CNY", "AUD", "CAD", "SGD", "KRW":
	default:
		return false
	}
	return p.Version > 0 && p.UnitTokens > 0 && p.UnitTokens <= 1_000_000_000_000 && p.InputMicros >= 0 && p.OutputMicros >= 0 && p.CacheMicros >= 0 && p.ReasoningMicros >= 0 && !p.EffectiveFrom.IsZero()
}
