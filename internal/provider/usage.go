// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/usage.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Normalize input/output/cache/reasoning usage and presence indicators.
//
// Boundaries / invariants:
// No billing settlement; absent usage is not zero.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Test provider-specific units, omitted fields and verified zero.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package provider

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/inference"
)

// Usage preserves every nonnegative integer counter, including nested provider details.
func Usage(raw json.RawMessage, input, output, cache, reasoning string) (inference.Usage, error) {
	u := inference.Usage{Provenance: "upstream"}
	if len(raw) == 0 || string(raw) == "null" {
		return inference.Usage{}, nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return u, Failure("invalid_usage", 502, inference.Confirmed)
	}
	u.ProviderDetails = m
	u.ProviderCounters = map[string]int64{}
	var flatten func(map[string]json.RawMessage, string) error
	flatten = func(fields map[string]json.RawMessage, prefix string) error {
		for k, v := range fields {
			if len(v) == 0 || string(v) == "null" {
				continue
			}
			var child map[string]json.RawMessage
			if v[0] == '{' {
				if json.Unmarshal(v, &child) != nil {
					return Unsupported()
				}
				if e := flatten(child, prefix+k+"."); e != nil {
					return e
				}
				continue
			}
			var n int64
			if json.Unmarshal(v, &n) == nil {
				if n < 0 {
					return Unsupported()
				}
				u.ProviderCounters[prefix+k] = n
			}
		}
		return nil
	}
	if e := flatten(m, ""); e != nil {
		return u, e
	}
	get := func(k string) *int64 {
		v, ok := u.ProviderCounters[k]
		if !ok {
			return nil
		}
		return &v
	}
	u.InputTokens = get(input)
	u.OutputTokens = get(output)
	u.CacheTokens = get(cache)
	u.ReasoningTokens = get(reasoning)
	return u, inference.ValidateUsage(u)
}
func Finish(s string) (inference.FinishReason, error) {
	switch s {
	case "stop", "end_turn", "stop_sequence", "STOP":
		return inference.FinishStop, nil
	case "length", "max_tokens", "MAX_TOKENS":
		return inference.FinishLength, nil
	case "tool_calls", "tool_use":
		return inference.FinishTools, nil
	case "content_filter", "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT":
		return inference.FinishFiltered, nil
	}
	return "", Failure("unknown_finish_reason", 502, inference.Confirmed)
}
