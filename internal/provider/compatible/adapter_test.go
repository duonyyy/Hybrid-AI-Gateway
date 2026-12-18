// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/compatible/adapter_test.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Verify adapter.go: translate canonical requests and normalize responses, errors and usage for registered OpenAI-compatible local/cloud endpoints, including vLLM/SGLang/Ollama where supported.
//
// Boundaries / invariants:
// Preserve the production contract: Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Use compatible HTTP contract fixtures for request mapping, streaming, errors, cancellation and upstream call count.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package compatible

import (
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/contracttest"
	"testing"
)

func TestHTTPContracts(t *testing.T) {
	for _, dialect := range []Protocol{VLLM, SGLang, Ollama, OpenAICompatible} {
		t.Run(string(dialect), func(t *testing.T) {
			contracttest.Run(t, func(c provider.Config) (*provider.Client, error) { return New(c, dialect) }, contracttest.Fixture{Path: "/chat/completions", AuthHeader: "Authorization", Response: `{"id":"upstream","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`, Stream: "data: {\"id\":\"upstream\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":null}]}\n\ndata: {\"id\":\"upstream\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"})
		})
	}
}
