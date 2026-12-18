<!--
FILE SPECIFICATION — L2 STANDARD
Path: SECURITY.md
Milestone: CROSS_MILESTONE
Owner: Architect / integration steward (proposed)

Purpose / responsibilities:
Describe responsible security reporting and repository security expectations.

Boundaries / invariants:
Do not disclose secrets or assert unverified security guarantees.

Dependency boundary:
Follow the referenced architecture and task authority; no new dependency or scope implied by this annotation.

Verification expectations:
Review disclosure path and security scope.

Task requirement context: See governing documents; no task ID assigned.
Task prerequisites: See task/architecture authority.
References: docs/ARCHITECTURE.md, docs/IMPLEMENTATION_PLAN.md
Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.
-->

# Security
M0 is development-only, inference disabled. Do not expose management ports or developer DB/cache to public networks. Report vulnerabilities privately to the repository owner (contact not supplied); do not publish credentials or sensitive reproduction data. Rotate any leaked key. See docs/SECURITY_MODEL.md. Production TLS, verified endpoint egress, secret management, tenant isolation and operational gates are mandatory before launch.
