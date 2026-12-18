// FILE SPECIFICATION — L2 STANDARD
// Path: benchmarks/k6/stream.js
// Milestone: M9
// Owner: M9-T01
//
// Purpose / responsibilities:
// Measure concurrent SSE sessions, TTFT, slow consumers and disconnects.
//
// Boundaries / invariants:
// Bound test load; distinguish first byte/token and completion.
//
// Dependency boundary:
// Evaluation protocol, pinned workloads, dataset/model versions and raw evidence; no changes to runtime policy authority.
//
// Verification expectations:
// Capture active streams, cancellations and resource trends.
//
// Task requirement context: GW-M9-T01-R01
// Task prerequisites: M8-T02
// References: tasks/M9-EVALUATION-BENCHMARK/M9-T01-SYSTEM-BENCHMARK/TASK.md, docs/EVALUATION_PROTOCOL.md, docs/OBSERVABILITY.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

