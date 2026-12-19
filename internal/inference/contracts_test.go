// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/contracts_test.go
// Milestone: M1
// Owner: M1-T01
//
// Purpose / responsibilities:
// Verify contracts.go: define canonical inference request, response and usage representation.
//
// Boundaries / invariants:
// Preserve the production contract: No provider-specific network behavior; unknown usage distinct from zero. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test schema, capability and presence semantics.
//
// Task requirement context: GW-M1-T01-R01, GW-M1-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M1-PROVIDER-INFERENCE/M1-T01-CANONICAL-CONTRACTS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommitment(t *testing.T) {
	for _, c := range []ResponseCommitment{{HeadersWritten: true}, {BodyWritten: true}, {Flushed: true}} {
		if !c.Committed() {
			t.Fatal(c)
		}
	}
	if (ResponseCommitment{}).Committed() {
		t.Fatal("premature commitment")
	}
	zero := int64(0)
	u := Usage{InputTokens: &zero}
	if u.InputTokens == nil || *u.InputTokens != 0 || u.OutputTokens != nil {
		t.Fatal("usage presence")
	}
	e := StreamEvent{Kind: TerminalSuccess}
	if e.Usage != nil {
		t.Fatal("terminal implies usage")
	}
}

func TestStoredCapabilityCompatibility(t *testing.T) {
	legacy := `{"chat":true,"embedding__dimensions":true,"structured__output":true,"context__tokens":8192,"max__output__tokens":1024}`
	var caps Capabilities
	if err := json.Unmarshal([]byte(legacy), &caps); err != nil {
		t.Fatal(err)
	}
	if !caps.Chat || !caps.EmbeddingDimensions || !caps.StructuredOutput || caps.ContextTokens != 8192 || caps.MaxOutputTokens != 1024 {
		t.Fatalf("stored capabilities lost: %+v", caps)
	}
	data, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "__") {
		t.Fatalf("legacy names written: %s", data)
	}
	for _, raw := range []string{`{"context__tokens":8192,"context_tokens":1}`, `{"unknown":true}`, `null`} {
		if json.Unmarshal([]byte(raw), &caps) == nil {
			t.Fatalf("invalid capabilities accepted: %s", raw)
		}
	}
}
