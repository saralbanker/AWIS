# Phase 4 Dossier — Signal Waiting & Long-Lived Workflows

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

See `P9_anomalies.md` for rerun confirming the initial 502ms/519ms active P95 spikes were transient OS/IO jitter, while the 500-orphan-signal 45× tick slowdown reproduced identically.

| Experiment ID | Pass | Expected | Observed |
|---|---|---|---|
| `P4-WAIT-IMPACT-0` | True | 30/30 active workflows complete cleanly without being blocked by waiting instances | 30/30 completed; idle tick p50=0.274ms p95=0.398ms; active e2e p50=4.134ms p95=502.424ms |
| `P4-WAIT-IMPACT-1` | True | 30/30 active workflows complete cleanly without being blocked by waiting instances | 30/30 completed; idle tick p50=0.197ms p95=0.226ms; active e2e p50=4.188ms p95=519.806ms |
| `P4-WAIT-IMPACT-100` | True | 30/30 active workflows complete cleanly without being blocked by waiting instances | 30/30 completed; idle tick p50=0.130ms p95=0.156ms; active e2e p50=4.066ms p95=13.756ms |
| `P4-WAIT-IMPACT-500` | True | 30/30 active workflows complete cleanly without being blocked by waiting instances | 30/30 completed; idle tick p50=0.213ms p95=0.234ms; active e2e p50=4.377ms p95=24.400ms |
| `P4-SIGNAL-BURST-100` | True | 100 waiting instances absorb burst signals and all 100 complete cleanly | waiting=100/100 completed=100/100 intake=3.22ms settle=271.10ms ticks=2 |
| `P4-DUPLICATE-AND-POST-TERMINAL-SIGNAL` | True | exactly 1 SignalReceived and 1 WorkflowCompleted despite duplicate and post-terminal signals | status=completed sig_err=(<nil>,<nil>) post_err=<nil> sig_received=1 wf_completed=1 after_post=1 events_after=9 |
| `P4-CANCEL-WHILE-WAITING` | True | waiting instance transitions cleanly to cancelled | cancel_err=<nil> status=cancelled |
| `P4-RESTART-WAIT-AND-DELIVER` | True | wait state persists across close/reopen and signal resumes to completed | before=waiting reopened=waiting final=completed recovery_and_complete_ms=6.56 |
| `P4-REAL-TIMEOUT-FAIL-CONTINUE-BOUNDARY` | True | fail->failed, continue->completed, near-timeout signal->completed (real elapsed time) | timeout_fail=failed timeout_continue=completed near_timeout_signal=completed |
| `P4-ORPHAN-SIGNALS-500-TICK-COST` | True | observe whether undelivered orphan/post-terminal signals stay in inbox and add per-tick scan cost | 500 undelivered signals -> tick p50=8.986ms p95=9.815ms max=10.240ms |
