# Product completion · engineering ledger

Scope fixed at [a8679ea](https://github.com/saralbanker/AWIS/commit/a8679ea).
The target user is a Go developer or an agent working in a trusted local
module. The product path starts at approved JSON, executes real synthetic
business cases, then changes and requalifies a version. AI is optional.
See the [developer guide](README.md) for commands and exact constraints,
and the [machine receipt](evidence/product-qualification.json) for subjects,
exit statuses, skips, artifact hashes and test binaries.

## Custody

Verified local, tracking and remote `workflow-engineering` all pointed to
`9e415e856a603b8765366ea4c44f5fbe307fd153`. Main `299edfb` had the tree
of ancestor `719fa35`. Created `awis-product-completion` in a new sibling
worktree. The saved list of 13 worktrees includes that new tree.
Of the 12 original trees, only AWIS-generation (docs/awis-review) and
AWIS-productivity-trial (trial) had changes. Both sets of untracked
files were preserved. No merge, tag, release, deployment or live MCP work.

Checked all four [preserved archive hashes](preservation.md). Historical
inputs include the [architecture](unified/02-target-architecture.md),
[roadmap](unified/05-roadmap.md), [corrected invoice](evidence/corrected/README.md),
[managed qualification](qualification.md), triage trial, composition pilot
`b1c8e84`, self-describing generation report, deterministic-application-binding.md
and Dec 28 Astra consultation, SHA-256
`d1e17a94ea35b2edff87ac938e1d06401d0e2a188f9baffcde093c5d3cef5eb0`.
Reused their bounded findings. No new external research or paid services.
Raw logs and separate module/build caches are in sibling awis-product-evidence.
Local replay used Linux amd64, Go 1.26.5, golangci-lint 2.12.2 and Python 3.14.

## Contract and assessment

The seven essential items in the initial ledger are **complete and verified**
for the following subjects at `72ed599dc6b0ef68982b1829738e338bfc7db4c0`.
The subsequent documentation and receipt at
`4592d662083910e48ff67bce5b3ab5ddd037254f` left all non-documentation
files unchanged. Restoring the incremental Git bundle over the base and
running all seven gates again on Linux reproduced all 49 file hashes for
seven generated workflow versions, the same test classifications and four
successful recovery cuts. The 19-stage run took 214 seconds. The guide
commands also ran in fresh scratch space.

| Item | Baseline | Executed acceptance |
| --- | --- | --- |
| 1 · engineering journey | Generation and guide | Validate, inspect one step, generate, compare seven files, reject extra, stale or occupied artifacts. `TestEngineeringJourney` and seven historical generator controls. |
| 2 · expressive execution | Schema 1 chains and binary choices | Parcel dispatch, workshop rollback, editorial permissions, direct host and compiler rejection cases. |
| 3 · application integration | Separate example families | Two consumers and two quote versions reuse BaseRate. Independent parcel expectations, held-out editorial implementation, invoice and triage controls. |
| 4 · evolution | Manual revision and comparison | Guarded invoice, triage and calibration changes reproduce v2 JSON values and 21 exact artifacts. Quote versions run together and refuse unknown versions. |
| 5 · qualification | Disjoint smoke checks and labs | Exact inventory, contract and consumer builds, setup control and named application tests. Separate managed, retained compatibility and recovery evidence. |
| 6 · bounded development MCP | Repeated inline Go specs | Existing eight tools, private references, exact step and paged artifact inspection. Original and extended clients used isolated processes. |
| 7 · reproducibility | Historical suites | Full Linux workflow replay, repository gates and executed guide. See receipt for any exclusions. |

## Capability matrix

EC describes existing runtime behavior within the [property register](../08-engine-hardening/execution-properties.md).
Fixture authoring uses built-in intents. Application authoring uses trusted
Go catalogs. Generation lists requirements schemas. Both compile to V1
execution definitions. Schema 2 is an opt-in development profile. Each row
covers the named applications and controls only.

| Capability | EC | Authoring | Generation | Integration, evidence and limit |
| --- | --- | --- | --- | --- |
| Sequence | Ordered activation | Fixture and application | Both | Checkout and parcel quote. Up to 16 steps. |
| Conditional decisions | True routes, EC-05 | Fixture and application | Both | Both values of one local boolean per choice. Multiple choices in editorial. No alternative merges. |
| Typed transfer | Rendered text inputs, recorded values | Fixture and application v1 use string selectors. Application v2 adds boolean | Schema 1 string selectors. Schema 2 typed bool decoding | Dispatch combines booleans and cents. Generated readout checks version, shape and exactly one completed branch. |
| Multiple inputs and outputs | Named fields | Fixture catalog or application contracts | Both | Multiple ports per step, one source per input, ≤16 of each. Checkout, dispatch and editorial. Application validates units. |
| Independent parallel work | Concurrent gather, ordered settlement | Application v2 | Schema 2 | Pure, concurrency-safe linear arms. `TestConcurrentJoinAndTypedResults`. A sibling may run without settlement. |
| Fork and join | All-parent gate | Application v2 | Schema 2 | 2–4 arms with a single common join. `TestStructuredFork` and separate four-arm execution. No nested forks or cycles. |
| Wait and signal | Inbox delivery or timeout, EC-08 | Fixture and application v2 | Schema 2 | Typed payload, 1s–1m wait. Dispatch covers early, missing and cancelled signals. Application controls authority. |
| Retry | Policy, budget and due time, EC-06 | Application v2 restricted | Schema 2 | 1–5 total attempts, immediate retry only for pure returned errors. Dispatch tests retry, panic and deadline. |
| Timeouts | Settlement without native termination | Fixture waits, application native deadlines and v2 waits | Schema 1 2s native. Schema 2 configurable | 10ms–1m native. `TestRetryLimitsAndFailureRouting` and managed drain test. |
| Cancellation | Stop and drain, EC-14 | Host operation | Schema 2 session methods | Plain and compensating requests. Drive again. Wait and reservation tests. No forced native termination. |
| Compensation | Reverse plan, EC-11 | Application v2 | Schema 2 | Workshop simulated receipts only, ordered chain. Seven cases including partial rollback and failed undo. One undo attempt. |
| Failure routing | Error targets and fallback, EC-07 | Application v2 error edge | Schema 2 | One dedicated native terminal for a pure origin. Unavailable outcome can complete. General fallback excluded. |
| Version coexistence | Exact submit and resume, EC-13 | Exact component and workflow references | Both, distinct Go packages | `TestQuoteVersionsShareHost`, retained invoice v1/v2. Keep compatible bindings and globally distinct IDs. |
| Persistence | Local SQLite | Caller opens host | Neither session persists | File-backed Go host tested by calibration. Private Linux managed assembly checks approved retained subjects. |
| Recovery | Scoped replay, claims and reservations, EC-01–14 | Host lifecycle | No generator recovery promise | Strict engine lane and four invoice kill/reopen witnesses at a committed pure step. No arbitrary database migration. |
| Reuse | Resolves exact handlers | Fixture catalog and application bindings | Per-version adapter contracts | One ordinary Go tariff shared across consumers. Application selects meaning. No automatic provider approval. |
| Evolution | Retained definitions remain exact | Compile each version | Both via guarded edit or full diff | Selector, type, execution, undo and route deltas. Keep both definitions. Revalidate changed business policy. |
| Application integration | Trusted native runner | Exact application contracts | Both generate Go interface, bindings and session | `qualify` exercises a named test with setup control. No guarantee for arbitrary providers or external effects. |
| CLI | Existing runtime operations | `awis author` uses fixtures | `awis-gen` covers both | Application-owned executable drives real adapters. Parcel CLI, standalone editorial module and fixture demo. |
| MCP | No direct application authority | Built-in fixtures only for execution | Both render and inspect | Isolated stdio verification. No shell, source browser, application tests or application provider execution. |

The [EC definitions](../08-engine-hardening/execution-correctness.md) and
implementation, SDK, storage, managed host and dependency files have no
changes from the base. The reruns exercise applicable schedules. Historical
qualification retains its own scope, particularly where external effects
can remain uncertain.

## Decisions and checkpoints

All changes are separate from the frozen execution path. Hashes below
identify the introduction of a feature. The receipt covers the integrated
revision, including subsequent corrections.

| Phase and commits | Problem, choice and evidence | Trade-off and reversibility |
| --- | --- | --- |
| 0–3 · `a8679ea`, `eed2218` | Reuse compiler facts in `awis-gen` for validation, obligation selection and exact inventory verification. Removing two methods passed compile smoke and failed application builds. | No source index or planning service. Existing generation invocation stays available. Provider discovery uses the developer's Go tooling. |
| 4 · `85e5063`, `8c537af` | Guard the exact base and validate a self-contained revision. Show positional route, step and propagated type changes even with unchanged selectors. Three families reproduced. | Keep full JSON as the source. Edits replace whole sections. Use a full spec for structural changes. No merge or database migration. |
| 5 · `18a9242`, `2a001de`, `fca3401` | Opt in via schema 2 and compile to V1. Direct probes observed a running sibling without settlement and ordinary work alongside fallback. Restrict arms, joins, error routing and simulated undo. | Users can continue generating schema 1. New structures require application testing. Unsupported profiles fail at authoring instead of changing EC. |
| 3, 6, 9 · `4518e2f`, `d72474a` | Keep domain behavior in Go. Shared tariff, two exact v2 adapter method substitutions, held-out publisher and rollback tests. | Retain small typed wrappers. Defer binding manifests and a universal catalog. Reconsider only with repeatable integration effort and semantic review evidence. |
| 7 · `340ce28`, `fd441cc` | A named test needs fresh execution evidence. Separate compile, build, dependency, setup, coverage, and test status. Independent review reproduced setup-only coverage, duplicate test roots, test-only linkage and valid name rejection. All eight controls passed after correction. | Optional local tool, trusted single-module builds. Test setup runs twice. Conditional setup can still mislead. Host and retained-version checks stay separate. |
| 8 · `5458708`, `b2df724` | Retain eight tools, cache eight submitted Go documents per private process and page exact compiler artifacts. Reject duplicate arguments. Two guarded edits had lost invalid empty fields to JSON omission, now caught before serialization. | Inline compatibility retained. References expire. No app, credential or shell authority. Malformed version suffixes and ambiguous JSON are rejected. |
| 9–10 · `d72474a`, `8c537af`, `72ed599` | One Linux replay and a runnable guide address fresh-user discovery. Failure views expose sequence, attempts, error codes and messages while keeping the full trace optional. | Per-event projections preserve raw logs. Provider messages can contain private data. The first replay preceded the qualification corrections and was repeated. |

## Evidence and effort

- Verified local gates at the receipt subject with `go mod verify`, `bash scripts/docs-lint.sh`,
  `bash scripts/qualify-workflows.sh SCRATCH`, `GOFLAGS=-count=1 make verify`,
  `make contract`, `make integration` and `make pytest`. All exited zero.
  The 19-stage workflow run took 221 seconds and repository verification 189
  seconds on the prepared host. Python suites passed 8, 16 and 17 tests.
  Additional Go JSON runs passed 1,742 root tests/subtests and 1,740
  under race, nine OIP tests in each mode and 40 integration tests/subtests.
  Both root runs skipped five subprocess helpers, one live provider test
  and six opt-in SQLite experiments. Race also skipped two 100K-record
  tests which passed normally. Counts overlap. See the receipt for names.
- Managed Linux replay checked 66 invoice cases and 46 policy cases.
  A compile-only adapter opened and then failed execution as expected.
  Seven stale or missing evidence controls failed and the unchanged control
  passed. Both comparators at each of two versions preserved the complete
  three-event prefix after SIGKILL, then completed with 12 events and one
  of each expected simulated effect. Scope is the pure validation cut only.
- Parcel expectations were authored separately from providers, then executed
  by the principal. All 63 quote and 28 dispatch cases passed. A fresh
  module rebuilt all three packages from requirements, rejected 11 adverse
  controls and passed on restoration. Invoice and triage independent tests
  caught both same-type argument swaps, wrong basis-point units and changed
  VIP minutes, all of which built. First two scratch comparisons were
  excluded for a missing oracle helper and a directory mode error.
- A fresh agent took a plain editorial brief through an eight-step graph
  and 28 accepted cases. Route audit observed 15 validation failures, six
  holds, three direct publications and four waits, split evenly after the
  decision. The principal's separate suite added 27 outcomes and one
  cancelled-client check, defined before inspecting the implementation.
  The agent used seven generator invocations including two help requests,
  seven Go invocations, two gofmt calls and no failed build/test attempts.
  Its first command to verification took 111 seconds with populated caches.
  It consulted the parcel example to find schema 2 syntax. The guide now includes
  that grammar and the standalone consumer. One walkthrough provides no
  controlled productivity or human-review estimate.
- Measured handwritten Go files, including comments and blanks, were 101
  lines for editorial processing, 131 for the three parcel adapters and
  shared operations, 150 for the parcel command, and 71 for reservation.
  Configuration is ordinary go.mod/go.sum plus requirements or a guarded
  revision. No additional module, mapping service or runtime dependency.

### Payload measurements

Verified with tiktoken 0.13.0, `o200k_base`, using ordinary encoding of the
actual UTF-8 bytes. Token counts are proxies. Comparisons used synthetic
known-answer tasks. No claim of automatic context retrieval, billed savings
or universally faster completion follows.

| Subject | Original | Candidate |
| --- | --- | --- |
| Invoice, four isolated stdio calls, full JSON-RPC request / response tokens | 4,534 / 5,394 | 1,315 / 6,142 with per-process reference |
| Invoice, narrower two-call generation and step inspection | Different scope | 1,196 / 1,987 |
| Fresh invoice publication, median of 16 alternating trials per binary | 16.87 ms | 17.435 ms including process startup |
| Invoice guide + contracts / full inspection / one step | 1,704 | 1,599 / 461 |
| Triage guide + contracts / full inspection / one step | 1,690 | 1,591 / 535 |
| Invoice, triage, calibration v2 full input | 974 / 1,015 / 292 | Edits 200 / 248 / 107 if exact base is local |

The four calls were validate, generate and two file inspections, excluding
initialization. Response metadata increased. Combined payload fell from
9,928 to 7,457 tokens in the recorded run. References are random. If the
base must travel too, add 947 / 978 / 290 tokens respectively. All three
combined transfers then exceed the full v2 input. The historical Astra
comparisons and nine reused methods remain historical evidence.

## Readiness and remaining decisions

**Ready for founder release-candidate review on Linux.** The next decision
is whether to adopt this opt-in Go profile and its compatibility boundary.
The [CI run on 4592d66](https://github.com/saralbanker/AWIS/actions/runs/52542718314)
passed on Ubuntu, macOS and documentation lint. Only Linux ran the managed
invoice and generation lifecycle jobs. Earlier macOS jobs on `fca3401`,
`8c537af` and [`72ed599`](https://github.com/saralbanker/AWIS/actions/runs/52540480758)
were cancelled before runner acquisition. GitHub reported capacity
constraints. Ubuntu and documentation passed for each. The separate arm64
cross-build of three executables and eight test binaries covers compilation.

- **Essential gaps** — none outstanding for the Linux profile at the tested
  subject. Founder review precedes any compatibility commitment or merge.
- **High value** — reproduce on a second host, reassess manual integration
  effort on a new consumer, and retain generated and provider evidence for
  each approved application revision.
- **Deferred by engineering decision** — branching compensation,
  alternative joins, broader retries, rich values and general operation
  mapping. Require a recurring use case and an explicit execution contract.
- **Outside the supported product scope** — other application languages,
  production migration, service operations, distributed dispatch, exactly-once
  external effects, live MCP changes and public distribution. No public
  release, tag or deployment was performed.

Work began on 2026-12-29 at 09:03 UTC and resumed on Dec 30 at 09:46 UTC.
Elapsed time includes session gaps on Dec 29 from 09:46 to 14:00 and from
14:41 to the Dec 30 resumption. Some checks finished during the latter gap.
The principal session used GPT-6 Codex. Four bounded agents investigated
runtime behavior, authored parcel expectations, executed the editorial
walkthrough and independently examined qualification. The principal ran
the separately authored parcel cases. Input, cached and uncached
input, output, reasoning tokens, total processed tokens, exact reasoning
configuration, human review effort and actual charges are unavailable.
