// FILE SPECIFICATION — L2 STANDARD
// Path: benchmarks/k6/mixed.js
// Milestone: M9
// Owner: M9-T01
//
// Purpose / responsibilities:
// Exercise concurrent stream and nonstream traffic together.
//
// Boundaries / invariants:
// Separate gateway overhead from upstream latency; do not claim model quality.
//
// Dependency boundary:
// Evaluation protocol, pinned workloads, dataset/model versions and raw evidence; no changes to runtime policy authority.
//
// Verification expectations:
// Record workload mix, throughput, rejects and latency.
//
// Task requirement context: GW-M9-T01-R01
// Task prerequisites: M8-T02
// References: tasks/M9-EVALUATION-BENCHMARK/M9-T01-SYSTEM-BENCHMARK/TASK.md, docs/EVALUATION_PROTOCOL.md, docs/OBSERVABILITY.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

