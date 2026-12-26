# Evidence and decision limits

## Inputs and provenance

The [ref checks](evidence/provenance) show the local and read-only remote tips for
main, experimental composition and Linux generation. The generation and trial
worktrees point to `332d0a189df36819d00f9f79978c2782af332e9a`. Their pre-existing
untracked folders are the investigation and trial. The merge base of the
experimental and generation tips is integrated Loop A at
`7a42ef803db178c8cdb0d3316f354772650aaff5`. The revision diff for core, engine,
storage, SDK and workflowhost is empty.

This assignment follows the architecture register, architecture and reproduction
index in `AWIS-generation/docs/awis-review/`, plus the target architecture,
generation context, roadmap, first assignment, evidence and principal review
in `awis-unified-architecture/`. Use the original frozen support-triage and
invoice briefs for business rules. The prior checksum inventory covers 94
paths. The archive contains 87 trial files and the original directory
inventory. New snapshots also cover all existing AWIS worktrees, their Git
metadata in the shared repository, and the architecture packet. Comparison
includes relative paths, modes, symlink targets, and SHA-256 of regular file
contents. Transient caches and unrelated sibling runs are outside this scope.

## How to read the controls

| Area | Observation | Scope |
| --- | --- | --- |
| Invoice arithmetic | Go `big.Int` quotient and remainder implement exact nonnegative half-up arithmetic from the frozen brief. Each trial uses a fresh DB and fresh stores. Read persisted step outputs independently through SQL and compare exact values, result, step starts and full application state. Verify identical normal inputs across v1 and zero-discount v2. | Both implementations and versions. Check tax/FX rounding, discount tie, inclusive threshold with ±1, wrong quantity/discount, known large EUR and provisional range vectors. This is an oracle for the tested fixture paths. |
| Startup and dispatch | Seed immutable definitions before opening the application. Read raw SQLite definitions, instances and events before startup, after startup, after admission and after driving. Compare full application state, selected and hidden outcomes. Separately run with handler-entry receipts against the same original bindings. | An opened host is ready in this fixture when its admission and drive surfaces are available. Successful startup may insert a valid missing version. Such maintenance is separate from new execution rows and app effects. |
| Future startup assertion | Test-local read-only preflight compares expected stored definitions and rejects unselected definitions in the exclusively controlled scratch inventory. The runner withholds its open, admission and drive calls upon refusal. | This gate demonstrates the assertion and observation boundary. Public workflowhost exposes the stored instance and events by ID. It lacks definition inventory and full dispatch-scope hooks. The fixture observer uses pinned SQLite tables. |
| Freshness | Render a copied W2 v1 spec and a sibling with one effect label changed. Confirm the compiled digest is equal and only the README and qualification JSON differ. Reuse a successful normal invoice proof against changed subject records. Bind the proof to specific source, generator, render, input, application provider, actual built test binary, suite and verifier code. | A local content-identity check for one case. Drift vectors include a separately built binary and source-only provider and suite revisions. The proof covers one case and establishes no whole-application qualification. |
| Recovery | The parent reads all event rows for the dedicated DB through its own read-only SQLite connection while the original worker is alive and parked after one tick. Confirm exact committed first step, no later starts, full baseline app state and no effect receipts. Confirm SIGKILL and repeat the SQL read before reopening. Compare full persisted event rows as an exact prefix after resuming. | Four workspaces, two versions each. Each recovery opens the same intact database and uses original app bindings behind test wrappers, with both versions available. A separate local file records exact handler counts. The worker reports in-memory application stores. Scope ends at the pure-step cut before application mutation. |
| Completeness | The original generated smoke test passes. An empty embedded adapter opens a generated session and accepts a valid invoice. Its first required method causes a recorded `handler_panic`. The matched real-adapter case posts and verifies full store state. | One generated invoice v1 posting path. The missing implementation stays visible in both the event and acceptance result. |

Application effect receipts identify entries or successful returns at the named
simulated handler boundaries. They are separate from execution events and from
application store snapshots. They support simulation counts. External delivery,
cross-store atomicity, effect-boundary recovery, power loss and multi-dispatcher
operation are outside the tested scope.

The historical triage consumer has no effect-observer injection point. Its
checks use the normal application host and record the app state and execution
history. To witness the effect calls independently the harness makes a separate
instrumented replay with the original adapters. The readiness and guard
assertions identify the stage at which each unsafe input is refused.

## Founder decisions and dependencies

- Confirm exact numeric limits for the fixture and name the application policy
  owner. The known large representable amount requires review under the
  existing rule. The no-mutation range probes distinguish line product,
  subtotal, total and converted cents. The owner still needs to approve any
  narrower amount/rate/discount bounds, the applicable intermediate or final
  range policy and where and how callers receive a refusal.
- Approve the persistent startup comparison rule, lossless definition
  representation, complete dispatch/recovery inventory, exclusive ownership,
  and binding/build/config compatibility evidence before persistent work.
  The direct SQLite observer is valid on fresh, single-owner fixtures. The
  public host cannot supply that full inventory or inject receipts. If a future
  comparison cannot use an approved frozen boundary, stop the affected part
  for founder review.
- For scored work, require checked arithmetic in both experimental invoice
  arms, startup admission and dispatch gating on any scored persistent path,
  and current functional proof for the exact subject. The compile-only control
  requires execution with the actual adapter and independent state assertions.

## Historical regression floor

The original two shared suites ran against both arms. Workspace tests include
their existing subprocess crash fixtures. The nine-lane lab and Linux lifecycle
execute the pinned scripts in a separate clone. Existing generator negatives
and all four original generated inventories are replayed with a rebuilt
generator. The original suites remain baseline evidence. Their passing results
and the new failing business assertions can coexist.

## Evidence classification

`expected` in the JSON matrix is the expected response to each pinned
historical or seeded control. `actual` describes whether the independent
assertion held. A matching red control is reported as `expected-negative`.
It leaves the application claim failed or unqualified. Positive controls
must satisfy their correct application assertions. A mismatch, missing
observation or harness/tool error cannot substitute for detecting the
specific negative. The future acceptance assertions remain visible in the
matrix and test sources. A corrected implementation must use those positive
business assertions, with the historical signatures retained on separate
negative fixtures.

The unrepresentable-total and unrepresentable-FX observations satisfy the
historical negative signatures. They do not settle a broader commercial
invoice amount range. The independently computed exact values and store
observations are available as decimal strings and JSON values in the case
evidence. Consumers should parse JSON numeric values with integer precision.

The local guarded-startup preflight rejects a superset of dispatchable work
in these fixtures because it conservatively checks all stored definitions.
It can refuse dormant unselected definitions as well. Its read-before-open
sequence assumes exclusive test ownership. Production comparison needs
an approved definition representation and evidence that admission and
worker dispatch cannot interleave with the check.

## Observed interfaces

The trial apps expose persistent start, drive and inspect methods. The native
host exposes per-instance reads and durable events. The verifier reads raw
`workflow_definitions`, `workflow_instances` and `execution_events` rows from
the pinned SQLite schema. The internal storage lookup uses ID and version,
and exact submission also checks namespace. The pinned worker first checks
compensation recovery and triggers, then scans running instances by status.
Signal and timeout work are separate tick stages. The reproduced isolation
counterexample is the runnable scan of already-live work. The other scan
classes are code-inspected for startup scope and remain outside this new
dispatch probe.

The numeric range decision also includes whether an exact subtotal outside
signed 64-bit range can be accepted if an approved discount brings the final
amount back into range. The current out-of-range probes use zero discount
and do not decide that case.
