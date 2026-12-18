// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/validation_test.go
// Milestone: M1
// Owner: M1-T01
//
// Purpose / responsibilities:
// Verify validation.go: validate canonical request fields, limits and capability constraints.
//
// Boundaries / invariants:
// Preserve the production contract: Reject unsupported fields; no silent truncation or upstream URL override. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test malformed requests, bounds and unsupported features.
//
// Task requirement context: GW-M1-T01-R01, GW-M1-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M1-PROVIDER-INFERENCE/M1-T01-CANONICAL-CONTRACTS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference

import (
	"strings"
	"testing"
	"time"
)

func TestValidation(t *testing.T) {
	r := ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now(), Messages: []Message{{Role: User, Content: []Content{{Type: "text", Text: "hello"}}}}, Parameters: GenerationParameters{MaxOutputTokens: 2}}
	c := Capabilities{Chat: true, ContextTokens: 10, MaxOutputTokens: 5}
	if err := ValidateChat(r, c, 8); err != nil {
		t.Fatal(err)
	}
	if ValidateChat(r, c, 9) == nil {
		t.Fatal("context overflow")
	}
	r.Stream = true
	if ValidateChat(r, c, 1) == nil {
		t.Fatal("unsupported stream")
	}
	if Decode(strings.NewReader(`{"unknown":1}`), &ChatRequest{}) == nil {
		t.Fatal("unknown field")
	}
	if Decode(strings.NewReader(`{} {}`), &ChatRequest{}) == nil {
		t.Fatal("trailing value")
	}
}

func TestEventUnionAndUsage(t *testing.T) {
	zero := int64(0)
	negative := int64(-1)
	if ValidateUsage(Usage{InputTokens: &zero}) != nil {
		t.Fatal("zero must be known")
	}
	if ValidateUsage(Usage{OutputTokens: &negative}) == nil {
		t.Fatal("negative usage")
	}
	for _, event := range []StreamEvent{{Kind: TerminalSuccess, Usage: &Usage{}}, {Kind: UsageEvent}, {Kind: ContentDelta, Content: &Content{}, Tool: &ToolCallDelta{}}} {
		if ValidateEvent(event) == nil {
			t.Fatal("invalid event accepted")
		}
	}
	if ValidateEvent(StreamEvent{Kind: TerminalSuccess}) != nil {
		t.Fatal("success requires no usage")
	}
	if ValidateEvent(StreamEvent{Kind: UsageEvent, Usage: &Usage{}}) != nil {
		t.Fatal("unknown usage valid")
	}
}
func TestStrictDecode(t *testing.T) {
	for _, raw := range []string{`null`, `{"parameters":{"unknown":1}}`, `{"upstream_url":"https://example.com"}`, `{} []`} {
		var r ChatRequest
		if Decode(strings.NewReader(raw), &r) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
func TestSchemaAndLimits(t *testing.T) {
	base := ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now(), Messages: []Message{{Role: User, Content: []Content{{Type: "text", Text: "hello"}}}}, Parameters: GenerationParameters{MaxOutputTokens: 2}}
	caps := Capabilities{Chat: true, Tools: true, StructuredOutput: true, ContextTokens: 10, MaxOutputTokens: 5}
	for _, schema := range []string{`null`, `[]`, `1`, `"schema"`} {
		r := base
		r.Tools = []ToolDefinition{{Name: "f", Parameters: []byte(schema)}}
		if ValidateChat(r, caps, 1) == nil {
			t.Fatalf("accepted %s", schema)
		}
	}
	for _, tokens := range []int64{-1, 9, 9223372036854775807} {
		if ValidateChat(base, caps, tokens) == nil {
			t.Fatal("accepted token overflow")
		}
	}
	limited := EffectiveCapabilities(caps, Capabilities{Chat: true, ContextTokens: 8, MaxOutputTokens: 2})
	if limited.Tools || limited.ContextTokens != 8 || limited.MaxOutputTokens != 2 {
		t.Fatal("capability intersection")
	}
}

func TestInvalidSchemaVocabularyAndExternalReferences(t *testing.T) {
	for _, raw := range []string{`{"type":"invalid-kind"}`, `{"type":3}`, `{"$ref":"https://example.invalid/schema"}`, `{"$ref":"file:///etc/passwd"}`} {
		if validSchema([]byte(raw)) {
			t.Fatalf("invalid or external schema accepted: %s", raw)
		}
	}
	if !validSchema([]byte(`{"type":"object","properties":{"x":{"$ref":"#/$defs/value"}},"$defs":{"value":{"type":"string"}}}`)) {
		t.Fatal("local reference rejected")
	}
}
