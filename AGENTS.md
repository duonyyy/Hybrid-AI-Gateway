<!-- L2 metadata: FILE_MANIFEST.json; verification status: TRACEABILITY_MATRIX.json. -->

# Engineering authority
Before editing, read this file, `README.md`, `COMPLETION_POLICY.md`, relevant tracked contracts, actual source, callers and tests. Consult `TRACEABILITY_MATRIX.json` for requirement IDs and recorded status, and `evidence/README.md` with the relevant milestone report for prior verification.

Do not read or depend on `docs/` or `tasks/`. References to those directories in metadata, file headers, reports or other guidance do not make them prerequisites. Do not follow their links indirectly. Missing excluded files are not blockers; identify any requirement or decision that is actually missing from the user-approved scope and tracked contracts.

Authority: explicit user-approved scope, requirements and decisions > tracked API/schema contracts > repository workflow guidance > reports. Proposed decisions and scaffold annotations never override approved requirements. Source and tests establish current behavior, not requirement approval. Conflicts block only the affected change; record the impact and alternatives. Never silently change tests or scope.

- One agent owns each task branch/worktree. Edit only owned paths. Cross-cutting changes to composition root, migrations, contracts and traceability require integration-owner coordination. Never overwrite user changes. No concurrent independent shared-contract edits.
- Go feature-first; main only wiring. Feature packages use consumer-owned small interfaces, platform has no feature imports; app is composition root. No global mutable application state or unused interfaces.
- All IO has context/deadline; bound queues, memory, concurrency; errors are checked; explicitly classify unknown external outcomes. Redact secrets, prompts, responses; no cross-tenant reads. Hard constraints before scoring; authorization recheck per attempt. No public inference until M5 and applicable M8 gates pass.
- Before implementation, inventory IDs and inspect tests. Implement real code and runtime wiring, then run applicable format/vet/unit/race/integration/contract/security/failure checks. Keep failures visible; mocks cannot prove infrastructure. Do not create fake success or unimplemented paths masquerading as complete.
- Record command, exit status, environment, raw evidence and source/test mapping under `evidence/` with a clearly identified scope and run. Keep `evidence/<milestone>/REPORT.md` and the index aligned with verification, including unresolved risk and next steps. Distinguish historical results. Update matrix only through integration owner. Independently review and merge by dependency order; unresolved blockers remain BLOCKED.

## Scaffold-only exception
The user explicitly requested planned empty files for M0–M9 before implementation. They are not acceptance evidence. Do not build or deploy this scaffold as-is. Before implementing a task, replace its reserved empty files with valid implementation or remove unnecessary files after review. Empty Go files and SQL/YAML placeholders belonging to future tasks must be removed or moved outside active build/migration discovery before the first full build. Update the inventory with the integration owner. No placeholder may remain in an active verified runtime. File inventory does not override task ownership.

## L2 file specifications
Read the file header or its `FILE_MANIFEST.json` entry before editing. The L2 annotations are proposed implementation guidance, not new requirements or approval. Do not follow references to excluded directories. Comment-only files are still inactive placeholders; move/remove future Go, SQL and deployment files from discovery before build. Status and evidence remain in `TRACEABILITY_MATRIX.json` and `evidence/`.
