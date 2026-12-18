// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/errors.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Normalize provider error codes, retry hints and dispatch/usage certainty.
//
// Boundaries / invariants:
// Do not leak raw provider bodies or infer no dispatch from HTTP 5xx.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Test status mappings, ambiguity and redaction.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package provider

import (
	"hybrid-ai-gateway/internal/inference"
	"strconv"
	"time"
)

func Failure(code string, status int, dispatch inference.DispatchCertainty) *inference.ProviderError {
	return &inference.ProviderError{Code: code, HTTPStatus: status, Dispatch: dispatch}
}
func HTTPError(status int, retryAfter string) *inference.ProviderError {
	code := "upstream_error"
	switch {
	case status == 429:
		code = "rate_limited"
	case status == 401 || status == 403:
		code = "upstream_auth"
	case status >= 300 && status < 400:
		code = "redirect_denied"
	case status == 400 || status == 422:
		code = "upstream_invalid_request"
	}
	e := Failure(code, status, inference.Confirmed)
	e.RetryHint = status == 429 || status >= 500
	if n, err := strconv.ParseInt(retryAfter, 10, 32); err == nil && n >= 0 {
		e.RetryAfter = time.Duration(n) * time.Second
	} else if t, err := time.Parse(time.RFC1123, retryAfter); err == nil {
		e.RetryAfter = max(time.Duration(0), time.Until(t))
	}
	return e
}
