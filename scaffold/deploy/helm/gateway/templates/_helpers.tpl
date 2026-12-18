{{/*
FILE SPECIFICATION — L2 STANDARD
Path: deploy/helm/gateway/templates/_helpers.tpl
Milestone: M8
Owner: M8-T01

Purpose / responsibilities:
Define shared naming and label helpers for chart resources.

Boundaries / invariants:
Avoid hidden behavior or inconsistent selectors.

Dependency boundary:
Approved toolchain, runtime configuration and deployment/CI contracts; no bypass of activation or security gates.

Verification expectations:
Render chart and verify stable naming/labels.

Task requirement context: GW-M8-T01-R01
Task prerequisites: M5-T03
References: tasks/M8-PRODUCTION-DEPLOYMENT/M8-T01-DEPLOYMENT/TASK.md, docs/DEPLOYMENT.md, docs/SECURITY_MODEL.md, docs/FAILURE_MODEL.md
Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.
*/}}
