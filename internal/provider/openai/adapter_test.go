// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/openai/adapter_test.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Verify adapter.go: translate canonical requests and normalize responses, errors and usage for OpenAI chat, streaming and supported embedding wire formats.
//
// Boundaries / invariants:
// Preserve the production contract: Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Use openai HTTP contract fixtures for request mapping, streaming, errors, cancellation and upstream call count.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package openai

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/contracttest"
	"strings"
	"testing"
	"time"
)

func TestHTTPContracts(t *testing.T) {
	contracttest.Run(t, New, contracttest.Fixture{Path: "/chat/completions", AuthHeader: "Authorization", Response: `{"id":"upstream","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`, Stream: "data: {\"id\":\"upstream\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":null}]}\n\ndata: {\"id\":\"upstream\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"})
}

func TestTranslationAndUsage(t *testing.T) {
	req := inference.ChatRequest{RequestID: "r", Model: "selected-model", Deadline: time.Now().Add(time.Minute), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "question"}, {Type: "image", URL: "https://example.com/image.png", MIME: "image/png"}}}}, Tools: []inference.ToolDefinition{{Name: "lookup", Description: "fixture", Parameters: json.RawMessage(`{"type":"object","properties":{}}`)}}, Output: &inference.StructuredOutput{Type: "json_schema", Schema: json.RawMessage(`{"type":"object","properties":{"answer":{"type":"string"}}}`)}, Parameters: inference.GenerationParameters{MaxOutputTokens: 12}}
	_, body, err := (Codec{}).Chat(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"question", "lookup", "image.png", "answer", "12"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("translation missing %s", want)
		}
	}
	u, err := usage(json.RawMessage(`{"prompt_tokens":0,"prompt_tokens_details":{"cached_tokens":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if u.InputTokens == nil || *u.InputTokens != 0 || u.OutputTokens != nil {
		t.Fatal("usage availability lost")
	}
	_, err = provider.Finish("new_unknown_reason")
	if err == nil {
		t.Fatal("unrecognized finish silently accepted")
	}
}
