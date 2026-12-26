# Supporting verification and evidence

## Repository and preservation

Read-only branch-tip lookup and local Git inspection agree on repository `saralbanker/AWIS`:

|Checkpoint|Exact SHA and state|
|---|---|
|Integrated main| `7a42ef803db178c8cdb0d3316f354772650aaff5`. Main integrates the Loop A closure branch. The checkout named `AWIS` is on `loop-a-final-qualification` at `9b370ff`.|
|Experimental composition| `b1c8e84842e93be601cdaae3201a87c338734174` on `universal-workflow-engineering-foundation`. Its merge base with generation is integrated main.|
|Linux generation| `332d0a189df36819d00f9f79978c2782af332e9a` on `multi-file-workflow-generation-foundation`. The only local untracked item in this worktree is the prior `docs/awis-review/`.|
|Independent trial| `trial/linux-productivity-2026-12-24` at generation G, with untracked `trial/`. Frozen hashes and all four workspace brief copies match. Files remain in their original locations.|

The integrated-to-generation diff is empty for engine, storage, core, SDK and workflowhost. The Loop A closure wording in STATE records its pre-merge state. Current Git records the integration. Founder-approved W9 incompleteness and other deferred engine boundaries remain applicable. EDR-015 is a prototype decision. [STATE](../AWIS-generation/docs/05-implementation/STATE.md#loop-a-engineering-closure) · [EDR-015](../AWIS-generation/docs/edr/edr-015-experimental-go-workflow-generation.md)

All six prior investigation documents were read: [README](../awis-review/README.md), [lifecycle](../awis-review/01-lifecycle.md), [register](../awis-review/02-register.md), [architecture](../awis-review/03-architecture.md), [roadmap](../awis-review/04-roadmap.md), and [evidence](../awis-review/05-evidence.md). The new packet lives outside the worktrees. A [file digest list](evidence-preservation.sha256) covers both original trees. A [local preservation archive](trial-preservation.tar.gz) contains the byte-preserved trial directory, including untracked implementations and evidence. The raw model transcripts remain in their original tool storage. Reported aggregate counters were recomputed from planner response fields. Transcript contents were not copied. No review commit or ref update was made.

## Implementation and tests

These source keys retain the earlier [locator index](../awis-review/05-evidence.md) for traceability.

|Key|Source and finding|
|---|---|
|G1, G2, G3|EDR-015, [spec parser](../AWIS-generation/internal/workflowgen/spec.go), [renderer](../AWIS-generation/internal/workflowgen/generate.go), [host template](../AWIS-generation/internal/workflowgen/templates/host_gen.go.tmpl) and [smoke test template](../AWIS-generation/internal/workflowgen/templates/compile_gen_test.go.tmpl). Current G generates typed Go, fixed one attempt and 2s. Render hash/profile metadata are separate from effects and independent acceptance. Render uses placeholder handlers to validate shapes. The smoke fixture embeds the adapter interface.|
|A, W|[Authoring package](../AWIS-generation/internal/authoring/package.go), [compiler composition](../AWIS-generation/internal/authoring/compose.go) and [rooted publication](../AWIS-generation/internal/authoring/workspace/workspace_unix.go). Compiler owns tree/ancestor field validity. WorkflowSHA256 is emitted workflow YAML. Workspace bounds and no-replace staging remain a separate write gate.|
|H, I|[Native host](../AWIS-generation/workflowhost/host.go), [SQLite registry](../AWIS-generation/internal/storage/sqlite.go), [database open](../AWIS-generation/internal/storage/db.go), [exact submit](../AWIS-generation/internal/engine/submit.go) and [tick scans](../AWIS-generation/internal/engine/tick.go). SQLite is keyed by ID/version and duplicates intentionally fail under TDS-02. Namespace is checked by exact submit, and host handler keys have their own collision domain. Tick scans all relevant DB work and may drive versions outside an admission allowlist. The separate daemon duplicate path in [start.go](../AWIS-generation/cmd/awis/start.go) is outside the proposed native fixture profile.|
|M, F, Q|[`awis-gen`](../AWIS-generation/cmd/awis-gen/main.go), [fixture authoring MCP](../AWIS-generation/internal/authormcp/tools.go), [stdio limits](../AWIS-generation/internal/authormcp/stdio.go), [execution properties](../AWIS-generation/docs/08-engine-hardening/execution-properties.md), [nine-lane lab](../AWIS-generation/examples/authoring/qualify.sh) and [Linux qualification](../AWIS-generation/examples/generation/evidence/linux-qualification.md). Current CLI/MCP authority and profile remain distinct.|
|U1, U2|[Experimental architecture](../AWIS-universal/docs/05-implementation/universal-workflow-foundation.md) and [value pilot](../AWIS-universal/docs/05-implementation/universal-workflow-value-pilot.md). Exact selection, semantic mismatch and scoped query evidence are ideas. The controlled pilot found no reliable recurring advantage.|
|T1–T6, C|[Trial tree](../AWIS-productivity-trial/trial), [setup](../AWIS-productivity-trial/trial/shared/setup-receipt.md), [metrics](../AWIS-productivity-trial/trial/evidence/metrics.md), [shared suite log](../AWIS-productivity-trial/trial/evidence/independent-verification.log), [negative controls](../AWIS-productivity-trial/trial/evidence/awis-gen-negative-controls.log) and [raw record locator](../awis-review/05-evidence.md#trial-index). C is the original trial coordinator. Shared tests included reopen and version cases; worker SIGKILL was covered by workspace tests. The prior report documents later amendments to the W1 oracle and selected hash gaps. Agent times are session totals.|

### Replays and limits

Fresh replay used Linux x86_64, Go 1.26.5, the pinned G source, cached Go modules and `GOWORK=off`. All nine authoring lab lanes passed from an archive with `-buildvcs=false`. The verifier repeated the lab independently. Race-enabled workflowgen, authoring/workspace, MCP, workflowhost and SDK tests passed all six packages. The Linux generation lifecycle passed in a separate local clone at G, including the expected `input.Reference undefined` control and restored compatible calibration revision.

The four trial workspace race suites and four shared acceptance suites passed in disposable copies. The workspace tests exercised their original process-crash cases. For the independent suites, only the target import path changed in the copied test files. Module replacement in each scratch workspace targeted the G archive. A fresh binary passed all seven CLI controls. Both versions of both generated workflows matched fresh output byte-for-byte by recursive directory comparison. This replay confirms the original test results while leaving the separately reproduced safety defects visible. [Linux lifecycle command](../AWIS-generation/examples/generation/qualify-linux.sh) · [Original Linux record](../linux-lifecycle-332d0a1.log) · [Original trial replay history](../awis-review/05-evidence.md#review-replay--r)

|Replay|Setup and result|
|---|---|
|R1 invoice overflow|In each W2 scratch application use persistent v1 and v2 with discount zero, distinct invoice IDs, EUR, `V-100`, `CC-ENG`, scenario `ok`, a `qty=1` line at `100000000000000000` cents. The positive exact result `132000000000000000` requires review. Both arms posted `-52467440737095515` in each version. On each run after v1 budget increased to `52467440737195515`, with one journal and zero reviews; after v2 it was `104934881474291030`, two journals and zero reviews. This is shared app arithmetic and oracle failure, with no engine-semantic regression established.|
|R2/R2b reopen|In scratch W1 generated triage compile and seed v1 in fresh temporary DBs. Use identical, different-namespace and same-identity reversed `assess-sla` condition variants. Reopen with original consumer. The namespace variant opened and exact submit refused. The same-key variant completed `queued:TKT-1000:oncall-sec:15m:2026-12-01T00:15:00Z`. The identical control completed `escalated:TKT-1000:sec-1:oncall-sec:15m:2026-12-01T00:15:00Z`. Storage retained its immutable definition, and the engine used it.|
|R3 metadata-only|Rebuild the generator at G. Render copied invoice v1 JSON into two sibling directories, changing only the first `pure` to `extension`. Only README and qualification JSON changed. Both workflow digests were `11774dde2d4824482c7edf5fb76d346742e08e01ace06d72123eb8c98305669e`. The manifest captures the changed metadata and README hash. The hazard is claiming complete qualification from the compiled workflow hash alone.|
|R4 missing output parent|Run generator with valid JSON and a missing output parent in a scratch root. It returned `awis-gen: no such file or directory`. No profile or filesystem write authority change is needed to improve context.|

**Trial totals.** H→G handwritten Go 2,678→1,705, or −36.3%. Including specs 2,678→2,209, or −17.5%. Repo reads 51→35, or −31.4%, and workspace reads 4→15. Total explicit reads 55→50. Aggregate agent seconds 530→524 (−1.1%) and planner steps 58→69 (+19.0%). Uncached input plus output 396,154→440,749 (+11.3%). Cache reads 4,197,191→3,765,069. Coordinator consumed a further 180,944 input, 2,393,856 cache reads and 76,349 output. Raw records verify turn and usage totals independently of the zero-valued `model_turns` in a derived record. No provider bill/cache-write breakdown, serving attestation, independent human-review accounting, scored unseen change, or production-like adoption evidence was located. Both changes were visible before v1. One atypical cache observation and trial design constrain causal inference. [Prior trial accounting](../awis-review/01-lifecycle.md)

## Execution compatibility

Use the existing lab as the shared regression floor. Linux generation qualification is scoped to local intact SQLite, one dispatcher and exact trusted bindings, with eventual ticks and available storage. A separate app/runtime scope needs evidence. The phase map below defines expected new profile evidence or a deliberate refusal.

|Property|Preserve and verify at the relevant gate|
|---|---|
|EC-01|S/P/B compare raw event prefix and increasing order at witnessed restart; preserve sequence gaps and terminal immutability.|
|EC-02|S/P verify recovered projections with required auxiliary facts; preserve quiescent rebuild tests. Offline rebuild resets cancellation intent and is no host recovery shortcut.|
|EC-03|S/P verify claim-before-dispatch outcomes via recorded starts and independent receipts. Preserve claim-only and stranded-start controls.|
|EC-04|P/B preserve original failure and terminal arbitration; keep cancellation-versus-failure schedules and owed compensation tail in lab.|
|EC-05|C/B refuse joins and verify both selected branches and no sibling execution; preserve gather/parked ordering and stalemate tests in lab.|
|EC-06|C/B show fixed single attempt and refuse unsupported retries. Keep runtime cap, timing and restart controls.|
|EC-07|C/B refuse generated error routes and preserve failure outcome. Keep seeded route matrix and EDR-012 limits.|
|EC-08|C/B refuse generated waits. Preserve B3 transaction and signal/timeout settlement controls in existing lab.|
|EC-09|S/P honor committed results, inspect exact fresh-attempt/restart behavior where relevant. Preserve wrong-attempt, expiry and usage tests in lab.|
|EC-10|P/B add no generator recovery retry; preserve one durable reservation and stop evidence across restart.|
|EC-11|S/B test explicit app failure invariants and receipts; retain engine undo eligibility, ordering and exhaustion tests. Keep LA-R9 deferred.|
|EC-12|S/P/B require independent business effect receipts within fixture scope. Refuse destination guarantees or cross-store atomicity absent application proof.|
|EC-13|S/P/B exact identity, startup definition comparison, whole dispatchable scope, version coexistence and executable/config compatibility evidence. No in-flight migration or handler identity shortcut.|
|EC-14|P/B validate driver shutdown/drain and independent progress; preserve cancellation mode, W9 incomplete state, diagnostic and recovery fence.|

## Review roles

The tool accepted `gpt-6.2-sol` at high effort for the principal strategic review covering all six investigation documents, trial evidence and relevant source. A separate delegate independently replayed material findings and the lab with the inherited model setting. The parent session model/effort are host-controlled, and serving identity is not independently attestable. The historical trial label `gemini-helium-high` is recorded telemetry. This review makes no provider performance or billing claim. [Principal review](09-principal-review.md)
