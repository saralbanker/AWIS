# Concurrency, Overlap, and Blocking Analysis (AWIS v1.0.0)

- **Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Source Basis:** `internal/engine/tick.go`, `internal/engine/engine.go`, `workflowhost/host.go`, plus raw evidence in [`receipts/phase3_concurrency.json`](receipts/phase3_concurrency.json).

## 1. Intra-Instance vs. Inter-Instance Concurrency Matrix

| Dimension | Mechanism | Controlled Test | Peak Overlap | Wall ms | Verdict |
|---|---|---|---:|---:|---|
| Intra-instance, 1 arm | Single step | `P3-INTRA-W1` (50 ms/step) | **1** | 157.7 | Sequential baseline (`start→a→join`) |
| Intra-instance, 2 arms | Goroutines + `sem(4)` | `P3-INTRA-W2` (50 ms/step) | **2** | 160.1 | **True parallel overlap** |
| Intra-instance, 4 arms | Goroutines + `sem(4)` | `P3-INTRA-W4` (50 ms/step) | **4** | 160.2 | **True parallel overlap (full cap)** |
| Intra-instance, 8 arms | Batched by `sem(4)` | `P3-INTRA-W8` (50 ms/step) | **4** | 218.2 | **Capped at `defaultMaxParallel=4`** (2 batches) |
| Inter-instance, 8 × 40 ms | Serial `for _, inst` | `P3-INTER-OVERLAP-8` | **1** | 344.8 | **Strictly serialized across instances** |
| Inter-instance, 1 slow + 5 fast | Serial `for _, inst` | `P3-HOL-BLOCKING` | **1** | 540.0 | **Head-of-line blocking** (fast P50 = **518.2 ms**) |
| Concurrent `Tick()` callers | `e.tickMu.Lock()` | `P3-CONCURRENT-TICK-8` | **1** | 155.9 | **Serialized cleanly** (handler executed 1×) |
| Multi-host, **separate** DBs | 4 independent hosts | `P3-MULTIHOST-SEPARATE-4x16` | **4** | 790.4 | **True OS-level parallelism** (64/64 OK) |
| Multi-host, **shared** DB | 2 hosts, 1 SQLite DB | `P3-MULTIHOST-SHARED-DB-2` | **2** | 198.0 | **UNSUPPORTED / UNSAFE** (19/20 failed `worker_crash`) |

## 2. Inter-Instance Scaling Curve (4-Step Sequential, Zero Handler Delay)

| Queued Instances | Completed | Failed | Ticks | Wall ms | Throughput (inst/s) | Peak Ops | Tick P50 ms | Instance Lat P50 ms | DB End B |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 1 | 0 | 4 | 6.6 | 151.8 | 1 | 1.38 | 6.6 | 110,592 |
| 2 | 2 | 0 | 4 | 8.0 | 249.7 | 1 | 1.62 | 7.7 | 114,688 |
| 4 | 4 | 0 | 4 | 14.9 | 268.3 | 1 | 3.29 | 14.4 | 122,880 |
| 8 | 8 | 0 | 4 | 27.2 | **294.2** | 1 | 5.39 | 26.1 | 143,360 |
| 16 | 16 | 0 | 4 | 61.4 | 260.6 | 1 | 12.64 | 59.4 | 172,032 |
| 32 | 32 | 0 | 4 | 118.3 | 270.5 | 1 | 26.93 | 114.3 | 237,568 |
| 64 | 64 | 0 | 4 | 251.6 | 254.4 | 1 | 52.13 | 243.7 | 364,544 |
| 128 | 128 | 0 | 4 | 502.0 | 255.0 | 1 | 106.72 | 486.3 | 622,592 |
| 256 | 256 | 0 | 4 | 1,010.1 | 253.4 | 1 | 211.31 | 976.2 | 1,134,592 |
| 512 | 512 | 0 | 4 | 2,084.2 | 245.7 | 1 | 422.01 | 2,012.9 | 2,162,688 |
| 1,024 | 1,024 | 0 | 4 | 4,273.3 | 239.6 | 1 | **863.64** | **4,109.3** | 4,198,400 |

**Key Takeaway:** Throughput plateaus near **240–294 inst/s** immediately at `conc=2..8` because one dispatcher processes one instance at a time (`peak=1`). Both `tick_p50` and `instance_latency_p50` grow linearly (`~0.84 ms/instance/tick`, `~4.0 ms/instance` for 4 steps). Note: under `workflowhost.Run()`'s default `100ms` `TickInterval`, a 4-step workflow adds up to 400 ms of idle polling wait when ticks run faster than 100 ms.

## 3. Execution Overlap Timelines (Raw Spans Summary)

Raw nanosecond spans are recorded under `sample_overlap_spans` in [`receipts/phase3_concurrency.json`](receipts/phase3_concurrency.json). Representative behaviors:
- **`P3-INTRA-W4`:** `start` finishes (~50 ms) → all 4 arms (`a01_01`, `a02_01`, `a03_01`, `a04_01`) start within `< 1 ms` of each other and overlap for ~50 ms → `join` runs (~50 ms). Total: **160.2 ms** (vs ~300 ms if serialized).
- **`P3-INTER-OVERLAP-8`:** All 8 instances run strictly back-to-back in `[0..40], [42..82], [85..125], ... [300..340] ms` with **zero overlap (`peak=1`)**.
- **`P3-HOL-BLOCKING`:** The slow 500 ms instance occupies the entire dispatcher for ~505 ms; the 5 fast 1 ms instances queued behind it do not even start until `t ≈ 508 ms`.

## 4. Waiting-Instance Impact & Signal Contention

| Condition | Idle Tick P50 (ms) | Active 4-Step E2E P50 (ms) | Active P95 (ms, rerun P9) |
|---|---:|---:|---:|
| 0 waiting instances | 0.203 | 4.032 | 10.556 |
| 1 waiting instance | 0.215 | 4.072 | 9.298 |
| 100 waiting instances | 0.139 | 4.086 | 11.085 |
| 500 waiting instances | 0.224 | 4.534 | 12.235 |
| **500 undelivered orphan signals** | **9.585** *(~45×)* | — | — |

Legitimately waiting instances (`status='waiting'`) are excluded from `SCAN_RUNNABLE` and indexed by `idx_wait_timeout`. **Undelivered orphan/post-terminal signals** trigger a full `SCAN signal_inbox` plus a per-signal `ListWaitRecordsByInstance` query on **every tick**.

## 5. Multi-Host Shared SQLite Contention (`P3-MULTIHOST-SHARED-DB-2`)

When two `workflowhost.Host` processes opened the same SQLite DB simultaneously (explicitly violating `workflowhost/host.go:33`), Host B hydrated Host A's live in-flight `StepStarted` rows and fired RC-1 `worker_crash`:
- Result: **1 completed, 19 failed**.
- Exact EventLog sequence on failed instance:
  `1:WorkflowStarted → 2:StepStarted:s0001 → 3:StepCompleted:s0001 → 4:StepFailed:s0001(worker_crash) → 5:WorkflowFailed`.
- **Root cause:** No database/file advisory lock enforces single-worker ownership. Horizontal scaling MUST partition workflows across separate SQLite DB files (as validated in `P3-MULTIHOST-SEPARATE-4x16`).

## 6. Failure Isolation

In `P5-FAILURE-ISOLATION-MIXED-20`, 10 failing and 10 succeeding instances ran inside the same engine: **10 completed, 10 failed, 0 mismatches**. Single-instance failures do not abort sibling instances inside `tick()`.
