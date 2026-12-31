# Phase 3 Dossier — Concurrent Execution, Overlap & Blocking

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

See [`CONCURRENCY_AND_BLOCKING_ANALYSIS.md`](../CONCURRENCY_AND_BLOCKING_ANALYSIS.md) for overlap spans and root-cause analysis.

| Experiment ID | Kind | Conc | Width | OK | Fail | Peak Ops | Peak/Inst | Wall ms | Tput/s | Tick P50 ms | Lat P50 ms | Notes |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| `P3-INTRA-W1` | `intra_instance_parallel` | 1 | 1 | 1 | 0 | 1 | 1 | 157.7 | 6.3 | 52.37 | 157.7 | 50ms delay per step; defaultMaxParallel=4 caps concurrent dispatch per tick (expect peak=1) |
| `P3-INTRA-W2` | `intra_instance_parallel` | 1 | 2 | 1 | 0 | 2 | 2 | 160.1 | 6.2 | 53.35 | 160.1 | 50ms delay per step; defaultMaxParallel=4 caps concurrent dispatch per tick (expect peak=2) |
| `P3-INTRA-W4` | `intra_instance_parallel` | 1 | 4 | 1 | 0 | 4 | 4 | 160.2 | 6.2 | 53.53 | 160.2 | 50ms delay per step; defaultMaxParallel=4 caps concurrent dispatch per tick (expect peak=4) |
| `P3-INTRA-W8` | `intra_instance_parallel` | 1 | 8 | 1 | 0 | 4 | 4 | 218.2 | 4.6 | 53.39 | 218.2 | 50ms delay per step; defaultMaxParallel=4 caps concurrent dispatch per tick (expect peak=4) |
| `P3-INTER-1` | `inter_instance_scaling_seq4` | 1 | — | 1 | 0 | 1 | 1 | 6.6 | 151.8 | 1.38 | 6.6 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-2` | `inter_instance_scaling_seq4` | 2 | — | 2 | 0 | 1 | 1 | 8.0 | 249.7 | 1.62 | 7.7 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-4` | `inter_instance_scaling_seq4` | 4 | — | 4 | 0 | 1 | 1 | 14.9 | 268.3 | 3.29 | 14.4 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-8` | `inter_instance_scaling_seq4` | 8 | — | 8 | 0 | 1 | 1 | 27.2 | 294.2 | 5.39 | 26.1 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-16` | `inter_instance_scaling_seq4` | 16 | — | 16 | 0 | 1 | 1 | 61.4 | 260.6 | 12.64 | 59.4 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-32` | `inter_instance_scaling_seq4` | 32 | — | 32 | 0 | 1 | 1 | 118.3 | 270.5 | 26.93 | 114.3 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-64` | `inter_instance_scaling_seq4` | 64 | — | 64 | 0 | 1 | 1 | 251.6 | 254.4 | 52.13 | 243.7 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-128` | `inter_instance_scaling_seq4` | 128 | — | 128 | 0 | 1 | 1 | 502.0 | 255.0 | 106.72 | 486.3 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-256` | `inter_instance_scaling_seq4` | 256 | — | 256 | 0 | 1 | 1 | 1010.1 | 253.4 | 211.31 | 976.2 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-512` | `inter_instance_scaling_seq4` | 512 | — | 512 | 0 | 1 | 1 | 2084.2 | 245.7 | 422.01 | 2012.9 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-1024` | `inter_instance_scaling_seq4` | 1024 | — | 1024 | 0 | 1 | 1 | 4273.3 | 239.6 | 863.64 | 4109.3 | 4-step sequential, zero handler delay, single-host Tick() tight loop |
| `P3-INTER-OVERLAP-8` | `inter_instance_overlap` | 8 | — | 8 | 0 | 1 | 1 | 344.8 | 23.2 | 342.30 | 344.8 | 8 instances x 40ms step: proves whether engine overlaps across instances (expect peak=1, wall>=320ms due to serial instance loop) |
| `P3-HOL-BLOCKING` | `head_of_line_blocking` | 6 | — | 6 | 0 | 1 | 1 | 540.0 | 0.0 | 517.15 | 518.2 | isolated fast p50=3.24ms vs mixed-behind-500ms-slow fast p50=518.23ms |
| `P3-CONCURRENT-TICK-8` | `concurrent_tick_callers` | 8 | — | 1 | 0 | 1 | 1 | 155.9 | 0.0 | 0.00 | 154.4 | 8 goroutines call Tick() simultaneously; tickMu serializes them so min caller waits ~150ms and handler executes exactly once |
| `P3-MULTIHOST-SEPARATE-4x16` | `multi_host_separate_db` | 64 | — | 64 | 0 | 4 | 0 | 790.4 | 81.0 | 0.00 | 737.0 | 4 independent workflowhost instances with separate SQLite DBs execute truly concurrently across OS threads |
| `P3-MULTIHOST-SHARED-DB-2` | `multi_host_shared_db_contention` | 20 | — | 1 | 19 | 2 | 1 | 198.0 | 5.1 | 0.00 | 0.0 | UNSUPPORTED topology probe (host doc says 1 worker/DB): 2 hosts on 1 DB; tick_errors=1 total_handler_calls=21 (expected 40) |
