// FILE SPECIFICATION — L2 STANDARD
// Path: benchmarks/k6/nonstream.js
// Milestone: M9
// Owner: M9-T01
//
// Purpose / responsibilities:
// Measure nonstream gateway throughput and latency under controlled workloads.
//
// Boundaries / invariants:
// Do not confuse mock gateway RPS with real model inference throughput.
//
// Dependency boundary:
// Evaluation protocol, pinned workloads, dataset/model versions and raw evidence; no changes to runtime policy authority.
//
// Verification expectations:
// Capture warmup, percentiles, errors and raw results.
//
// Task requirement context: GW-M9-T01-R01
// Task prerequisites: M8-T02
// References: tasks/M9-EVALUATION-BENCHMARK/M9-T01-SYSTEM-BENCHMARK/TASK.md, docs/EVALUATION_PROTOCOL.md, docs/OBSERVABILITY.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

