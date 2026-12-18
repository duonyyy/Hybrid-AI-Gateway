<!--
FILE SPECIFICATION — L2 STANDARD
Path: CONTRIBUTING.md
Milestone: CROSS_MILESTONE
Owner: Architect / integration steward (proposed)

Purpose / responsibilities:
Guide contributors through review, changes and verification workflow.

Boundaries / invariants:
Do not bypass task ownership or approval.

Dependency boundary:
Follow the referenced architecture and task authority; no new dependency or scope implied by this annotation.

Verification expectations:
Review onboarding steps against AGENTS.md.

Task requirement context: See governing documents; no task ID assigned.
Task prerequisites: See task/architecture authority.
References: docs/ARCHITECTURE.md, docs/IMPLEMENTATION_PLAN.md
Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.
-->

# Contributing
Follow AGENTS.md. Branch `task/<task-id>` from verified dependency merge; use isolated git worktrees. Review task ownership, run `make check` with Docker and supported Go, attach raw evidence. Never commit `.env` or credentials. Coordinate shared contract changes with architect; submit PR and independent review before merge. Squash only after preserving evidence. Update traceability at integration checkpoint.
