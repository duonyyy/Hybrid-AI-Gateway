// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/capabilities.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Define normalized capability descriptions used with model/version/endpoint resolution.
//
// Boundaries / invariants:
// No provider-wide assumption that all models support a feature.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Test context, tool, image and structured output constraints.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package provider

import "hybrid-ai-gateway/internal/inference"

func Unsupported() error { return Failure("unsupported_feature", 400, inference.NotSent) }

// No default provider-wide capabilities. Config must contain both model and endpoint approval.
