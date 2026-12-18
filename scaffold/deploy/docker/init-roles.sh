# FILE SPECIFICATION — L2 STANDARD
# Path: deploy/docker/init-roles.sh
# Milestone: M0
# Owner: M0-T04
#
# Purpose / responsibilities:
# Bootstrap separate development owner, migrator and runtime roles.
#
# Boundaries / invariants:
# No superuser or BYPASSRLS for app; never reset existing data silently.
#
# Dependency boundary:
# Approved toolchain, runtime configuration and deployment/CI contracts; no bypass of activation or security gates.
#
# Verification expectations:
# Test actual grants, role separation and initialization failure.
#
# Task requirement context: GW-M0-T04-R01, GW-M0-T04-R02, GW-M0-T04-R03
# Task prerequisites: M0-T03
# References: tasks/M0-FOUNDATION/M0-T04-DEVEX-AND-CLOSURE/TASK.md, docs/ARCHITECTURE.md, docs/CODING_STANDARDS.md, docs/SECURITY_MODEL.md, docs/DEPLOYMENT.md, docs/OBSERVABILITY.md
# Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

