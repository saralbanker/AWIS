# Phase 7 Dossier — Execution Core Capacity Beyond Authoring

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

All workflows constructed as `sdk.WorkflowDefinition` structs and executed through the unmodified `workflowhost` -> SQLite -> `engine.Engine` stack.

| Experiment ID | Category | Size | Pass | Status | Steps | Peak | Ticks | Wall ms | Tick P50 ms | Tick P95 ms | Notes |
|---|---|---:|---|---|---:|---:|---:|---:|---:|---:|---|
| `P7-SEQ-16` | `sequential_beyond_authoring` | 16 | True | `completed` | 16 | 1 | 16 | 16.5 | 0.94 | 1.35 |  |
| `P7-SEQ-32` | `sequential_beyond_authoring` | 32 | True | `completed` | 32 | 1 | 32 | 32.1 | 0.93 | 1.51 |  |
| `P7-SEQ-64` | `sequential_beyond_authoring` | 64 | True | `completed` | 64 | 1 | 64 | 78.7 | 1.02 | 1.58 |  |
| `P7-SEQ-120` | `sequential_beyond_authoring` | 120 | True | `completed` | 120 | 1 | 120 | 173.4 | 1.24 | 1.84 |  |
| `P7-SEQ-256` | `sequential_beyond_authoring` | 256 | True | `completed` | 256 | 1 | 256 | 501.7 | 1.69 | 2.81 |  |
| `P7-SEQ-512` | `sequential_beyond_authoring` | 512 | True | `completed` | 512 | 1 | 512 | 1605.4 | 2.86 | 4.52 |  |
| `P7-SEQ-1024` | `sequential_beyond_authoring` | 1024 | True | `completed` | 1024 | 1 | 1024 | 5461.5 | 4.86 | 8.23 |  |
| `P7-FORK-4-ARMS` | `fork_beyond_authoring` | 4 | True | `completed` | 6 | 4 | 3 | 87.4 | 28.48 | 30.62 | completed all 4 arms + start + join; peak simultaneous=4 (defaultMaxParallel=4) |
| `P7-FORK-5-ARMS` | `fork_beyond_authoring` | 5 | True | `completed` | 7 | 4 | 4 | 115.0 | 28.05 | 30.31 | completed all 5 arms + start + join; peak simultaneous=4 (defaultMaxParallel=4) |
| `P7-FORK-8-ARMS` | `fork_beyond_authoring` | 8 | True | `completed` | 10 | 4 | 4 | 117.7 | 28.81 | 30.31 | completed all 8 arms + start + join; peak simultaneous=4 (defaultMaxParallel=4) |
| `P7-FORK-16-ARMS` | `fork_beyond_authoring` | 16 | True | `completed` | 18 | 4 | 6 | 177.6 | 29.56 | 31.24 | completed all 16 arms + start + join; peak simultaneous=4 (defaultMaxParallel=4) |
| `P7-EXPONENTIAL-RETRY` | `retry_beyond_authoring` | 4 | True | `completed` | 4 | 0 | 0 | 160.5 | 0.00 | 0.00 | expected backoff sum 20+40+80=140ms |
| `P7-WAIT-24H-CONTINUE` | `signal_beyond_authoring` | 24 | True | `completed` | 0 | 0 | 0 | 6.6 | 0.00 | 0.00 | wait_status=waiting final=completed (real 24h timeout expiry NOT waited out) |
| `P7-ALT-MERGE` | `graph_beyond_authoring` | 4 | False | `failed` | 2 | 0 | 0 | 3.2 | 0.00 | 0.00 | confirms all-parent join gate: status=failed executed=2 (merge unreachable when only left runs; dead-end check catches it if stalled) |
| `P7-NESTED-FORK` | `graph_beyond_authoring` | 7 | True | `completed` | 7 | 2 | 0 | 90.0 | 0.00 | 0.00 | execution core runs nested fork cleanly even though authoring rejects it |
| `P7-CYCLE-2` | `invariant_check` | 2 | True | `` | 0 | 0 | 0 | 0.0 | 0.00 | 0.00 | rejected at Submit engine: Submit rejected p7.cycle2@1.0.0: [cycle] a.: step "a" participates in a transition cycle; [cycle] b.: step "b" participates in a transition cycle |
