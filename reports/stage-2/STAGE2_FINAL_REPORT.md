# AWIS v1.0.0 — Stage 2 Independent Workflow Creation & Planning Saturation Report

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` (`ops/local-mcp-qualification`)
- **Installed Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`
- **Milestone:** AWIS v1.0.0 (feature freeze preserved; zero repo modifications)
- **Isolation:** Executed in `/mnt/data/projects/AWIS/stage2-campaign/` using private `bundles/` and `jobs/` directories; existing managed `remote-bundles/` and `remote-jobs/` untouched.
- **B01 Baseline:** Retained from ChatGPT (`stage2-b01-document-metadata`, `job-2620250515`) and independently hash-verified.

## A. Executive Summary

Across **30 distinct primary workflow designs** spanning **all 21 candidate business domains** (1 retained baseline + 29 newly designed & executed) and **47 targeted boundary probes**, AWIS v1.0.0 achieved:

- **16/30 primary workflows** accepted on the first attempt, generated, compiled (`contract_passed`), and **simulated-execution qualified (Level 5)** with **0 lines of handwritten application Go code** (42/42 acceptance cases passed).
- **14/30 primary workflows** cleanly rejected as expected unsupported boundaries (zero unexpected failures, zero crashes, zero silent semantic weakening).
- **9/9 supported/decomposed alternatives** independently generated and Level-5 qualified (18/18 cases passed), bringing total distinct qualified bundles to **25**.
- **47/47 supplementary validation probes** matched exact implementation behavior; **3/3 determinism regenerations** produced bit-for-bit identical SHA-256 hashes across all 7 generated files; **3/3 fixed runtime checks** (`workflow`, `concurrency`, `recovery`) passed.

**Core Finding — Length vs. Complexity:**
Within the authoring envelope (`≤16` steps, `≤32` transitions, `≤4` pure linear fork arms, acyclic DAG, `string`/`boolean` ports), **AWIS scales effortlessly**: generating a 16-step, 18-edge, 4×2 parallel DAG (`I08`) takes **19.4 ms** and qualifies in **829 ms** — essentially identical to a 3-step chain (`B02`: 14.4 ms gen, 583 ms qual). **Orchestration complexity**, not step count, is the harder planning barrier inside 16 steps: `A01` (4 ops), `A02` (5 ops), and `A03` (7 ops) all failed authoring due to interacting constraints (branched compensation, cycles, nested forks), whereas `B08` (16 sequential ops) passed effortlessly. Conversely, **hard authoring step caps** (`maxItems = 16`, `maxGraphSteps = 16`) block *even trivial sequential workflows* starting at step 17 (`B09`), **even though the underlying V1 YAML DSL & core validator (`awis workflow validate`) accept 120-step chains, 5-arm forks, exponential retries, and 24-hour `timeout_action: continue` waits**.

## B. Complexity × Length Capability Matrix

| Complexity | Length | Planned | Accepted | Generated | Compiled | Qualified (L5) | Expected Unsup. | Unexpected Fail |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| Basic | Short | 3 | 3 | 3 | 3 | 3 | 0 | 0 |
| Basic | Medium | 3 | 3 | 3 | 3 | 3 | 0 | 0 |
| Basic | Long | 2 | 2 | 2 | 2 | 2 | 0 | 0 |
| Basic | Extreme | 2 | 0 | 0 | 0 | 0 | 2 | 0 |
| Intermediate | Short | 2 | 2 | 2 | 2 | 2 | 0 | 0 |
| Intermediate | Medium | 3 | 3 | 3 | 3 | 3 | 0 | 0 |
| Intermediate | Long | 3 | 3 | 3 | 3 | 3 | 0 | 0 |
| Intermediate | Extreme | 2 | 0 | 0 | 0 | 0 | 2 | 0 |
| Advanced | Short | 2 | 0 | 0 | 0 | 0 | 2 | 0 |
| Advanced | Medium | 2 | 0 | 0 | 0 | 0 | 2 | 0 |
| Advanced | Long | 3 | 0 | 0 | 0 | 0 | 3 | 0 |
| Advanced | Extreme | 3 | 0 | 0 | 0 | 0 | 3 | 0 |

## C. Complete 30-Workflow Campaign Inventory

| ID | Domain | Complexity | Length | Ops (Orig/Gen) | Edges | Spec B | Gen ms | Qual Job | Qual ms | Cases | Go LOC | Level / Status |
|---|---|---|---|---|---:|---:|---:|---|---:|---|---:|---|
| [B01](dossiers/B01.md) | Document processing | Basic | Short | 2/2 | 1 | 390 | 3960.0 | `job-2620250515` | 475 | 2/2 | 309 | L5 Qualified (baseline) |
| [B02](dossiers/B02.md) | Education | Basic | Short | 3/3 | 2 | 932 | 14.4 | `job-950303567` | 583 | 3/3 | 412 | L5 Qualified |
| [B03](dossiers/B03.md) | Subscription management | Basic | Short | 5/5 | 4 | 1252 | 17.7 | `job-2415380051` | 630 | 3/3 | 434 | L5 Qualified |
| [B04](dossiers/B04.md) | Customer onboarding | Basic | Medium | 6/6 | 5 | 1458 | 16.9 | `job-973644374` | 590 | 2/2 | 565 | L5 Qualified |
| [B05](dossiers/B05.md) | Media publication | Basic | Medium | 8/8 | 7 | 1523 | 273.0 | `job-39876852` | 613 | 2/2 | 630 | L5 Qualified |
| [B06](dossiers/B06.md) | Inventory management | Basic | Medium | 10/10 | 9 | 1946 | 18.9 | `job-2781246715` | 759 | 3/3 | 725 | L5 Qualified |
| [B07](dossiers/B07.md) | Environmental monitoring | Basic | Long | 12/12 | 11 | 2321 | 19.4 | `job-2020300510` | 685 | 2/2 | 833 | L5 Qualified |
| [B08](dossiers/B08.md) | Manufacturing | Basic | Long | 16/16 | 15 | 2870 | 17.7 | `job-1169032265` | 949 | 3/3 | 1001 | L5 Qualified |
| [B09](dossiers/B09.md) | Procurement | Basic | Extreme | 17/0 | 16 | 2976 | — | — | — | — | — | L0 Expected Unsup. |
| [B10](dossiers/B10.md) | Healthcare administration | Basic | Extreme | 24/0 | 23 | 3439 | — | — | — | — | — | L0 Expected Unsup. |
| [I01](dossiers/I01.md) | Financial reconciliation | Intermediate | Short | 4/4 | 3 | 1239 | 12.5 | `job-2043554047` | 645 | 4/4 | 461 | L5 Qualified |
| [I02](dossiers/I02.md) | Cybersecurity | Intermediate | Short | 5/5 | 5 | 1317 | 17.4 | `job-3395877216` | 1034 | 3/3 | 485 | L5 Qualified |
| [I03](dossiers/I03.md) | Insurance | Intermediate | Medium | 7/7 | 6 | 1950 | 18.3 | `job-1718961863` | 2664 | 4/4 | 622 | L5 Qualified |
| [I04](dossiers/I04.md) | Software delivery | Intermediate | Medium | 8/8 | 9 | 1956 | 17.2 | `job-2190212902` | 741 | 3/3 | 669 | L5 Qualified |
| [I05](dossiers/I05.md) | Logistics | Intermediate | Medium | 10/10 | 10 | 2172 | 13.1 | `job-2569991248` | 791 | 2/2 | 702 | L5 Qualified |
| [I06](dossiers/I06.md) | Telecommunications | Intermediate | Long | 12/12 | 14 | 2977 | 18.7 | `job-2927040172` | 804 | 2/2 | 836 | L5 Qualified |
| [I07](dossiers/I07.md) | Energy management | Intermediate | Long | 15/15 | 16 | 3150 | 19.9 | `job-2691547701` | 849 | 2/2 | 943 | L5 Qualified |
| [I08](dossiers/I08.md) | Infrastructure maintenance | Intermediate | Long | 16/16 | 18 | 3448 | 19.4 | `job-3234284642` | 829 | 2/2 | 990 | L5 Qualified |
| [I09](dossiers/I09.md) | Disaster response | Intermediate | Extreme | 32/0 | 34 | 6376 | — | — | — | — | — | L0 Expected Unsup. |
| [I10](dossiers/I10.md) | Aerospace operations | Intermediate | Extreme | 50/0 | 53 | 9048 | — | — | — | — | — | L0 Expected Unsup. |
| [A01](dossiers/A01.md) | Procurement | Advanced | Short | 4/0 | 4 | 1104 | — | — | — | — | — | L0 Expected Unsup. |
| [A02](dossiers/A02.md) | Financial reconciliation | Advanced | Short | 5/0 | 5 | 1323 | — | — | — | — | — | L0 Expected Unsup. |
| [A03](dossiers/A03.md) | Cybersecurity | Advanced | Medium | 7/0 | 8 | 1529 | — | — | — | — | — | L0 Expected Unsup. |
| [A04](dossiers/A04.md) | Healthcare administration | Advanced | Medium | 9/0 | 8 | 1443 | — | — | — | — | — | L0 Expected Unsup. |
| [A05](dossiers/A05.md) | Insurance | Advanced | Long | 12/0 | 12 | 2755 | — | — | — | — | — | L0 Expected Unsup. |
| [A06](dossiers/A06.md) | Aerospace operations | Advanced | Long | 14/0 | 18 | 3074 | — | — | — | — | — | L0 Expected Unsup. |
| [A07](dossiers/A07.md) | Energy management | Advanced | Long | 16/0 | 19 | 3638 | — | — | — | — | — | L0 Expected Unsup. |
| [A08](dossiers/A08.md) | Telecommunications | Advanced | Extreme | 64/0 | 68 | 10791 | — | — | — | — | — | L0 Expected Unsup. |
| [A09](dossiers/A09.md) | Software delivery | Advanced | Extreme | 100/0 | 108 | 17060 | — | — | — | — | — | L0 Expected Unsup. |
| [A10](dossiers/A10.md) | Scientific research | Advanced | Extreme | 120/0 | 124 | 22813 | — | — | — | — | — | L0 Expected Unsup. |

## D. Planning Efficiency & Generation Scalability Analysis

### By Complexity (excluding B01 round-trip timing outlier)
| Complexity | Total | Qualified | Unsup. | Spec B (med [min–max]) | Gen ms (med [min–max]) | Qual ms (med [min–max]) | Go LOC (med [min–max]) |
|---|---:|---:|---:|---|---|---|---|
| Basic | 10 | 8 | 2 | 1734.5 [390–3439] | 17.687 [14.379–273.016] | 630 [583–949] | 630 [412–1001] |
| Intermediate | 10 | 8 | 2 | 2574.5 [1239–9048] | 17.85 [12.543–19.904] | 816.5 [645–2664] | 685.5 [461–990] |
| Advanced | 10 | 0 | 10 | 2914.5 [1104–22813] | — | — | — |

### By Length Category (excluding B01 round-trip timing outlier)
| Length | Total | Qualified | Unsup. | Spec B (med [min–max]) | Gen ms (med [min–max]) | Qual ms (med [min–max]) | Go LOC (med [min–max]) |
|---|---:|---:|---:|---|---|---|---|
| Short | 7 | 5 | 2 | 1239 [390–1323] | 15.885 [12.543–17.683] | 637.5 [583–1034] | 447.5 [412–485] |
| Medium | 8 | 6 | 2 | 1737.5 [1443–2172] | 17.774 [13.105–273.016] | 750.0 [590–2664] | 649.5 [565–725] |
| Long | 8 | 5 | 3 | 3025.5 [2321–3638] | 19.384 [17.687–19.904] | 829 [685–949] | 943 [833–1001] |
| Extreme | 7 | 0 | 7 | 9048 [2976–22813] | — | — | — |

### Output Amplification & Scaling (Generated Workflows)
| ID | Ops | Edges | Spec B | Bundle B | Byte Ratio | Go LOC | Go LOC/Op | Gen ms | Qual ms |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| B01 | 2 | 1 | 390 | 15024 | 38.52× | 309 | 154.5 | 3960.0 | 475 |
| B02 | 3 | 2 | 932 | 20813 | 22.33× | 412 | 137.33 | 14.4 | 583 |
| B03 | 5 | 4 | 1252 | 20333 | 16.24× | 434 | 86.8 | 17.7 | 630 |
| B04 | 6 | 5 | 1458 | 27764 | 19.04× | 565 | 94.17 | 16.9 | 590 |
| B05 | 8 | 7 | 1523 | 29967 | 19.68× | 630 | 78.75 | 273.0 | 613 |
| B06 | 10 | 9 | 1946 | 34995 | 17.98× | 725 | 72.5 | 18.9 | 759 |
| B07 | 12 | 11 | 2321 | 40052 | 17.26× | 833 | 69.42 | 19.4 | 685 |
| B08 | 16 | 15 | 2870 | 48322 | 16.84× | 1001 | 62.56 | 17.7 | 949 |
| I01 | 4 | 3 | 1239 | 22549 | 18.2× | 461 | 115.25 | 12.5 | 645 |
| I02 | 5 | 5 | 1317 | 23240 | 17.65× | 485 | 97.0 | 17.4 | 1034 |
| I03 | 7 | 6 | 1950 | 30196 | 15.49× | 622 | 88.86 | 18.3 | 2664 |
| I04 | 8 | 9 | 1956 | 31143 | 15.92× | 669 | 83.62 | 17.2 | 741 |
| I05 | 10 | 10 | 2172 | 33233 | 15.3× | 702 | 70.2 | 13.1 | 791 |
| I06 | 12 | 14 | 2977 | 40003 | 13.44× | 836 | 69.67 | 18.7 | 804 |
| I07 | 15 | 16 | 3150 | 43660 | 13.86× | 943 | 62.87 | 19.9 | 849 |
| I08 | 16 | 18 | 3448 | 45893 | 13.31× | 990 | 61.88 | 19.4 | 829 |

**Observed Scalability Note:** Go source lines scale linearly at roughly **~45–55 lines/step** above the ~260-line fixed host/session boilerplate (e.g. `B02`: 3 ops → 412 LOC, `B08`: 16 ops → 1,001 LOC). Generation time stays flat around **12.5–19.9 ms** (one observed outlier: `B05` at 273.0 ms, likely OS/filesystem scheduling). Qualification wall time is dominated by Go compilation inside the sandbox (~500–850 ms), except `I03` (2,664 ms) which intentionally waited out a 2-second signal timeout test case. Note that even our **120-operation** `A10` specification is only **22,813 bytes** (34.8% of the 64 KiB file limit).

## E. AWIS v1.0.0 Capability Atlas (by Architectural Layer)

| Capability | Authoring / `workflowgen` | Core DSL / `validate` | Execution Core (`engine`) | Qualification (`authormcp`) | Classification |
|---|---|---|---|---|---|
| Sequential chains | **1–16 steps** (`maxItems=16`) | **120+ steps valid** (P16 exit 0) | No hard step cap | ≤12 cases, ≤16 instances | Supported within authoring boundary (16) |
| Parallel fork/join | **2–4 pure linear arms**, 1 all-parent join | **5+ arms valid** (P16 exit 0) | `defaultMaxParallel=4`/tick | Verified `min_parallel: 4` (`I06`, `I08`) | Supported within authoring boundary (4) |
| Nested parallel forks | Rejected (`forkJoin`) | Valid structurally | Not authored via v2 | N/A | Unsupported by authoring layer |
| Alternative merge | Rejected (no matching fork) | Structurally valid (P16 exit 0) | All-parent gate stalls unchosen branch | N/A | Unsupported by authoring & execution semantics |
| Cyclic rework loops | Rejected (`resolveAncestors`) | Rejected (`cycle`, P16 exit 3) | DAG invariant | N/A | Unsupported across all layers |
| Conditional binary routing | Supported (`when: {output, equals}`) | Supported | Supported | Verified (`I01`, `I03`, `I04`, `I06`, `I07`, `I08`) | Verified supported |
| Typed ports | `string`, `boolean` only (≤16/step) | Schema-agnostic JSON | Arbitrary JSON values | 256-byte text cap | Supported within authoring boundary |
| Bounded retries | 1–5 attempts, `pure`, `immediate` only | 8+ attempts, `exponential` valid (P16) | Full `RetryPolicy` | Verified (`I01`, `I02`, `I03`, `I06`) | Supported within authoring boundary |
| Native timeouts | `10ms`–`1m` (Schema 1 fixed `2s`) | Arbitrary duration | No forced goroutine kill | Compile 120s / Exec 75s | Supported within authoring boundary |
| Signal waits & restart | `1s`–`1m`, `timeout_action: fail` | `24h`, `timeout_action: continue` valid (P16) | Full SQLite durability | Verified `restart_at_wait` (`I03`, `I05`) | Supported within authoring boundary |
| Error routing (`on_error`) | 1 unconditional edge, pure origin → dedicated terminal | General `on_error` / `fallback` | Supported | Verified (`I03`, `I04`, `I05`, `I06`) | Supported within authoring boundary |
| Compensation (undo) | Linear chain only, `simulated`, 1 attempt, 30s, no outputs | Plan w/ per-undo `RetryPolicy` | Reverse execution + recovery | Verified (`A01-alt`, `A05-alt`, `compensation_failed`) | Supported within authoring boundary |
| Dynamic fan-out / collections | Unsupported | Unsupported | Unsupported | N/A | Unsupported |
| Sub-workflow composition | Not generated | Manual app orchestration | Separate instances | N/A | Application-owned only |
| Version coexistence | Distinct SemVer + handler IDs | Exact version pinning | Supported (`SubmitExact`) | Verified (`P17`: distinct hashes) | Verified supported |
| Determinism / Repro | Deterministic rendering | Deterministic | Deterministic event log | **3/3 identical SHA-256** (`P13`: `B08`,`I06`,`A01`) | Verified supported |

## F. Supplementary Boundary Probes Summary

- **Validation boundary probes (`P01–P12`, `P18`):** **47/47 matched exact expectation** (steps 15/16/17, edges 33, forks 2/3/4/5, nested fork, alt merge, 2-step & self-loop cycles, port types `integer`/`number`/`array`/`object`, retries 1/5/6 & non-pure, native timeouts 9ms/10ms/1m/61s, wait timeouts 0s/999ms/1s/1m/61s, input/output counts 16/17, compensation rules, JSON strictness/duplicate/null/uppercase/>64KiB/SemVer, reserved `inputs` & Go name collisions).
- **Core DSL layer contrast (`P16`, installed `awis workflow validate`):** 4/5 accepted (`chain_120`, `fork_5_arm`, `alt_merge`, `rich_features`), 1/5 rejected (`cycle_2`, exit 3). Proves 16-step, 4-arm, 1m-timeout, and immediate-retry limits live in `workflowgen`/`internal/authoring`, **not** the core DSL/validator.
- **Qualification suite limits (`P14`):** `cases=13` rejected, `instances=17` rejected, `delay_ms=3001` rejected, `value=257B` rejected, **`instances=16` passed (`job-2053004083`)**.
- **Reproducibility (`P13`):** `B08`, `I06`, and `A01/linear-saga` regenerated into fresh bundles with **0 byte differences across all 7 files each**.
- **Fixed installed checks (`P15`):** `workflow` (`job-2181135894`, 62 ms), `concurrency` (`job-1472510298`, 82 ms), `recovery` (`job-1499375842`, 31 ms) — all passed.

## G. Diagnostic Quality & Failure Findings (Ranked by Impact)

1. **[High] Single-error fail-fast diagnostics in authoring vs. accumulator in core validator:** `workflowgen/spec.go` and `internal/authoring/routes.go` stop at the FIRST error. On multi-constraint workflows (`A01`, `A02`, `A05`, `A07`), secondary violations are masked until peeled back manually — whereas `internal/validate/validate.go` accumulates all issues in one pass.
2. **[Medium] Combined header validation error:** Specs exceeding 16 steps (`B09`, `B10`, `I09`, `I10`, `A08`, `A09`, `A10`) all emit the same generic message (`provide schema_version 1 or 2, workflow and namespace IDs matching ..., and 1–16 steps`) without naming which field failed or the actual step count.
3. **[Medium] Hard 16-step authoring cap with no native sub-workflow composition:** Forces manual decomposition (`B09`: 9+8, `B10`: 12+12) with application-owned handoff and no cross-workflow rollback.
4. **[Medium] Compensation restricted to strictly linear chains:** Real-world sagas with even one branch or `on_error` edge (`A01`, `A05`, `A06`, `I06`) cannot declare `compensate: true` in Schema 2.
5. **[Low] Minor documentation/environment note:** Host `PATH` Go is `go1.26.5` (matches sandbox `/home/virus/.local/go` `go1.26.5`), while `go.mod` specifies `toolchain go1.26.4`.

## H. Application Implementation Gap Summary (Recurring)

AWIS v1.0.0 generates **100% of the typed contracts, adapter interfaces, handler bindings, host/session wiring, compile smoke test, and README** (0 handwritten app Go lines needed for Level-5 simulated qualification). Across all 30 domains, the application still owns:
- Domain algorithms & exact numeric/decimal math (serialized as strings at port boundaries).
- External APIs, databases, object stores (beyond 256-byte qualification values), and message brokers.
- Authentication, authorization (including signal sender auth), and compliance auditing (HIPAA/SOX/GMP).
- Idempotency keys and reconciliation for uncertain external side effects.
- Unsupported orchestration: >16-step cross-package chaining, cycles/rework loops, dynamic fan-out, quorum joins, alternative merges, branched compensation, >1m waits/timeouts, and exponential retry backoff.

## I. Stage 3 Readiness Recommendations (DO NOT EXECUTE YET)

| Role | Recommended Workload | Key Metrics to Stress |
|---|---|---|
| Longest qualified sequential | `B08` (16 ops, 15 edges) | Throughput, SQLite WAL growth, P50/P95 latency, crash recovery mid-chain |
| Highest qualified density & parallel | `I08` (16 ops, 18 edges, 4×2 arms) | Concurrent-tick serialization, worker contention, peak RSS |
| Max fork width + signal + branch | `I06` (12 ops, 14 edges, 4 arms + signal) | Signal burst delivery, `restart_at_wait` under load |
| Failure + retry + restart recovery | `I03` (7 ops, `on_error` + retry + signal) | Fault injection, timeout drain, restart prefix integrity |
| Compensation stress | `A05/linear-5undo` (6 ops, 5 undo steps) | Rollback latency, `compensation_failed` recovery |
| Representative Basic / Inter / Adv | `B06` (10 ops) / `I04` (8 ops) / `A01/linear-saga` (4 ops) | Baseline comparison across complexity tiers |

## J. Founder Handoff

- **Exact Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` (`ops/local-mcp-qualification`)
- **Campaign Status:** **COMPLETE** (all 6 phases, zero repo modifications, isolated workspace)
- **Primary Workflows Investigated:** **30** (B01 retained baseline + 29 newly created & executed)
- **Supplementary Boundary Probes:** **47** validation + **5** qual-limit + **3** determinism + **3** fixed checks + **5** DSL layer contrast + **1** version coexistence + **6** peeled diagnostic checks
- **Primary Qualified (Level 5):** **16/30** (42/42 cases passed)
- **Alternatives Qualified (Level 5):** **9/9** (18/18 cases passed)
- **Total Distinct Qualified Bundles:** **25**
- **Unsupported Primary Designs (Expected):** **14/30**
- **Unexpected Defects:** **0** (runtime/engine); **2 diagnostic UX improvements** noted (fail-fast single-error authoring vs. accumulator; generic step-cap message)
- **Observable Elapsed Time (29 new primaries, excl. B01):** **23.27 s**
- **Tool Calls & Payload (29 new primaries):** **165 calls**, 233,731 req bytes, 267,229 resp bytes (~125,240 token proxy = bytes/4; **actual billed LLM token telemetry unavailable**)
- **Max Verified Length:** **16 ops** (`B08` sequential, `I08` dense 4×2 parallel DAG) — first unsupported: **17 ops** (`B09`, `P01`)
- **Max Verified Orchestration Complexity:** **4-arm multi-step parallel fork + `on_error` + conditional routing + signal wait + SQLite `restart_at_wait` + retry** (`I03`–`I08`), plus **5-step linear reverse compensation & `compensation_failed`** (`A01/linear-saga`, `A05/linear-5undo`)
- **Most Significant Planning Limitation:** Authoring prohibits combining compensation with branching/`on_error`, cycles, nested forks, alternative merges, and dynamic fan-out.
- **Most Significant Generation Limitation:** Hard `maxItems = 16` / `maxGraphSteps = 16` step cap (and 32-edge cap) in `workflowgen`/`internal/authoring`, even though `internal/dsl`/`validate` accept 120+ steps.
- **Recommended Next Decision:** Proceed to founder review of Stage 2 evidence and decide whether to authorize **Stage 3** on the recommended workloads (`B08`, `I08`, `I06`, `I03`, `A05/linear-5undo`), keeping AWIS v1.0.0 frozen until Stage 3 completes.

**Full Local Evidence Package:** `/mnt/data/projects/AWIS/stage2-campaign`
