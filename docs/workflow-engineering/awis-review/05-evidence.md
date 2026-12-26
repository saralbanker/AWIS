# Evidence index and reproduction record

[Decision](README.md) · [Lifecycle](01-lifecycle.md) · [Register](02-register.md) · [Architecture](03-architecture.md) · [Trials](04-roadmap.md)

Review date 2026-12-24. **R** means observed in this review. **S** means source or executable test inspection. **Q** means previously qualified under named bounds. **T** means a trial report unless checked against raw records. **D** means deduction. **P** means proposal. Reproduction takes precedence for behavior. Founder decisions govern intended behavior.

## Source map

Paths below use line numbers at the pinned revisions. Local base `/mnt/data/projects/AWIS/`. Git origin `https://github.com/saralbanker/AWIS.git`. R · `git show -s`, ancestry checks, branch status, `git merge-base` and read-only `git ls-remote --heads origin` confirmed the three remote tips at review. No fetch or ref change in the user trees.

|Key|Revision and role|
|---|---|
|L|[main](https://github.com/saralbanker/AWIS/commit/7a42ef803db178c8cdb0d3316f354772650aaff5) `7a42ef803db178c8cdb0d3316f354772650aaff5` integrates Loop A. Local `AWIS/` itself has the closure branch checked out.|
|U|[universal-workflow-engineering-foundation](https://github.com/saralbanker/AWIS/tree/b1c8e84842e93be601cdaae3201a87c338734174) `b1c8e84842e93be601cdaae3201a87c338734174` in `AWIS-universal/`. Merge base with G is L. U is outside G ancestry.|
|P0|[Prototype](https://github.com/saralbanker/AWIS/commit/12da7937abe03f7de43fbb6c03b98021e52e7f4d) `12da7937abe03f7de43fbb6c03b98021e52e7f4d`, direct child of L and parent of G.|
|G|[multi-file-workflow-generation-foundation](https://github.com/saralbanker/AWIS/tree/332d0a189df36819d00f9f79978c2782af332e9a) `332d0a189df36819d00f9f79978c2782af332e9a`. Clean `AWIS-generation/`. Default root below.|
|T|`AWIS-productivity-trial/trial/`, untracked in `trial/linux-productivity-2026-12-24` at G. Outside the Git evidence chain. Both frozen hashes and all four workspace copies match `specs/FROZEN_SHA256.txt`. This checks present bytes, not historical immutability.|

|Key|Source or test locator|What it establishes|
|---|---|---|
|F|[`docs/05-implementation/STATE.md:1138–1148,1218–1229`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/docs/05-implementation/STATE.md#L1138), [`docs/08-engine-hardening/execution-properties.md:3–28`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/docs/08-engine-hardening/execution-properties.md#L3), `execution-correctness.md:18–78,101–105` in that directory|Authority, scope and EC map. Read the historical stranded-start counterexample against integrated repair evidence and the merge. The closure record predates the merge.|
|U1|U [`docs/05-implementation/universal-workflow-foundation.md:10–52,67–147,174–219`](https://github.com/saralbanker/AWIS/blob/b1c8e84842e93be601cdaae3201a87c338734174/docs/05-implementation/universal-workflow-foundation.md#L10), `internal/foundation/contract.go:50–127`, `internal/foundation/compose.go:159`|Experimental port meaning, trusted exact selection, diagnostic and lock ideas.|
|U2|U [`docs/05-implementation/universal-workflow-value-pilot.md:8–65,67–113,124–152`](https://github.com/saralbanker/AWIS/blob/b1c8e84842e93be601cdaae3201a87c338734174/docs/05-implementation/universal-workflow-value-pilot.md#L8), `examples/foundation/pilot_release_test.go`|Q · typed-string semantic negative control, selected drift, receipts and selective discovery. Ten creation stages, no established recurring advantage. No U adoption or rerun.|
|G1|[`docs/edr/edr-015-experimental-go-workflow-generation.md:3–68`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/docs/edr/edr-015-experimental-go-workflow-generation.md#L3), `examples/generation/README.md:24–84`, `examples/generation/evidence/economics.md:3–59`|Prototype status, template rationale, package inventory and scope. Earlier checkout comparator was synchronous with shared adapter. The 385 Go and 228 template lines omit hardening and tests.|
|G2|[`internal/workflowgen/spec.go:17–81,84–173`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/internal/workflowgen/spec.go#L17), `generate.go:35–108,125–155,174–180` in same directory|Limits, decoding, naming, route inference, exact references, dummy handlers, render and manifest.|
|G3|`internal/workflowgen/templates/{contracts_gen.go,bindings_gen.go,host_gen.go,compile_gen_test.go}.tmpl`, especially `Adapter`, `Compile`, `Open` and `Session.Submit`. `internal/workflowgen/acceptance_test.go:22,83,109`|Typed port mapping, nil checks, memory session, smoke test, rejection and publication controls.|
|A|[`internal/authoring/package.go:35,110–228`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/internal/authoring/package.go#L35), `compose.go:65–159,195ff`, `compose_test.go:58,85`, `application.go:12–42`, `components.go:31–57` in same directory|Build versus validate, tree, ancestor inputs, native binding and separate fixture signal component.|
|W|[`internal/authoring/workspace/workspace.go:6–7`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/internal/authoring/workspace/workspace.go#L6), `workspace_unix.go:70–192`, `rename_linux.go:6`, `workspace_test.go`|64 KiB per file, rooted reads, private staging, cancellation and no-replace publication.|
|H|[`workflowhost/host.go:20–104`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/workflowhost/host.go#L20) and `host_test.go:36,77`, `sdk/awis.go:24–25,39–42,75–79`, `sdk/workflow.go:19`, `sdk/registration.go:72–98`|Compile, Open, Register, Submit, execution, read models, Signal and Cancel. SDK aliases. Separate SDK registration path.|
|I|`internal/core/workflow.go:3–38`, [`internal/storage/sqlite.go:50,321–363`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/internal/storage/sqlite.go#L321), `internal/engine/submit.go:35–60`, `internal/engine/engine.go:246ff`|Host delegates to SQLite. Uniqueness and lookup use ID and version. Exact submit additionally verifies namespace.|
|M|[`cmd/awis-gen/main.go:14–31`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/cmd/awis-gen/main.go#L14), `cmd/awis/author.go:36–74,82–161`, `internal/authormcp/tools.go:44–74,103–134`, `stdio.go:19–24,101–142,278ff`, `stdio_test.go:80–162`, `tools_test.go:66,110`|Generator flags and output versus fixture commands, tool permissions, framing, cancellation, blocked reader and concurrency.|
|Q|[`examples/authoring/qualify.sh:10–35`](https://github.com/saralbanker/AWIS/blob/332d0a189df36819d00f9f79978c2782af332e9a/examples/authoring/qualify.sh#L10), `internal/engine/execution_crash_test.go:163,288`, `execution_model_test.go:89`, `failure_route_matrix_test.go:18` in that package, `examples/generation/qualify-linux.sh`, `examples/generation/evidence/{qualification.md:34–53,linux-qualification.md:16–87}`|Nine required lanes, property mapping, consumer builds, fault cuts and incompatible revision control.|

## Trial index

T paths are relative to the untracked directory above. `A1/A2/B2/B1` also abbreviate `w1-handwritten`, `w1-generated`, `w2-handwritten` and `w2-generated` respectively under `workspaces/`.

|Key|Locator and use|
|---|---|
|T1|`shared/setup-receipt.md`, `specs/support-triage.requirements.md:8–86,88–190,192–228` and `specs/invoice-approval.requirements.md:8–85,87–195,197–232`. Frozen rules, exported API, D2/D4, change requests and admission.|
|T2|`evidence/metrics.md` sections 1–6, `transcript-usage.json` per-session totals and `transcript-metrics.json` read lists in `evidence/`. Its `model_turns` field is zero in all four entries. Use raw planner records for steps. `evidence/defect-register.md` sections 1–5 and `evidence/friction-and-improvements.md` sections 1–3 are reported interpretations.|
|T3|`verification/w1_acceptance_test.go:34,258,337,466–509` and `w2_acceptance_test.go:23,219,289ff`. `verification/awis-gen-negative-controls.sh`, `evidence/independent-verification.log` and `evidence/awis-gen-negative-controls.log`. Final shared suite, spelling accommodation, failure and reopen checks.|
|T4|`SESSION_NOTES.md` in A1 lines 8–58, A2 8–80, B2 6–89, B1 7–20 and 47–105. Timing boundaries, errors and workarounds.|
|T5|A1 `triage/logic.go:118–208`, `workflow.go:48–339`, `host.go:160`, `triage_test.go:563,773–775,823`. A2 `specs/triage-v{1,2}.json`, `triage/adapter_v1.go:29–140`, `adapter_v2.go`, `persistent.go:23–58,81–147`, `triage_v1_test.go:485,543`, `triage_v2_test.go:233,295`. Business logic, locks, registration, mixed versions and worker cuts.|
|T6|B2 `invoice/domain.go:223–244,312–386`, `workflow_v1.go`, `workflow_v2.go:104–127ff`, `host.go:124–142,176–201`, `crash_helper_test.go:16,53`, `invoice_test.go:473` and `invoice_v2_test.go:313`. B1 `specs/invoice-v{1,2}.json`, `invoice/types.go:43–52` (global lock map), `invoice/adapter_v1.go:25,42–78,108–206`, `adapter_v2.go:50–115`, `session_v1.go:16–45`, `host.go:25–111,136–174,254ff`, `invoice_v1_test.go:481–484`, `invoice_v2_test.go:267`. Currency math, host assembly and crash cuts.|

**Raw records.** Local `~/.gemini/antigravity-cli/brain/<ID>/.system_generated/logs/transcript.jsonl`. Full variants also exist. Used the short files for consistent line numbering and to avoid double counting. No transcript text or private reasoning is bundled. The [activity table](01-lifecycle.md) locates the records. Count `type == PLANNER_RESPONSE` in file order and sum the three token fields independently. Timestamps are UTC. Tool names, paths and command arguments identify actions.

|Session|ID|Lines|First → last on Dec 24|
|---|---|---:|---|
|A1|`599e7743-7b7c-4811-bfa4-869bae48ca6a`|81|10:03:13 → 10:07:46|
|B1|`52942375-9852-412d-92a8-52a7c4539c40`|95|10:03:13 → 10:07:38|
|A2|`41d260f2-eb61-444d-ab8b-aeb2cacd5c94`|94|10:07:59 → 10:12:18|
|B2|`ed98640c-8480-4508-9419-d8f264e9f899`|90|10:07:59 → 10:12:16|
|C · coordinator|`dccb3bb8-d489-435f-9ee7-47dce4c0845d`|112|10:00:28 → 10:22:32|

All requested evidence categories were located. Records label the trial `gemini-helium-high`. No serving attestation, invoice, cache-write breakdown, independent human review log, per-action token attribution or unseen change trial was found. This review had no control to select Astra 6.3 High or verify the serving model.

## Review replay · R

Linux x86_64, Go 1.26.5. Used `git archive` of G and separate copies of T. For the Linux script used a separate local single-branch clone at G so Git identity was available. Used temporary build cache, supplied offline module cache, `GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` for cached fixture runs. No downloads needed. The first archived CLI build failed obtaining VCS status. Set `GOFLAGS=-buildvcs=false` for subsequent builds. This is a reproducibility setting for the disposable experiment. No recommendation to disable module checks for development.

|Check|Observed result|
|---|---|
|`go test -race -count=1 ./internal/workflowgen ./internal/authoring/... ./internal/authormcp ./workflowhost ./sdk`|Six packages passed.|
|`bash examples/authoring/qualify.sh <temporary-parent>`|All nine statuses 0. CLI workspace, MCP, authoring, engine, execution model, execution crash, strict recovery, recovery acceptance and generation.|
|`bash examples/generation/qualify-linux.sh <temporary-parent>`|Passed at G. Incompatible calibration control produced `input.Reference undefined`. Compatible revision restored.|
|Rebuilt `./cmd/awis-gen`, substituted binary path in a streamed copy of T negative controls|7/7 passed. Fresh sibling generation from all four G-path JSON files matched original directories recursively.|
|Changed only copied module replacements to archived AWIS. `go test -race -count=1 ./...` in each workspace, before adding independent runners|4/4 passed including the workspace-specific subprocess kill tests.|
|Put each corresponding T3 suite in a separate runner package in the copy, substituting only `example.com/trial/target` with the module path. `go test -race -count=1 ./runner`|4/4 passed. A1 3.187 s, A2 3.572 s, B2 3.932 s, B1 3.948 s. These durations measure test execution only.|

The following probes used separate copies. A failure means the extra assertion failed. It does not reverse a pass on an existing test.

**R1 · Invoice arithmetic.** In each W2 v1 implementation call `NewSession(NewStores())` retaining the stores for inspection. Submit a fresh key `one` with `INV-9999`, `V-100`, EUR, CC-ENG, scenario ok and `[{"sku":"A","qty":1,"unit_cents":100000000000000000}]`. Assert one manual review and no journals. The subtotal, 20% tax, 120000000000000000 total and 132000000000000000 USD-equivalent result fit int64. The intermediate product by 110 does not. Both runs completed with `posted:INV-9999:JRN-INV-9999:CC-ENG:-52467440737095515`, budget 52467440737195515, one journal and zero reviews. See T6 `computePolicy` and `evalPolicy`. The [Go integer overflow rules](https://go.dev/ref/spec#Integer_overflow) explain why successful execution can conceal this. Simulated stores only.

**R2 · Silent reopen conflict.** In A2 compile v1 with its own adapter. In a fresh temporary SQLite database use `workflowhost.Open` with those handlers, change only the compiled definition namespace to `other`, register and close. Call A2 `OpenPersistent` with fresh stores. It succeeded. `StartVersion(ctx,"1.0.0",nil)` then returned `engine: no workflow support-triage@1.0.0 in namespace "support-ops"` before evaluating inputs. Registration filtering hid the conflict. Exact submit enforced its guard. This probes the consumer’s startup policy. It does not imply a bypass of exact submission.

**R2b · Same identity, different routing.** Repeat R2 in a separate fresh database. Keep the namespace and swap only the two `Condition` values for transitions from `assess-sla` in the compiled v1 definition **before first registration**. Use the original A2 wrapper and unmodified adapter on reopen. Submit with `StartV1` and call `RunUntilDone`. Use TKT-1000, enterprise, subject “security”, body “outage” and `2026-12-01T00:00:00Z`. Both versions of this experiment completed without error.

|Initial database contents|Observed v1 terminal record|
|---|---|
|Unchanged definition, control|`escalated:TKT-1000:sec-1:oncall-sec:15m:2026-12-01T00:15:00Z`|
|Two conditions exchanged|`queued:TKT-1000:oncall-sec:15m:2026-12-01T00:15:00Z`|

This deliberately seeded mismatch models two builds claiming one identity. It did not alter a registered row. The wrapper let the worker use a definition other than the one the application had just compiled. The engine used the immutable stored graph correctly. T1 ticket F1 requires escalation. Refuse startup before driving pending work or admitting a request when equality is unproved.

**R3 · Effect metadata.** Change only the first `pure` in B1 `specs/invoice-v1.json` to `extension`. Generate a sibling and compare. Only README and qualification JSON differed. Both `workflow_sha256` values were `11774dde2d4824482c7edf5fb76d346742e08e01ace06d72123eb8c98305669e`. This is consistent with G1. It rules out using only the compiled hash for safety review.

**R4 · Diagnostics.** With the valid R3 input, `-out no/such` and missing parent `no` returned `awis-gen: no such file or directory`. W locates the open of the parent after render. Report the relative path and stage while retaining the rooted write policy.

No real destinations, production deployments, other platforms, full CI equivalence or general crash guarantee were tested. No original workspace, product or evidence changes were required.
