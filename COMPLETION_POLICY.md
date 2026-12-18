<!--
FILE SPECIFICATION — L2 STANDARD
Path: COMPLETION_POLICY.md
Milestone: CROSS_MILESTONE
Owner: Architect / integration steward (proposed)

Purpose / responsibilities:
Define task lifecycle states and evidence gates for verified completion.

Boundaries / invariants:
Never mark missing tests or blockers as success.

Dependency boundary:
Follow the referenced architecture and task authority; no new dependency or scope implied by this annotation.

Verification expectations:
Review status transitions and evidence requirements.

Task requirement context: See governing documents; no task ID assigned.
Task prerequisites: See task/architecture authority.
References: docs/ARCHITECTURE.md, docs/IMPLEMENTATION_PLAN.md
Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.
-->

# Completion policy
States: NOT_STARTED, IN_PROGRESS, IMPLEMENTED_UNVERIFIED, BLOCKED, COMPLETED_VERIFIED.
A task is COMPLETED_VERIFIED only after every mandatory requirement is implemented, wired, migration/contract validated as applicable, tests and failure scenarios actually passed, no blockers remain, traceability and evidence complete. Dependency/tool/environment failures are BLOCKED; untested complete code is IMPLEMENTED_UNVERIFIED. No placeholder, skipped failing test, weakened criterion, fabricated result, benchmark claim or mock-only infrastructure proof. REPORT.md records changes, commands, versions, results, defects and decisions; VERIFICATION.json contains per-ID evidence and exit status; HANDOFF.md records contracts, ownership, unresolved risk and next task. Independent reviewer checks code and runtime, not report counts. Milestone closure requires all constituent tasks plus cross-task integration.
