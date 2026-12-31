# Failure, Anomaly, and Recovery Catalogue (AWIS v1.0.0)

- **Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`

---

## F-01: Multi-Host Shared SQLite DB Poisons Live Instances with `worker_crash`
- **Classification:** Expected unsupported topology / High operational guardrail (no DB-level lock)
- **Layer:** Host lifecycle / Storage (`workflowhost/host.go:33`, `internal/engine/hydrate.go`)
- **Severity:** **High** (if violated in deployment, e.g., overlapping blue/green deploy!)
- **Reproduction:** `P3-MULTIHOST-SHARED-DB-2` in [`harness/phase3.go`](harness/phase3.go). Open 2 `workflowhost.Host` handles on one SQLite DB and call `Tick()` concurrently across 20 2-step instances.
- **Expected (per doc):** Single worker per DB; multi-worker sharing is unsupported.
- **Observed:** **1 completed, 19 failed.** Failed EventLog contained both `StepCompleted:s0001` (from Host A) and `StepFailed:s0001(worker_crash)` + `WorkflowFailed` (from Host B's hydration RC-1 scan).
- **Release Impact:** **Not a blocker** if deployment enforces strict single-process DB ownership (e.g., `systemd` single-service stop-before-start, or `flock` wrapper).
- **Recommended Future Action (post-v1.0.0):** Add an advisory file/DB lease lock inside `workflowhost.Open()` so a second accidental worker fails fast instead of poisoning live steps.

## F-02: Full Table Scan on `workflow_instances` & `signal_inbox` Every Tick
- **Classification:** Performance / scalability limitation
- **Layer:** Storage / Indexing (`internal/storage/sqlite.go:705`, `internal/storage/signal.go:131`, `internal/engine/tick.go:164`)
- **Severity:** **Medium**
- **Reproduction:** `P8-SUSTAINED-60S` and `P8-SUSTAINED-180S` in [`harness/phase8.go`](harness/phase8.go); run `EXPLAIN QUERY PLAN` on the resulting DB.
- **Expected:** Constant per-tick cost when active/undelivered row count is small.
- **Observed:** `SCAN workflow_instances` (index `(namespace, status)` cannot serve empty-namespace `WHERE status='running'`) and `SCAN signal_inbox` (no index on `delivered_at IS NULL`). Throughput fell from **156.28 → 61.05 inst/s** and tick P50 rose from **2.19 → 8.08 ms** across 16,535 completed instances (82.63 MB DB).
- **Recommended Future Action (post-v1.0.0):** Add partial indexes `idx_instances_running ON workflow_instances(status) WHERE status='running'` and `idx_signals_undelivered ON signal_inbox(received_at, signal_id) WHERE delivered_at IS NULL`.

## F-03: Undelivered Orphan / Post-Terminal Signals Cause ~45× Tick Overhead
- **Classification:** Performance limitation
- **Layer:** Signal subsystem (`internal/signal/scan.go:95`, `internal/engine/signal.go:255`)
- **Severity:** **Medium**
- **Reproduction:** `P4-ORPHAN-SIGNALS-500-TICK-COST` (reproduced in P9). Submit 500 signals to a completed instance and run 30 ticks.
- **Observed:** Idle tick P50 rose from **0.20 ms → 8.99 ms (P4) / 9.59 ms (P9)** (~45×). Every tick loads all undelivered signals and runs a per-signal `ListWaitRecordsByInstance` query. Terminal state correctness was **unaffected** (1 `SignalReceived`, 1 `WorkflowCompleted`).
- **Recommended Future Action (post-v1.0.0):** Reject or archive signals targeting terminal instances, or batch/join `wait_records` inside `ListUndeliveredSignals`.

## F-04: Unbounded Engine In-Memory Map Retention for Completed Instances
- **Classification:** Memory growth / scalability limitation
- **Layer:** Engine (`internal/engine/engine.go:80-95`, `internal/engine/hydrate.go:661-663`)
- **Severity:** **Medium** (long-lived high-volume processes)
- **Reproduction:** `P8-SUSTAINED-180S`. Sample `runtime.MemStats.HeapAlloc` after `runtime.GC()` every 30 s.
- **Observed:** Monotonic growth **0.62 MB → 2.39 → 3.57 → 4.06 → 4.39 → 5.61 → 6.26 MB** across 16,535 completed instances (**~366 B/instance**). `e.seq`, `e.ver`, `e.hydrated`, and `e.failed` are never evicted on terminal completion.
- **Recommended Future Action (post-v1.0.0):** Evict per-instance cache entries from `seq`, `ver`, `hydrated`, and `failed` after terminal projection commits.

## F-05: Unpruned `step_results_cache` / `signal_inbox` & Verbose Default Stderr Logging
- **Classification:** Operational / storage limitation
- **Layer:** Storage / Logging (`internal/storage/sqlite.go`, `internal/engine/engine.go:154`)
- **Severity:** **Low–Medium** (ops)
- **Observed:** Zero `DELETE` paths for `step_results_cache` (33,516 rows at 60 s) or `signal_inbox` (1,596 rows at 60 s). `prune-events` is dry-run only in V1. Default JSON stderr logging wrote **51.55 MB in 180 s** (~3.27 KB/instance).
- **Recommended Future Action (post-v1.0.0):** Periodic TTL cleanup of expired cache rows, configurable logger level/sink on `workflowhost.Open`, and log rotation guidance for v1.0.0 operators.

## F-06: Non-Preemptive Native Timeout (Uncooperative Handlers)
- **Classification:** Documented Go / runtime limitation
- **Layer:** Native runner (`internal/runner/native/`)
- **Severity:** **Low** (application contract)
- **Reproduction:** `P5-NATIVE-TIMEOUT` (50 ms timeout, handler sleeps 200 ms ignoring `ctx.Done()`).
- **Observed:** Step settled as `failed` (timeout) in **53.00 ms**, while the background goroutine kept running until its 200 ms sleep finished (`handler_completed_after_wait=1`).
- **Recommended Future Action:** Applications must honor `ctx.Done()` inside native handlers and maintain idempotency keys / reconciliation for external side effects.

## F-07: Single-Instance Head-of-Line Blocking & Unexposed `MaxParallelSteps`
- **Classification:** Architectural scheduling design (v1.0.0 single-dispatcher)
- **Layer:** Engine / SDK (`internal/engine/tick.go`, `sdk/runtime.go`, `workflowhost/host.go`)
- **Severity:** **Medium** (mixed-latency workloads)
- **Observed:** `P3-HOL-BLOCKING`: 1 × 500 ms step delayed 5 × 1 ms unrelated workflows to **518.2 ms** P50. `sdk.Config` does not expose `MaxParallelSteps`; `workflowhost.Open` exposes neither `TickInterval` nor `MaxParallelSteps`.

## F-08: Verified Correctness & Recovery Contracts (No Defect)
- **Real `SIGKILL` mid-step (`P6-SIGKILL-MID-STEP`):** Settled as `worker_crash`, **0 duplicate executions**, `integrity=ok`.
- **Real `SIGKILL` mid-wait (`P6-SIGKILL-MID-WAIT`):** Wait persisted, signal delivered after restart, `completed`, `integrity=ok`.
- **Real `SIGKILL` mid-compensation (`P6-SIGKILL-MID-COMPENSATION-REFUSAL`):** Correctly **refused** automatic replay (`recovery_stopped`, `compensation_failed`, **0 unsafe undo replays**), `integrity=ok`.
- **Alternative merge (`P7-ALT-MERGE`):** Cleanly failed with `code="stalled"` (SEC-08 dead-end detection) instead of hanging forever.
- **2-step cycle (`P7-CYCLE-2`):** Cleanly rejected at `Submit` (`[cycle]`).
- **Initial P4 active P95 spikes (502 ms / 519 ms):** Re-run in P9 dropped to **10.56 ms / 9.30 ms** — confirmed transient host OS/IO jitter, not a waiting-instance bug.
