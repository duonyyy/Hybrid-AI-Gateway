// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/compatible/adapter.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Translate canonical requests and normalize responses, errors and usage for registered OpenAI-compatible local/cloud endpoints, including vLLM/SGLang/Ollama where supported.
//
// Boundaries / invariants:
// Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields.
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
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/openai"
)

// Protocol selects the approved server wire dialect. Native Ollama /api is not OpenAI-compatible.
type Protocol string

const (
	VLLM             Protocol = "vllm"
	SGLang           Protocol = "sglang"
	Ollama           Protocol = "ollama"
	OpenAICompatible Protocol = "openai-compatible"
)

type codec struct {
	openai.Codec
	protocol Protocol
}

func New(c provider.Config, p Protocol) (*provider.Client, error) {
	switch p {
	case VLLM, SGLang, Ollama, OpenAICompatible:
	default:
		return nil, provider.Unsupported()
	}
	return provider.New(c, codec{protocol: p})
}
func (c codec) Chat(r inference.ChatRequest) (string, any, error) {
	path, payload, e := c.Codec.Chat(r)
	if e != nil {
		return path, nil, e
	}
	b := payload.(map[string]any)
	b["max_tokens"] = b["max_completion_tokens"]
	delete(b, "max_completion_tokens")
	return path, b, nil
}
