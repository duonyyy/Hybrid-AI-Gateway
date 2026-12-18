# FILE SPECIFICATION — L2 STANDARD
# Path: services/semantic-router/src/semantic_router/features.py
# Milestone: M7
# Owner: M7-T01
#
# Purpose / responsibilities:
# Extract approved request features using reproducible rules/embeddings.
#
# Boundaries / invariants:
# No unapproved prompt retention or transmission.
#
# Dependency boundary:
# Approved Python dependencies, versioned artifacts and semantic gRPC contract; privacy gate remains in Go.
#
# Verification expectations:
# Test versioned outputs, empty input and bounded resource use.
#
# Task requirement context: GW-M7-T01-R01, GW-M7-T01-R02
# Task prerequisites: M5-T03
# References: tasks/M7-SEMANTIC-ROUTING/M7-T01-SEMANTIC-FEATURES/TASK.md, docs/ROUTING_DESIGN.md, docs/SECURITY_MODEL.md, docs/EVALUATION_PROTOCOL.md
# Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

