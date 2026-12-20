# Future file specifications

Comment-only Go reservations were moved here with .go.txt suffixes so Go builds
and tests discover only active implementations. INDEX.json maps original planned
paths to preserved specifications. Restore a file into its original package when
implementing its owning task. Moving a specification does not complete its task.

Planned documentation for M7/M9 is consolidated here until those milestones
provide real artifacts and procedures:

- M7 semantic-router artifacts: record model/classifier versions, checksums,
  licenses and calibration provenance. Keep secrets out of artifacts and do not
  make unsupported accuracy claims.
- M9 benchmark workloads and reports: pin workload parameters and versions,
  preserve raw results and reproducibility information, and redact payloads.
  Do not change workloads silently or fabricate benchmark results.
- M9 evaluation datasets, experiments and reports: record dataset provenance,
  usage constraints, disjoint splits, baselines, metrics and experiment IDs.
  Prevent held-out data leakage and do not infer model quality from mock data.

M8 operational runbooks are planned responsibilities, consolidated from five
placeholder files; no executable production procedure is supplied yet:

- Backup/restore: isolated restore drills, durable accounting consistency and
  evidence for any RPO/RTO claim; destructive production steps require approval.
- Failover: exercise actual PostgreSQL/Valkey failures and strict dispatch gates;
  do not assume strong Redis consistency or unverified HA.
- Activation/rollback: verify denied activation and an approved configuration
  path; do not enable production before MVP and applicable M8/feature gates.
- Rollout/drain: remove readiness, drain streams and verify timeout recovery
  without losing durable settlement or assuming upstream cancellation succeeded.
- Secret rotation: exercise provider/database/gateway credential rotation and
  revocation; never print secrets and verify revoked credentials fail.

These are retained specification responsibilities, not evidence of implemented
features, approved datasets or completed acceptance. Requirement status remains
in `TRACEABILITY_MATRIX.json`; detailed file metadata is in `FILE_MANIFEST.json`.
