# FILE SPECIFICATION — L2 STANDARD
# Path: deploy/docker/smoke.sh
# Milestone: M0
# Owner: M0-T04
#
# Purpose / responsibilities:
# Exercise local Compose startup, migrations, health, isolation and cleanup.
#
# Boundaries / invariants:
# Fail on real errors; do not delete user data volumes by default.
#
# Dependency boundary:
# Approved toolchain, runtime configuration and deployment/CI contracts; no bypass of activation or security gates.
#
# Verification expectations:
# Run against actual containers and preserve exit evidence.
#
# Task requirement context: GW-M0-T04-R01, GW-M0-T04-R02, GW-M0-T04-R03
# Task prerequisites: M0-T03
# References: tasks/M0-FOUNDATION/M0-T04-DEVEX-AND-CLOSURE/TASK.md, docs/ARCHITECTURE.md, docs/CODING_STANDARDS.md, docs/SECURITY_MODEL.md, docs/DEPLOYMENT.md, docs/OBSERVABILITY.md
# Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

