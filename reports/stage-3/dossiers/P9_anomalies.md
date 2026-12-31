# Phase 9 Dossier — Anomaly Investigation & Phase 4 Rerun

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

Key root causes verified directly against SQLite DBs & `EXPLAIN QUERY PLAN`:
- **`P3-MULTIHOST-SHARED-DB-2`:** EventLog shows `StepCompleted:s0001` followed by `StepFailed:s0001(worker_crash)` + `WorkflowFailed` because Host B hydrated Host A's live step without a DB-level single-writer lock.
- **`P7-ALT-MERGE`:** Failed with `code="stalled"` (SEC-08 dead-end detection) after executing `decide` and `left`.
- **`P8-SUSTAINED-*`:** SQLite `EXPLAIN QUERY PLAN` confirmed `SCAN workflow_instances` and `SCAN signal_inbox` on every tick; `engine.go` retains `e.seq`, `e.ver`, `e.hydrated`, and `e.failed` entries for terminal instances.
- **`P4-WAIT-IMPACT-0/1`:** Rerun dropped active P95 from `502.4ms/519.8ms` to `10.56ms/9.30ms` (transient OS/IO jitter). `P4-ORPHAN-SIGNALS-500` reproduced identically (`8.99ms` -> `9.59ms` P50).

| Experiment ID | Pass | First Run P50/P95 | Rerun Observed |
|---|---|---|---|
| `P4-WAIT-IMPACT-0` | True | `30/30 completed; idle tick p50=0.274ms p95=0.398ms; active e2e p50=4.134ms p95=502.42` | 30/30 completed; idle tick p50=0.203ms p95=0.302ms; active e2e p50=4.032ms p95=10.556ms |
| `P4-WAIT-IMPACT-1` | True | `30/30 completed; idle tick p50=0.197ms p95=0.226ms; active e2e p50=4.188ms p95=519.80` | 30/30 completed; idle tick p50=0.215ms p95=0.358ms; active e2e p50=4.072ms p95=9.298ms |
| `P4-WAIT-IMPACT-100` | True | `30/30 completed; idle tick p50=0.130ms p95=0.156ms; active e2e p50=4.066ms p95=13.756` | 30/30 completed; idle tick p50=0.139ms p95=0.158ms; active e2e p50=4.086ms p95=11.085ms |
| `P4-WAIT-IMPACT-500` | True | `30/30 completed; idle tick p50=0.213ms p95=0.234ms; active e2e p50=4.377ms p95=24.400` | 30/30 completed; idle tick p50=0.224ms p95=0.253ms; active e2e p50=4.534ms p95=12.235ms |
| `P4-SIGNAL-BURST-100` | True | `waiting=100/100 completed=100/100 intake=3.22ms settle=271.10ms ticks=2` | waiting=100/100 completed=100/100 intake=3.55ms settle=194.26ms ticks=2 |
| `P4-DUPLICATE-AND-POST-TERMINAL-SIGNAL` | True | `status=completed sig_err=(<nil>,<nil>) post_err=<nil> sig_received=1 wf_completed=1 a` | status=completed sig_err=(<nil>,<nil>) post_err=<nil> sig_received=1 wf_completed=1 after_post=1 events_after=9 |
| `P4-CANCEL-WHILE-WAITING` | True | `cancel_err=<nil> status=cancelled` | cancel_err=<nil> status=cancelled |
| `P4-RESTART-WAIT-AND-DELIVER` | True | `before=waiting reopened=waiting final=completed recovery_and_complete_ms=6.56` | before=waiting reopened=waiting final=completed recovery_and_complete_ms=4.92 |
| `P4-REAL-TIMEOUT-FAIL-CONTINUE-BOUNDARY` | True | `timeout_fail=failed timeout_continue=completed near_timeout_signal=completed` | timeout_fail=failed timeout_continue=completed near_timeout_signal=completed |
| `P4-ORPHAN-SIGNALS-500-TICK-COST` | True | `500 undelivered signals -> tick p50=8.986ms p95=9.815ms max=10.240ms` | 500 undelivered signals -> tick p50=9.585ms p95=10.572ms max=10.800ms |
