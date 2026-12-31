# AWIS v1.0.0 — Stage 3: Execution Capacity, Stress, Reliability and Deployment Qualification Report

- **Tested AWIS Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` (`ops/local-mcp-qualification`)
- **Installed Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`
- **Stage 2 Baseline Commit:** `2a9423f69274f5c1c8c350fa98f61eecdbc13782` (`385/385` SHA-256 checksums verified OK)
- **Feature Freeze:** Preserved (`git status` clean; zero production source modifications; zero merges/tags/deploys)
- **Hardware & OS:** Linux 7.3.11-arch1-2 x86_64 · AMD Ryzen 7 7730U (8C/16T) · 15 GiB RAM · NVMe (`/mnt/data`, 55 GiB free) · `go1.26.5` (`modernc.org/sqlite v1.53.0`)
- **Total Experiments Executed:** **95** (Phases 1–9) — **93 passed expected behavior**, **2 expected unsupported**, **0 unexpected runtime failures**, **0 blocked**

---

## 1. Executive Summary

AWIS v1.0.0 passed **all functional, failure, retry, compensation, signal, crash/`SIGKILL` recovery, and determinism checks** tested across **95 structured experiments** and **24,515+ sustained mixed workflow executions** with **zero correctness failures, zero duplicate terminal settlements, zero unsafe undo replays, and zero SQLite corruption**.

However, Stage 3 established **exact architectural operational boundaries** that were invisible in Stage 2's authoring/simulation tests:

1. **Single-host concurrency is strictly intra-instance, NOT inter-instance:** Parallel branches inside one workflow instance genuinely overlap (capped at `defaultMaxParallel = 4`, not configurable via `sdk.Config` or `workflowhost.Open`). Across different instances, `engine.tick()` serializes execution one instance at a time under `tickMu`, causing **head-of-line blocking** (a single 500 ms step delays unrelated 1 ms workflows by **518.2 ms**).
2. **Sustained single-DB history degrades throughput linearly:** Across a 180-second sustained mixed workload (16,535 completed instances, 0 errors), throughput dropped **61%** from **156.28 inst/s** (0–30 s) to **61.05 inst/s** (150–180 s), and tick P50 climbed from **2.19 ms** to **8.08 ms**. SQLite `EXPLAIN QUERY PLAN` confirmed two full table scans on every tick (`SCAN workflow_instances` and `SCAN signal_inbox`).
3. **Unbounded in-memory map retention and unpruned SQLite tables:** Engine maps `e.seq`, `e.ver`, `e.hydrated`, and `e.failed` are never evicted on terminal completion (only reset on error). `HeapAlloc` after `runtime.GC()` grew monotonically from **0.62 MB → 6.26 MB** over 16,535 completed instances (**~366 B/instance**). `step_results_cache` and `signal_inbox` have no background `DELETE`/purge, and default JSON stderr logging wrote **51.55 MB** in 180 s (**~3.27 KB/instance**).
4. **No DB-level single-writer lock:** Documented rule (`workflowhost/host.go:33`: "Run one execution worker per database") is **not enforced**. When two hosts accidentally opened the same SQLite DB, **19/20 live instances failed with `worker_crash` after `StepCompleted` had already committed**.
5. **The Execution Core far exceeds the 16-step / 4-arm authoring cap:** Bypassing authoring via `sdk.WorkflowDefinition`, the unmodified runtime executed **1,024-step sequential chains** (5.46 s, 2,050 events), **16-arm parallel forks** (batched by 4, 177.6 ms), **exponential retries**, **24-hour waits**, and **nested forks** cleanly.

**Recommendation:** **CONDITIONAL GO** to proceed to **Stage 4 real-world application acceptance**, scoped to AWIS v1.0.0's proven single-node operational envelope (see Section 6 and [`REAL_WORLD_ACCEPTANCE_HANDOFF.md`](REAL_WORLD_ACCEPTANCE_HANDOFF.md)). No critical correctness defects were found in supported single-worker usage; the findings above are **documented operational constraints / post-v1.0.0 hardening targets**, **not** v1.0.0 feature-freeze blockers for a bounded single-app deployment.

---

## 2. Campaign Scope & Experiment Summary

| Phase | Focus | Exp. | Result | Key Measurement |
|---|---|---:|---|---|
| [P1](dossiers/P1_reproduction.md) | Stage 2 reproduction (`B06`,`B08`,`I03`,`I04`,`I06`,`I08`,`A01/linear-saga`,`A05/linear-5undo`) | 8 | **8/8 pass** | **56/56** file SHA-256 identical; **22/22** qual cases pass |
| [P2](dossiers/P2_sequential.md) | Sequential capacity (len 2,4,8,12,16; warm n=100, cold n=10) | 10 | **10/10 pass** | **~0.92 ms/step** (1 step/tick); warm P50 1.97→15.02 ms |
| [P3](dossiers/P3_concurrency.md) | Intra/inter concurrency (1–1024), overlap, HOL, Tick callers, multi-host | 20 | **19 pass, 1 expected unsup.** | 1,024/1,024 OK in 4.27 s; peak **294.2 inst/s** (`conc=8`); serial across instances |
| [P4](dossiers/P4_signals.md) | Waiting impact (0/1/100/500), 100-signal burst, edge cases, real timeout, orphan scan | 10 | **10/10 pass** | 500 parked waits: **0.21 ms** tick P50; 500 orphan signals: **8.99 ms** (~42×) |
| [P5](dossiers/P5_failures.md) | Failures, retry, native timeout, cancel, `on_error`, compensation, branch fail, isolation | 12 | **12/12 pass** | Exact attempts/order; uncooperative timeout goroutine finishes in background |
| [P6](dossiers/P6_recovery.md) | Clean restart, **3 real `SIGKILL`**, retry restart, multi-version, 16× restart loop | 7 | **7/7 pass** | 3.27–7.05 ms recovery; 0 duplicate steps; 0 unsafe undo replays; `integrity=ok` |
| [P7](dossiers/P7_core_beyond_authoring.md) | Core beyond authoring (seq 16–1024, fork 4–16, exp retry, 24h wait, nested, alt-merge, cycle) | 16 | **15 pass, 1 expected unsup.** | **1,024 steps OK** (5.46 s); **16-arm fork OK**; alt-merge fails `stalled`; cycle rejected |
| [P8](dossiers/P8_sustained.md) | Sustained mixed workload (60 s + 180 s) | 2 | **2/2 bounded pass** | **7,980** (60 s, 132.9/s) + **16,535** (180 s, 91.8/s), **0 unexpected** |
| [P9](dossiers/P9_anomalies.md) | Anomaly root-cause investigation & Phase 4 rerun | 10 | **10/10 pass** | 502/519 ms spikes were transient IO jitter; 500-orphan slowdown reproduced (**9.59 ms**) |
| **Total** | | **95** | **93 pass · 2 expected unsup. · 0 unexpected · 0 blocked** | |

---

## 3. Direct Answers to All 16 Investigation Questions

1. **How many workflow instances can AWIS execute concurrently?**
   Up to **1,024/1,024** tested in one host (4-step seq, zero delay, 4.27 s, 0 failures), though they are *admitted and queued* concurrently and *executed serially* one instance per loop iteration.
2. **Does one workflow block another workflow?**
   **Yes.** Inside one `workflowhost`, `engine.tick()` iterates `for _, inst := range instances` sequentially under `tickMu` and waits on `wg.Wait()` before moving to the next instance. A 500 ms step delayed unrelated 1 ms workflows by **518.2 ms**.
3. **Does a waiting workflow consume execution capacity or block unrelated workflows?**
   **No (for legitimate waits).** 500 parked waiting instances gave idle tick P50 **0.22 ms** (vs 0.20 ms with 0 waiting) and active 4-step E2E P50 **4.53 ms** (vs 4.03 ms baseline). **Exception:** 500 *undelivered orphan/post-terminal signals* slowed every tick to **8.99–9.59 ms** (~45×).
4. **Does parallel execution inside one instance reduce capacity available to other instances?**
   **Yes, in latency:** because `tick()` waits for all arms dispatched for instance A (up to `defaultMaxParallel=4`) to finish via `wg.Wait()`, instance B waits for instance A's slowest arm in that tick batch.
5. **Does the engine serialize concurrent execution requests unnecessarily?**
   **By design (single-dispatcher contract):** `tickMu` serializes concurrent `Tick()` callers (8 simultaneous callers ran handler exactly once; min caller waited ~154 ms). Horizontal parallelism requires **separate SQLite DBs per host** (`P3-MULTIHOST-SEPARATE-4x16`: 64/64 OK, peak=4 concurrent).
6. **Latency, throughput, memory, CPU, storage characteristics?**
   - **Cold host init (open+migrate):** ~8.7–9.7 ms; **Admission (`Submit`):** ~0.23–0.32 ms; **Execution:** ~0.92 ms/step (tight loop; default `Run()` ticks every 100 ms!).
   - **Peak single-host throughput (4-step seq, zero delay):** **294.2 inst/s** (`conc=8`); **239.6–270.5 inst/s** across `conc=2..1024`.
   - **Sustained mixed throughput:** **156.3 → 61.0 inst/s** over 180 s (16,535 instances).
   - **Memory:** ~15 MB baseline RSS → 35 MB after 16,535 instances; `HeapAlloc` grows ~366 B/completed instance (post-GC).
   - **CPU (180 s run):** 129.8 s user + 39.1 s sys (~0.94 core single-threaded equivalent).
   - **Storage:** **~5.24 KB DB/instance** (82.63 MB for 16,535 mixed instances); WAL bounded at **~4.0 MB** (0 B after `Close()`); stderr JSON log **~3.27 KB/instance** (51.55 MB in 180 s).
   - **Handles:** Goroutines stayed at **2** (1 after `Close()`); open FDs stayed at **14** (11 after `Close()`).
7. **How does execution behave when workload size increases?**
   Sequential authoring envelope (2–16 steps) is strictly linear (~0.92 ms/step). Beyond 16 steps (Phase 7), per-tick cost grows superlinearly (`0.94 ms` at 16 steps → `4.86 ms` at 1,024 steps; 5.46 s total for 1,024 steps).
8. **How does execution behave during sustained activity?**
   **0 correctness errors** across 24,515 combined sustained runs (60 s + 180 s). Throughput degrades monotonically as SQLite history grows because of full table scans on `workflow_instances` and `signal_inbox`; heap grows slowly from retained terminal map keys.
9. **What happens when operations fail, time out, retry, or require compensation?**
   All 12 Phase 5 tests passed: exact failure placement, no unauthorized downstream steps, exact retry attempt counts & exhaustion, `on_error` routing, reverse compensation order, `compensation_failed` halt on undo error, parallel branch failure blocking join, mixed pass/fail isolation. **Caveat:** uncooperative Go handlers ignoring `ctx.Done()` keep running in the background after native timeout settlement.
10. **What happens when the host process terminates unexpectedly (`SIGKILL`)?**
    - Mid-step: settled as `worker_crash` (`failed`) with **0 duplicate re-executions** (3.28 ms).
    - Mid-wait: wait survives `SIGKILL` and resumes cleanly on signal (4.22 ms).
    - Mid-compensation (unknown undo outcome): **safety refusal** emits `recovery_stopped` (`compensation_failed`) with **0 unsafe undo replays** (3.27 ms).
11. **Does persistent state remain correct after restart?**
    **Yes.** All 7 Phase 6 DBs returned `PRAGMA integrity_check = ok`, monotonic EventLog sequences, exact version pinning (`1.0.0` vs `2.0.0`), and exact retry resumption.
12. **Can the Execution Core execute workflows beyond the authoring envelope?**
    **Yes.** Up to **1,024 sequential steps**, **16-arm parallel forks** (batched by 4), **exponential retries**, **24 h waits**, and **nested forks** executed cleanly. Alternative merges fail cleanly as `stalled` (all-parent join gate); cycles are rejected at `Submit`.
13. **Which limitations belong to which layer?**
    See [`RUNTIME_CAPABILITY_ATLAS.md`](RUNTIME_CAPABILITY_ATLAS.md) for the exact layer-by-layer matrix.
14. **Which findings constitute release blockers?**
    **Zero confirmed correctness release blockers** for single-worker, bounded-history v1.0.0 deployments. Two **high-severity operational guardrails** require strict deployment documentation/enforcement: (a) **never run >1 execution worker against the same SQLite DB**, and (b) **manage DB/history growth, orphan signals, and stderr log rotation**.
15. **Which findings are acceptable documented limitations for v1.0.0?**
    Single-instance-at-a-time tick scheduling, `defaultMaxParallel=4` not exposed via `sdk`/`workflowhost`, 16-step/4-arm authoring caps, non-preemptive Go native timeouts, dry-run-only `prune-events`, linear history scan/heap retention for short-to-medium single-node lifetimes (post-v1.0.0 optimization candidates), and all-parent join semantics.
16. **Is AWIS ready to proceed to real-world application acceptance?**
    **Yes — conditionally**, using the acceptance criteria and operational guardrails in [`REAL_WORLD_ACCEPTANCE_HANDOFF.md`](REAL_WORLD_ACCEPTANCE_HANDOFF.md).

---

## 4. Resource & Capacity Profile (Tested Hardware Only)

| Operating Zone | Observed Envelope on Ryzen 7 7730U / NVMe / Single SQLite DB |
|---|---|
| **Comfortable** | `≤ 10,000` retained instances (`< 55 MB` DB), `≤ 16` steps/workflow (authored), `≤ 4` concurrent arms/instance, `≤ 64` queued active instances, **1 worker/DB**, sub-second handlers, log rotation configured. Tick P50 `< 5 ms`; RSS `< 35 MB`. |
| **High-Load** | `10,000–16,535` retained instances (`55–83 MB` DB), `64–1,024` queued active instances, up to 500 parked waiting instances. Throughput **61–108 inst/s**; tick P50 **5–8 ms** (or up to **864 ms** when 1,024 runnable instances queue simultaneously). |
| **Saturation / Degradation** | Long-running slow handlers (HOL blocking), `> 100` undelivered orphan/post-terminal signals (`~9 ms`/tick), `> 256` steps/instance (superlinear per-tick cost: 1.69→4.86 ms/tick), unbounded retained history without archiving/restart, unrotated default stderr logs (~3.27 KB/instance). |
| **Unsafe / Incorrect** | **Two execution workers opening the same SQLite DB** (`P3-MULTIHOST-SHARED-DB-2`: 19/20 live instances poisoned with `worker_crash` after `StepCompleted`). |
| **Unknown (Untested)** | `> 16,535` retained instances, `> 1,024` queued instances, `> 1,024` steps/workflow, real multi-hour/24-hour elapsed-time waits, real external network/DB latency inside adapters, disk-full/ENOSPACE, power-loss fsync interruption, multi-user production traffic. |

---

## 5. Finding Classification & Prioritized Release Assessment

- **Confirmed Defects (Correctness, Single-Worker Contract):** **None observed (0).**
- **Performance / Scalability Findings (Post-v1.0.0 Hardening):**
  1. **[High — Operational]** Missing DB-level single-writer lock (`workflowhost/host.go:33` doc-only) → risk during overlapping deploy rollovers.
  2. **[Medium — Perf]** `SCAN workflow_instances` on every tick (`internal/storage/sqlite.go:705`, `internal/engine/tick.go:164`) — `idx_instances_ns_status` requires `namespace`.
  3. **[Medium — Perf]** `SCAN signal_inbox` on every tick (`internal/storage/signal.go:131`) + per-orphan `ListWaitRecordsByInstance` query (~45× tick slowdown at 500 orphan signals).
  4. **[Medium — Memory]** Retained terminal keys in `e.seq`, `e.ver`, `e.hydrated`, `e.failed` (`internal/engine/engine.go`, `hydrate.go:661`) — ~366 B/completed instance after GC.
  5. **[Low — Storage/Ops]** No background purge for `step_results_cache` / `signal_inbox`; `prune-events` is dry-run only; default JSON stderr logs ~3.27 KB/instance.
  6. **[Low — Ergonomics]** `sdk.Config` does not expose `MaxParallelSteps`; `workflowhost.Open` exposes neither `TickInterval` nor `MaxParallelSteps`; `sdk` does not export `CompensationStep`.
- **Expected Unsupported Boundaries:** Alternative merge (`stalled`), cyclic graphs (rejected at `Submit`), >16-step / >4-arm authoring generation, concurrent multi-worker single-DB sharing.

---

## 6. Founder Decisions Required

1. **Authorize Stage 4 (Real-World Application Acceptance)** under v1.0.0 feature freeze with strict **1-worker-per-SQLite-DB**, log rotation, and bounded-history operational rules.
2. **Select the Stage 4 target application domain** (business rules, real DB/API integration, human-in-the-loop signal step, and acceptance owner).
3. **Track post-v1.0.0 backlog items** (do NOT implement under current freeze): single-writer advisory DB lock, `workflow_instances(status)` and `signal_inbox(delivered_at)` partial indexes, terminal-instance map eviction, cache/signal TTL purge, and exposing `MaxParallelSteps` / `TickInterval` cleanly.

---

## 7. Companion Deliverables

- [`CONCURRENCY_AND_BLOCKING_ANALYSIS.md`](CONCURRENCY_AND_BLOCKING_ANALYSIS.md)
- [`RUNTIME_CAPABILITY_ATLAS.md`](RUNTIME_CAPABILITY_ATLAS.md)
- [`FAILURE_AND_RECOVERY_CATALOGUE.md`](FAILURE_AND_RECOVERY_CATALOGUE.md)
- [`REAL_WORLD_ACCEPTANCE_HANDOFF.md`](REAL_WORLD_ACCEPTANCE_HANDOFF.md)
- [`dossiers/`](dossiers/) (`P1`–`P9`) · [`ledger/`](ledger/) (CSVs, manifest, planning/decision ledger) · [`receipts/`](receipts/) · [`harness/`](harness/) · [`scripts/`](scripts/) · [`SHA256SUMS`](SHA256SUMS)
