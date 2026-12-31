# AWIS v1.0.0 — Runtime Capability Atlas (Layer-by-Layer)

- **Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Combined Evidence:** Stage 2 (`2a9423f`) authoring/DSL validation + Stage 3 (`P1`–`P9`) actual execution, stress, and `SIGKILL` recovery.

| Capability | Authoring (`workflowgen` / `authoring`) | Core DSL (`validate`) | Execution Core (`workflowhost` / `engine`) | Stress Qualified (Stage 3) | Recovery Qualified (Stage 3) |
|---|---|---|---|---|---|
| Sequential chains | **1–16 steps** (`spec.go:17`, `compose.go:10`) | 120+ valid (S2 P16) | **1,024+ steps OK** (`P7-SEQ-1024`, 5.46 s) | **1,024 steps** (superlinear tick: 0.94→4.86 ms) | **16× consecutive restart** (`P6-REPEATED-RESTART-16-STEPS`) |
| Parallel fork/join | **2–4 pure linear arms** | 5+ arms valid (S2 P16) | **16+ arms OK** (batched by 4, `P7-FORK-16-ARMS`) | **4 arms** overlap; **16 arms** batched (`peak=4`) | Branch fail blocks join (`P5-PARALLEL-BRANCH-FAILURE`) |
| `MaxParallelSteps` config | Fixed at 4 | N/A | Engine config supports override; **`sdk.Config` & `workflowhost.Open` do NOT expose it** | Verified cap=4 (`P3-INTRA-W8`) | N/A |
| `TickInterval` config | N/A | N/A | Engine & `sdk.Config` expose it (default **100 ms**); `workflowhost.Open` does NOT | Tight-loop `Tick()` measured separately | N/A |
| Nested parallel forks | Rejected | Valid structurally | **Executed cleanly** (`P7-NESTED-FORK`, 7/7 steps) | Single run (90.0 ms, peak=2) | Not separately crash-tested |
| Alternative merge | Rejected | Valid structurally | **Fails cleanly as `stalled`** (SEC-08; all-parent join gate, `P7-ALT-MERGE`) | Unsupported semantics | N/A |
| Cyclic rework loops | Rejected | Rejected (`cycle`) | **Rejected at `Submit`** (`P7-CYCLE-2`) | Enforced invariant | N/A |
| Bounded retries | 1–5 attempts, `pure`, `immediate` | 8+ attempts, `exponential` valid | **Exponential retry OK** (`P7-EXPONENTIAL-RETRY`, 160.5 ms) | Retry ok/exhaust (`P5`) | **Restart around retry OK** (`P6-RESTART-AROUND-RETRY`) |
| Native timeouts | 10 ms–1 m | Arbitrary | Enforced via `ctx` deadline; **does NOT kill uncooperative goroutines** (`P5-NATIVE-TIMEOUT`) | Verified (53 ms settle, bg ran to completion) | N/A |
| Signal waits | 1 s–1 m, `timeout_action: fail` | 24 h, `continue` valid | **24 h wait + `continue` admitted & signaled** (`P7-WAIT-24H-CONTINUE`); real 300 ms expiry tested (`P4`) | **500 parked waits** OK; **100-signal burst** (194 ms) | **`SIGKILL` mid-wait resume OK** (`P6-SIGKILL-MID-WAIT`) |
| Orphan / duplicate signals | N/A | N/A | Duplicate/post-terminal ignored for terminal state; **stay undelivered in `signal_inbox`** | **500 orphans → ~9.6 ms/tick** (~45×) | Verified 1 `SignalReceived`, 1 `WorkflowCompleted` |
| Error routing (`on_error`) | 1 unconditional edge, pure origin | General `on_error` | **Verified** (`P5-ON-ERROR-ROUTE`) | Verified in P1 (`I03`–`I06`) | Verified in Stage 2 (`I03`) |
| Compensation (undo) | Linear chain, simulated, 1 attempt | Per-undo `RetryPolicy` | **Reverse order + skip uncompleted + `compensation_failed`** (`P5`) | Verified in P8 (16,535 mixed) | **`SIGKILL` mid-comp safely refused** (`recovery_stopped`, 0 replays) |
| Version coexistence | Distinct SemVer + handler IDs | Exact version pinning | **Verified** (`SubmitExact`) | Verified | **Restart multi-version pinned** (`P6-RESTART-MULTI-VERSION`) |
| Single-host concurrency | N/A | N/A | Intra-instance parallel; **inter-instance serial (`tickMu`)** | **1,024 queued OK**; HOL blocking proven | 8 concurrent `Tick()` callers serialized safely |
| Multi-host scaling | N/A | N/A | **Separate DBs scale** (`P3-MULTIHOST-SEPARATE-4x16`); **shared DB UNSAFE** (no lock) | 4 hosts × 16 OK (`peak=4`) | Shared DB fails 19/20 (`worker_crash` race) |
| Determinism | Deterministic render | Deterministic | Deterministic EventLog | **P1: 8/8 workflows, 56/56 SHA-256 identical** | N/A |
| Retention / pruning | N/A | N/A | `prune-events` is dry-run only; no cache/inbox DELETE | DB **5.24 KB/inst**, heap **~366 B/inst**, log **3.27 KB/inst** | WAL checkpoints to 0 B on `Close()` |

## Key Architectural Note on Validation Boundaries

`workflowhost.Register()` stores the `sdk.WorkflowDefinition` directly via `storage.RegisterWorkflow()` without running graph validation; structural invariants such as cycles (`P7-CYCLE-2`) are enforced at `engine.Submit()`.
