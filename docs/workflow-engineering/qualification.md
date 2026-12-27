# Managed Host Lifecycle qualification

The tested implementation is `ac55223c5a2bc4df3c6f1ffb282b61ddae14e0e9`. The preceding preservation checkpoint is `ce990147e218154dc2edb905dacafd162552a6af`. The [preservation receipt](evidence/repository-preservation.json) and [baseline replay](evidence/baseline-replay.json) identify the preserved original paths and independently defined historical controls.

## Acceptance surface

- The startup suite checks exact definition serialization, schema, row identity and every stored version. It refuses unapproved live or triggerable work, verifies compatibility provenance, detects version retargeting, and checks that refusal leaves retained rows and handler counts unchanged.
- Ownership checks use separate processes. A competing open cannot create a sibling database while the directory lease is held. A native handler that outlives its execution timeout holds the lease through the shutdown drain. The next owner opens only after the prior host closes.
- Guarded registration verifies existing definitions before inserting missing versions. A duplicate insert on the second write rolls back both the first definition and its compatibility record. A restart with a previously installed version checks that version before adding another.
- Admission can close v1 while the dispatcher still finishes its compatible retained work. Both invoice comparators use the same private assembly, with application-selected adapters and stores.
- Four independent process witnesses read SQLite before and after a SIGKILL at a committed pure step. The reopened host recovers the exact version, preserves the complete original event-row prefix, and produces the expected simulated receipts. Claims apply to this cut with an intact database.

## Regression surface

The [local gate receipt](evidence/managed-host-gates.json) records the exact implementation, Go version, suite results, binary identities and recovery observations. The Linux generation lifecycle, all nine qualification lanes, the seven original generator controls, race tests, storage contract, integration tests, documentation checks and zero-AI gate ran within the existing Execution Core scope. The corrected handwritten and generated suites exercise the frozen invoice rules and the additional application policy cases. The historical replay retains the expected negative outcomes.

## Review and custody

See the [independent technical review](evidence/managed-host-independent.md) and the [supported profile](managed-host.md). The raw local evidence contains machine paths, full synthetic receipts and command logs. The compact gate receipt names its custody path and checksum. Obtain the archive from the workspace custodian.
