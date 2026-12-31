# Phase 6 Dossier — Persistence, Crash & SIGKILL Restart Recovery

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

Included 3 genuine `syscall.SIGKILL` child-process terminations (`mid-step`, `mid-wait`, `mid-comp`). All SQLite DBs passed `PRAGMA integrity_check = ok`.

| Experiment ID | Pass | Recovery ms | DB Integrity | Expected | Observed |
|---|---|---:|---|---|---|
| `P6-CLEAN-RESTART-BETWEEN-OPS` | True | 4.82 | ok | resumes from s0003 after close/reopen, exactly 4 executions, monotonic events, integrity=ok | mid=running end=completed calls=4 events=10 monotonic=true recovery=4.82ms integrity=ok |
| `P6-SIGKILL-MID-STEP` | True | 3.28 | ok | in-flight StepStarted settled as worker_crash (status=failed), 0 duplicate re-executions, integrity=ok | status=failed worker_crash=true calls_after_restart=0 events=6 recovery=3.28ms integrity=ok |
| `P6-SIGKILL-MID-WAIT` | True | 4.22 | ok | wait survives SIGKILL; signal after restart resumes instance to completed, integrity=ok | reopen=waiting final=completed events=9 recovery=4.22ms integrity=ok |
| `P6-SIGKILL-MID-COMPENSATION-REFUSAL` | True | 3.27 | ok | safety refusal: unknown undo-b outcome emits recovery_stopped (compensation_failed), 0 unsafe undo replays | status=compensation_failed recovery_stopped=true undo_replayed=0 recovery=3.27ms integrity=ok |
| `P6-RESTART-AROUND-RETRY` | True | 6.07 | ok | hydrate reconstructs retry schedule across restart; attempt 2 runs and completes | mid=running end=completed calls=2 attempt2=2 recovery=6.07ms integrity=ok |
| `P6-RESTART-MULTI-VERSION` | True | 7.05 | ok | in-flight v1.0.0 and v2.0.0 stay pinned to their exact definitions and handlers across restart | v1=(1.0.0,1.0.0,completed) v2=(2.0.0,2.0.0,completed) recovery=7.05ms integrity=ok |
| `P6-REPEATED-RESTART-16-STEPS` | True | 103.77 | ok | 16-step workflow completes across 16 consecutive restarts with exactly 16 step executions | status=completed restarts=16 calls=16 total=103.77ms integrity=ok |
