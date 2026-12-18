# FILE SPECIFICATION — L2 STANDARD
# Path: evaluation/experiments/metrics.py
# Milestone: M9
# Owner: M9-T02
#
# Purpose / responsibilities:
# Compute quality, cost, latency, error and policy violation metrics.
#
# Boundaries / invariants:
# Keep unknown cost distinct from zero; disclose uncertainty.
#
# Dependency boundary:
# Evaluation protocol, pinned workloads, dataset/model versions and raw evidence; no changes to runtime policy authority.
#
# Verification expectations:
# Test known fixtures, missing values and denominator handling.
#
# Task requirement context: GW-M9-T02-R01, GW-M9-T02-R02
# Task prerequisites: M6-T02, M7-T02, M8-T02
# References: tasks/M9-EVALUATION-BENCHMARK/M9-T02-ROUTING-EVALUATION/TASK.md, docs/EVALUATION_PROTOCOL.md, docs/OBSERVABILITY.md
# Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

