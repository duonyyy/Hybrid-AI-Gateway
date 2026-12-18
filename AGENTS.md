<!--
FILE SPECIFICATION — L2 STANDARD
Path: AGENTS.md
Milestone: CROSS_MILESTONE
Owner: Architect / integration steward (proposed)

Purpose / responsibilities:
Define repository-wide architecture authority and coding-agent workflow.

Boundaries / invariants:
Do not override approved requirements or duplicate conflicting instructions.

Dependency boundary:
Follow the referenced architecture and task authority; no new dependency or scope implied by this annotation.

Verification expectations:
Review precedence, ownership and completion rules.

Task requirement context: See governing documents; no task ID assigned.
Task prerequisites: See task/architecture authority.
References: docs/ARCHITECTURE.md, docs/IMPLEMENTATION_PLAN.md
Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.
-->

# Engineering authority
Read `docs/MASTER_DESIGN.md`, `docs/FOUNDATION_REQUIREMENTS.md`, this file, `COMPLETION_POLICY.md`, applicable ADRs, domain documents, task TASK.md and ACCEPTANCE.md, dependency handoffs and actual source before editing.

Authority: explicit user-approved scope and approved ADRs > preserved master requirements > authoritative domain contracts (see ARCHITECTURE) > task packets > reports. A proposed ADR never overrides an approved requirement. Conflicts block the affected requirement; write a decision request naming impact and alternatives. Never silently change tests or scope.

- One agent owns each task branch/worktree. Edit only owned paths. Cross-cutting changes to composition root, migrations, contracts and traceability require integration-owner coordination. Never overwrite user changes. No concurrent independent shared-contract edits.
- Go feature-first; main only wiring. Feature packages use consumer-owned small interfaces, platform has no feature imports; app is composition root. No global mutable application state or unused interfaces. See CODING_STANDARDS.
- All IO has context/deadline; bound queues, memory, concurrency; errors are checked; explicitly classify unknown external outcomes. Redact secrets, prompts, responses; no cross-tenant reads. Hard constraints before scoring; authorization recheck per attempt. No public inference until M5 and applicable M8 gates pass.
- Before implementation, inventory IDs and inspect tests. Implement real code and runtime wiring, then run applicable format/vet/unit/race/integration/contract/security/failure checks. Keep failures visible; mocks cannot prove infrastructure. Do not create fake success or unimplemented paths masquerading as complete.
- Record command, exit status, environment, raw evidence and source/test mapping in task artifacts. Update matrix only through integration owner. Independently review and merge by dependency order; unresolved blockers remain BLOCKED. See PARALLEL_EXECUTION_PLAN.

## Scaffold-only exception
The user explicitly requested planned empty files for M0–M9 before implementation. They are not acceptance evidence. Do not build or deploy this scaffold as-is. Before implementing a task, replace its reserved empty files with valid implementation or remove unnecessary files after review. Empty Go files and SQL/YAML placeholders belonging to future tasks must be removed or moved outside active build/migration discovery before the first full build. Update the inventory with the integration owner. No placeholder may remain in an active verified runtime. File inventory does not override task ownership.

## L2 file specifications
Read `docs/FILE_SPECIFICATION_STANDARD.md` and the file header or manifest entry before editing. The L2 annotations are proposed implementation guidance, not new requirements or approval. Comment-only files are still inactive placeholders; move/remove future Go, SQL and deployment files from discovery before build. Status and evidence remain in the traceability matrix and task artifacts.
