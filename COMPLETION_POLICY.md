<!-- L2 metadata: FILE_MANIFEST.json; verification status: TRACEABILITY_MATRIX.json. -->

# Completion policy
States: NOT_STARTED, IN_PROGRESS, IMPLEMENTED_UNVERIFIED, BLOCKED, COMPLETED_VERIFIED.
A task is COMPLETED_VERIFIED only after every mandatory requirement is implemented, wired, migration/contract validated as applicable, tests and failure scenarios actually passed, no blockers remain, traceability and evidence complete. Dependency/tool/environment failures are BLOCKED; untested complete code is IMPLEMENTED_UNVERIFIED. No placeholder, skipped failing test, weakened criterion, fabricated result, benchmark claim or mock-only infrastructure proof.

Milestone reports at evidence/<milestone>/REPORT.md record changes, commands, versions, results, defects, decisions, contracts, ownership, unresolved risk and next steps. Scoped command metadata and exit status are indexed by evidence/README.md. Independent reviewer checks code and runtime, not report counts. Milestone closure requires all constituent tasks plus cross-task integration.
