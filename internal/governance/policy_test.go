// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/policy_test.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Verify policy.go: define hard constraints, allowed strategies and immutable policy semantics.
//
// Boundaries / invariants:
// Preserve the production contract: Never turn privacy/region/capability restrictions into optional scores. Fixtures must not be reported as runtime evidence.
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
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/inference"
	"testing"
)

func validSpec() PolicySpec {
	ids := []string{"10000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000002", "10000000-0000-4000-8000-000000000003", "10000000-0000-4000-8000-000000000004", "10000000-0000-4000-8000-000000000005"}
	return PolicySpec{Aliases: []string{"assistant"}, AllowedProviders: ids[:1], AllowedModels: ids[1:2], AllowedEndpoints: ids[3:4], Candidates: []Candidate{{ProviderID: ids[0], ModelID: ids[1], ModelVersionID: ids[2], EndpointID: ids[3], PricingID: ids[4]}}, LocalOnly: true, Regions: []string{"vn"}, RequiredCapabilities: inference.Capabilities{Chat: true, ContextTokens: 4096, MaxOutputTokens: 512}, Strategies: []string{"direct"}}
}
func TestInvalidPolicies(t *testing.T) {
	base := validSpec()
	if err := Validate(base); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*PolicySpec){"alias": func(s *PolicySpec) { s.Aliases = []string{"secret://credential"} }, "duplicate": func(s *PolicySpec) { s.Aliases = []string{"a", "a"} }, "cloud": func(s *PolicySpec) { s.AllowCloud = true }, "region": func(s *PolicySpec) { s.Regions = nil }, "capability": func(s *PolicySpec) { s.RequiredCapabilities.ContextTokens = -1 }, "strategy": func(s *PolicySpec) { s.Strategies = []string{"script"} }, "candidate": func(s *PolicySpec) { s.Candidates[0].ProviderID = s.Candidates[0].ModelID }, "fallback": func(s *PolicySpec) { s.FallbackEndpoints = []string{s.Candidates[0].ModelID} }, "pricing": func(s *PolicySpec) { s.Candidates[0].PricingID = "" }, "money": func(s *PolicySpec) {
		s.Spending = &configuration.Spending{Currency: "USD", MaxRequestMicros: -1, MaxPeriodMicros: 1, PeriodSeconds: 3600}
	}}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			spec := base.Clone()
			change(&spec)
			if Validate(spec) == nil {
				t.Fatal("invalid policy accepted")
			}
		})
	}
}
