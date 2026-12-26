# A bounded plan over the existing compiler

[Decision](README.md) · [Register](02-register.md) · [Experiments](04-roadmap.md) · [Source keys](05-evidence.md)

**Proposal for review only.** Start by deriving a report from existing inputs. Test additional declarations only for decisions that change an artifact, block unsafe use, select an implementation or require evidence. If a field cannot do one of these things, leave it in the application requirement. No new executable language or AI dependency is needed for the two observed workflows.

## Component responsibilities and flow

```text
 Application or agent                         Application owner
 brief, graph, cases                          approved profiles, ports, bindings
          |                                                |
          +-----------------------+------------------------+
                                  v
  CLI / MCP views  --->  bounded read-only planning service     [proposed]
                         parse, resolve exact choices, compare baseline
                                  |
               +------------------+----------------------+
               v                                         v
   workflowgen.Render -> workflowhost.Compile    decisions and missing work
   -> authoring.CompileApplication              errors, impacts, evidence needs
               |                                         |
       existing templates ----------------> one derived report, paged views
               |
  explicit write authority + fresh target + rechecked inputs
               v
      workspace.Publish  --->  generated package only
                                       |
       app-owned adapter + dependencies + approved integration entry point
                                       |
                       separate authorized build/test runner
                         |                            |
             build, run local fixtures        independent assertions
                         |                            |
        workflowhost (SDK types) -> engine -> SQLite  |
                         +----------------------------+
                                       v
                   receipt bound to tested subjects -> report
```

Arrows indicate data and control, not unrestricted permissions. The diagram shows a future Go consumer path. Today `awis-gen` calls `Generate` and prints a destination. `awis author` exposes fixture discovery, inspection, create, validate, test and execute. Authoring MCP exposes five fixture tools without execute. Neither fixture catalog supplies arbitrary application handlers (M, A). Keep their authority unchanged. Add an internal library first. All clients, including a possible later UI, would consume the same decisions.

**Keep** the execution engine, frozen event and storage contracts, SDK, exact submit, trusted host catalog, authoring compiler, deterministic templates, rooted no-replace publication and laboratory. **Extend experimentally** the internal generator to expose parse and render results, diagnostic details, a method inventory, and optional bounded host assembly. **New only if justified** are application-selected profiles, a change comparison and an evidence reader. Plan data never enters engine history as a second source of runtime semantics.

## One source for each decision

For the Go profile, the input of record stays the G2 v1 JSON graph. It already specifies workflow identity, namespace, inputs, step identity, effect class, maps, outputs, order and routes. Omitted routes form a chain. The graph compiler owns topology and ancestry validation. The intent it consumes, wrappers, Go contracts and package hashes are **derived**. Never ask an agent to author both intent and generator JSON. Keep legacy clients on their existing paths.

A candidate private envelope refers to that graph and to approved application metadata. It can be supplied in memory. Start with zero required extra files. A team may save decisions with the revision if review or replay needs them. Resolve references relative to the trusted root and bind exact bytes at review. Unknown keys and unsupported versions fail. Planning is bounded data transformation with no executing plugins, source scans outside the allowlist, network lookups or free-form prompt evaluation.

|Decision|Explicit source|Derived, defaulted or blocked|
|---|---|---|
|Business outcomes|App names requirements, invariant owner, accepting and rejecting cases, branch meaning and commit point.|Trace each declared rule to a case or an open task. No automatic interpretation of vague prose.|
|Workflow graph|Current JSON chooses steps, ordering, maps and effects. Use explicit routes for decisions.|Compiler resolves reachability, predecessor dependencies and legal string inputs. Show implied entry and edges. Never invent a missing branch.|
|Data|App states formats, bounds, units, normalization, timezone, rounding and conversions where material.|Derive Go identifiers, types and identity copies. No implicit money conversion, null coercion or policy expressions.|
|Operation and integration|App selects exact local binding, adapter slot or unsupported disposition. Names provider, signature, dependency owner, result and error contract.|Infer required Go method and wiring from approved shape. Ambiguous candidates remain unresolved. No nearest-name binding.|
|State and authority|App declares repository, caller, tenant, auth checks, config handles and responsibility for each transaction.|Show version and state matrix. No default authorization, secret, database location or permission to execute.|
|Effects|App chooses simulated versus real, success evidence, failure before or after commit, unknown outcome, idempotency scope and reconciliation owner.|Default fixture profile prohibits real calls. An extension label grants no rights. Reject incompatible guarantees and unsupported recovery.|
|Execution|Profile selection is explicit for durable operation. App accepts applicable driver and error behavior.|G fixes native one attempt, 2s and fail-forward. These are constraints. A proposed selectable profile may default output verbosity and test grouping. Show resolved values and provenance.|
|Evolution|App selects compatible version set, prior inventory, migration and retirement authority.|Derive handler IDs, affected contracts and evidence gaps. Block same-version drift. No in-flight rewrite or automatic DB migration.|
|Acceptance|Independent owner selects approved fixtures, invariants, cut points, negative controls and release conditions.|Derive structural checks and coverage holes. A missing independent oracle blocks qualification.|

### Example blueprint · invoice v2

This **hypothetical** private overlay uses B1's actual `specs/invoice-v2.json` unchanged. That file remains the only graph. Profile and provider names below are illustrative application choices, not installed features. The example is intentionally incomplete at the implementation gate. The behavior is local simulation. It must never post to a real ledger.

```yaml
revision: 1
graph: specs/invoice-v2.json
requirements: REQUIREMENTS.md
baseline: specs/invoice-v1.json
profile: linux-go-fixture-persistent-v1
coexist: ["1.0.0", "2.0.0"]
host:
  database: app.testDB
  driver: app.singleWorker
  dependencies: [app.fixtureStores, app.policy2026]
  principal: app.testFinanceCaller
  authorization: app.checkCostCenter
  config: app.fixtureConfigVersion
  session_key: [caller, request_id]
  durable_admission: none
  result: {write-audit: record, park-for-review: record}
rules:
  discount: {input: discount_bps, format: decimal_digits, range: [0, 5000]}
  amounts: {encoding: decimal_string, range: nonnegative_int64,
            intermediates: exact, rounding: half_up, overflow: reject_before_mutation}
  fx: {from: total_cents, to: usd_equivalent_cents, policy: app.fixtureFX110}
operations:
  validate-invoice:
    slot: app.invoiceV2.ValidateInvoice
    requires: [strict_items, discount_before_tax, amounts]
  evaluate-policy:
    use: app.policy2026.EvaluateChecked
    requires: [fx, amounts, cost_center_threshold]
  reserve-budget:
    slot: app.invoiceV2.ReserveBudget
    state: app.fixtureStores
    boundary: atomic_check_and_reserve
    refused: unchanged
  post-ledger:
    slot: app.invoiceV2.PostLedger
    boundary: simulated_journal_insert
    before_commit_failure: release_reservation
    after_commit: retain_journal_and_reservation
    unknown: stop_for_app_review
  write-audit:
    slot: app.invoiceV2.WriteAudit
    failed: keep_posted_state_and_report
  park-for-review:
    slot: app.invoiceV2.ParkForReview
    boundary: append_review_only
    terminal: true
evidence:
  suites: [app.independentInvoice, app.currencyBounds, app.restartBoth]
  crash_cut: after_validate_commit
  exclude: [external_delivery, restart_after_store_mutation]
```

The immutable graph maps `workflow.inputs.discount_bps` into `validate-invoice`. Its total goes to `evaluate-policy`. True goes to reserve → post → audit. False appends a review item and ends. The reference to `app.policy2026.EvaluateChecked` must resolve to an approved signature and fixture rate before use. The observed B1 `computePolicy` fails R1 and cannot stand in for it. The symbolic rules above reference owner-reviewed cases. They do not generate tax logic. Reject a missing provider or unrecognized rule. A declared empty slot can be scaffolded. An unclassified operation cannot. If “approval” actually requires waiting for a reviewer, reject this profile.

### Validation and readiness

1. **Intake.** Check byte, nesting and cardinality bounds, duplicate and unknown fields, invalid identifiers and Go collisions. Distinguish path, syntax, compatibility and domain errors. Report independent errors together in source order. Suppress cascades dependent on invalid nodes.
2. **Resolve.** Select exact versions from an allowlisted local inventory. Validate ports, unit declarations, required bindings, provider signatures, mutually exclusive policies and state ownership. A pure declaration that requests a write is inconsistent. An effect without an outcome rule, multiple candidate owners or a retry with no destination policy is unresolved. Missing evidence of purity remains visible even with a consistent label.
3. **Compile once per resolved input.** Reuse G2 and A. Reject cross-branch values, missing references, joins, cycles and unsupported policy. Use the actual compiler result to derive diagnostics and the report. Do not maintain a parallel graph validator. Preflight target occupancy without weakening the final no-replace operation.
4. **Separate gates.** Invalid or unsupported means no publish. Ready to render permits declared application slots. Ready to integrate requires compiled real adapters and resolved host dependencies. Qualified requires independent cases, current identities and no blocking tasks. Report failed, skipped, unsupported, stale and unknown separately. A missing or inconclusive result remains open.
5. **Recheck before action.** Bind the reviewed input, app metadata, template and generator identities, target and profile to a plan digest. Re-read before publish. Compare actual files afterwards. Detect changed dependencies before execution. An approved digest does not confer write or execution authority. [Terraform's plan model](https://developer.hashicorp.com/terraform/cli/commands/plan) illustrates the review/recheck split. AWIS needs no general infrastructure state manager.

## What fills a slot

|Disposition|Example|Generator responsibility|What remains|
|---|---|---|---|
|Fully generatable|Exact port copy, native wrapper, typed input projection|Generate checked selectors, conversions only from a closed lossless set, deterministic templates and compile checks.|Review mapping and test actual values. No trial policy operation qualifies merely because it is pure.|
|Reuse|Existing checked cost-center policy|Resolve exact approved signature and version. Generate a forwarding call only if the app opted in and shapes match.|Provider owner proves units, behavior and compatibility.|
|Configurable infrastructure|SQLite host assembly and technical inspection|Supply an optional shared recipe for declared bindings, lifecycle hooks and consistent status. Keep version-specific code small.|App injects handles, owns worker and deployment.|
|Application-provided|Journal mutation, page refusal, VIP authority|Expose typed obligation with relevant inputs, output, invariant, test and dependency.|App implements in its own package. Never publish a success stub.|
|AI-assisted|Draft a checked discount helper using the scoped contract|Provide the same application task to a human or external agent. No in-platform AI or generated-code edits.|Owner reviews draft, verifies boundaries and accepts code. This is an authorship option on an app slot.|
|Unsupported or unresolved|Approval wait, conflicting provider, unproved effect|Return reason, blocking stage and smallest missing decision. No silent approximation.|Owner changes requirement, supplies proof or uses a different supported path.|

Use templates for syntax and repetition. Use the compiler for graph semantics. Use shared Go helpers for stable host behavior that otherwise duplicates across versions. Use a pattern only when repeated tasks share failure and ownership rules. A catalog entry expresses an approved operation, never business truth. A generated framework for arbitrary repository methods would couple deployment, error policy and every subsequent regeneration to app internals.

## Integration boundary

|Area|Discover or check without running app code|Declare, generate and verify|
|---|---|---|
|Application conventions|Read nominated module files, package names and exported interface declarations within a fixed root. Report build tags and ambiguity.|App selects constructor, directory, provider and conversion. Generate only fresh importable package and typed assembly where safe. App adds the call in its composition root. Compile under selected build flags.|
|Repositories and transactions|Check dependency signatures. Flag declared reads and mutations against effect class.|App injects existing repo or transaction provider. Host owns AWIS SQLite connection. Never assume it shares a commit with a business DB. Require independent receipts for effects.|
|Registration|Compute complete handler set and detect collisions before opening.|For a future narrow host experiment, on duplicate load immutable stored definition via existing storage access inside the trusted boundary. Compare namespace, ID, version and canonical persisted definition with documented normalization. Fail closed on unreadable or unequal state. Precheck all versions, gate worker startup until complete and support a partial prior open. No overwrite. If frozen boundaries prevent comparison, stop this feature for review.|
|Lifecycle and errors|Identify supported status/event fields, version selection and number of drivers.|App starts and drains one worker and closes DB. AWIS maps technical status and preserves underlying errors. App maps domain result, redacts logs, sets alert thresholds and handles ambiguous outcomes. A tick budget is not a business deadline.|
|Trust|Compare approved manifest, dependency and config versions. Inspect no secrets.|App authenticates and authorizes each action and scopes keys. Launcher supplies fixed root, allowed outputs, private files and capabilities. No arbitrary commands, package initialization, test execution or provider inference during discovery. Run approved fixtures separately with no production credentials or network and isolated temporary storage.|

For a real effect, distinguish the admission key from the stable business effect key and from the AWIS attempt ID. The application must decide key retention, same-key/different-intent behavior and late arrivals. [AWS's idempotent API analysis](https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/) motivates those questions. A generated map cannot bridge a process crash or a destination commit. Keep real effects outside this assignment.

## Compact interaction contract

**Hypothetical CLI and MCP names throughout this section.** Each row represents the same operation in two transports. The normal path can combine check and preview, then render and list outstanding tasks, then verify in an approved runner. Further calls are selective. `p1`, `p2`, `r2` and `j2` abbreviate content-bound references. No remote shell or broad filesystem token is implied.

|Agent intent|Illustrative CLI|Illustrative MCP tool and arguments|
|---|---|---|
|Discover only relevant capabilities|`awis plan list --profile linux-go --kind host`|`plan_list {"profile":"linux-go","kind":"host"}`|
|Validate and preview|`awis plan check invoice.plan --out invoice/gen2`|`plan_check {"ref":"invoice.plan","out":"invoice/gen2"}`|
|Generate into fresh target|`awis plan render p2`|`plan_render {"plan":"p2"}`|
|Find remaining work|`awis plan tasks r2 --owner app`|`plan_tasks {"report":"r2","owner":"app"}`|
|Inspect one contract|`awis plan inspect r2 validate-invoice`|`plan_inspect {"report":"r2","step":"validate-invoice"}`|
|Check integration after app work|`awis plan bind r2 --profile testFinance`|`plan_bind {"report":"r2","profile":"testFinance"}`|
|Request approved qualification|`awis plan verify r2 --suite invoice`|`plan_verify {"report":"r2","suite":"invoice"}`|
|Read a failure|`awis plan result j2 --case large-eur`|`plan_result {"job":"j2","case":"large-eur"}`|
|Check requirements change|`awis plan check invoice-v2.plan --base p1`|`plan_check {"ref":"invoice-v2.plan","base":"p1"}`|
|Inspect impact before publication|`awis plan impact p1 p2 --focus policy`|`plan_impact {"before":"p1","after":"p2","focus":"policy"}`|

The last two calls precede rendering for an upgrade. A change is an app-owned edit to the source graph or referenced requirement. A read-only client can ask for a diff without writing. The bind operation checks a declared composition root and returns any required call site. It never edits it. Launch of a build or verification job requires explicit runner authority. Existing MCP limits (M) include 512 KiB frames, four active tool calls, 15 s tool deadline and 5 s write limit. Prefer returning a job reference and polling an authorized runner over extending an interactive transport to arbitrary execution.

**Illustrative responses at different stages**

```text
check  blocked  invalid_step_id  /steps/0/id  validate_invoice
       expected ^[a-z][a-z0-9-]{0,47}$  candidate validate-invoice
       review dependent references before rename
check  blocked  missing_parent  invoice/gen2  create trusted parent invoice
check  p2  ready_to_render  6 nodes  2 terminal paths  1 attempt  2s
       simulated only  crash scope after validation  5 application slots
render r2  7 files  manifest checked  build pending  acceptance pending
       inventory ref files/r2  graph ref graph/r2  tasks ref tasks/r2
inspect validate-invoice  owner app  proposed target invoice/adapter_v2.go
       method ValidateInvoice(sdk.StepContext, workflow.ValidateInvoiceInput)
               (workflow.ValidateInvoiceOutput, error)
       input CostCenter Currency DiscountBps InvoiceId LineItemsJson Scenario VendorId
       output CostCenter Currency DiscountCents InvoiceId LineCount SubtotalCents
              TaxCents TotalCents VendorId  (all string)
       reads approved vendors  mutations forbidden  reject invalid bps before effects
       consumers evaluate-policy reserve-budget post-ledger write-audit park-for-review
       inspect invoice/gen2/contracts_gen.go#ValidateInvoiceInput if signature differs
       cases strict-items discount-ties large-eur  dependency app.fixtureStores
bind   blocked  missing_provider  app.policy2026.EvaluateChecked
       supply approved binding before build  no generated file needs editing
verify j2  failed  large-eur  expected review  observed posted
       inspect invoice/adapter_v1.go#computePolicy and fixtureFX110
       no destination calls  receipt ref checks/j2/large-eur
```

The examples illustrate separate outcomes, including a bad binding candidate. A blocked bind cannot proceed to verification. The report must resolve the profile, selected choices and their origin, ordered graph, compiler digest, required methods, actual generated file hashes, application references, open decisions, evidence and changes. Each task includes an owner, reason, location, required action, proof, dependencies and blocking stage. Paginate by stable key tied to the report digest. Return counts and a continuation token. Refuse stale pages. Keep full source available. On drift, compiler disagreement, unknown behavior or failed controls, open the exact source or full diff. No summary can certify unseen behavior.

Keep render facts separate from build and run receipts. Bind evidence to plan, compiler/generator and templates, rendered files, application and dependency revision, build flags, executable, fixture state, suite, platform, result and exclusions. Recompute before reuse against an independently trusted baseline. A self-issued manifest is insufficient. The [in-toto Statement model](https://github.com/in-toto/attestation/blob/main/spec/v1/statement.md) separates the artifact digest from the claim. Borrow that distinction without introducing a registry or signing service. U2's list and inspect responses were 198 and 677 bytes versus 2,450 for full discovery. That is a payload observation only.

## Compact change plan

Compare old approved graph, profile and inventory with new normalized inputs and actual disk contents. Separate contract diffs, semantic policy changes, binding changes, transitive data and control paths, host compatibility and evidence. Treat unknown dependencies as affected. Recompute all small artifacts in memory. Report byte-identical files separately. Publish a complete fresh sibling using W, with no in-place patch and no copied user code. Requalify the dependency closure for feedback. Run the full required gates before acceptance. Narrower retesting needs evidence that the selection catches seeded faults.

|Change|Directly affected|Still review or regenerate|Unchanged within known scope|
|---|---|---|---|
|W2 v1 → v2|Add required `discount_bps`, validation mapping and `discount_cents`. Recompute tax after discount.|All six package-specific bindings, entry mapping, version set and tests. Changed amounts can cross the approval threshold and affect either branch, refunds and audit.|Five other step port declarations and route topology. Preserve v1 package, pin v1 policy and run mixed-version cuts.|
|W1 VIP|Validate exact flag, recompute SLA, target and eligible queue. Check caller authority separately.|Review both paths, shared host, input mapping and v2 wrappers. Test wrong flag, true escalation, security queue and false equivalence.|Roster release rule and draft algorithm can stay if contracts and helpers still match.|
|Effect label only|Metadata and review policy change, as observed in R3.|Invalidate effect review even when graph bytes match. Inspect actual provider and cases.|Compiled workflow hash and Go files in R3 only.|
|Dependency change only|Provider code or config revision.|Rebuild all selected dependents. Recheck affected behavior and old instance recovery. Unknown consumers require wider review.|Unselected references with proven dependency isolation.|

Rollback stops new admission to the new version. Retain handlers, data readers and evidence for running instances. Verify the older build can service every active version before reverting binaries. Otherwise keep a compatible forward build. Database migration, historical reinterpretation, compensation and irreversible business changes require application decisions. Never edit committed history or force a live upgrade.

## Alternatives considered

Qualitative judgments for these two Linux workflows. No measured speed projection. “Context” and “planning” describe recurring demands. Correctness comparisons assume the same independent tests.

|Alternative|Value and coverage|Context and planning|Correctness and integration|Maintenance, fit, extension and migration|Decision and key risk|
|---|---|---|---|---|---|
|Incremental generator fixes|Strong first-use benefit plausible. Addresses names, path and SDK gaps. Leaves host and proof work.|Small, no new input.|Reuses existing checks. Limited integration.|Best fit, low migration, easy upkeep, little new expressiveness.|Use as first comparator. Stop here if additional planning loses.|
|Expand generation JSON into full application spec|Could encode more common boilerplate.|High up-front repetition for policy and DI.|Checks more structure, cannot infer existing semantics.|Couples compiler, template and app evolution. Medium to high migration. Extensible at cost of format churn.|Reject monolithic mandatory schema. Risk of a second application language.|
|Thin plan over existing compiler|Coordinates profile, bindings, open work, review and evidence within bounded shape.|Small if derived. Extra declarations only on demand.|Preserves graph authority. Host comparison and receipts address separate risks.|Strong fit, additive private inputs, moderate upkeep and low migration. Extends via profiles.|Preferred experiment. Risk of stale summaries and duplicate validators.|
|Reusable catalog and patterns|Potentially high after repeated proven integration.|Cheap selection after costly curation.|Exact selection and unit checks help. Trust and conversion remain owner work.|U is separate. Catalog revisions and dependency edges require maintenance and migration. Extends recurring shapes.|Defer broad adoption. U2 found no reliable marginal economic gain.|
|Dedicated engineering intermediate representation and planner|Could express multiple backends and complex choices, still bounded by backend.|High modeling, search and explanation cost.|Requires proof of lowering equivalence and another compatibility model.|Largest migration and maintenance. High theoretical extensibility, poor present fit.|Defer until multiple independent backends or recurring transformations demonstrably require it.|
|Hybrid deterministic generation with optional AI filling|Can address novel adapter work through the same slots.|Small scoped prompts possible. Review still required.|Generated business drafts carry human-code obligations. No privileged execution.|Fits any option as external client. Low migration, model variance and review burden.|Allow as consumer behavior. No planner inside AWIS.|
|Shared host library plus examples alone|May remove much recurring integration without a plan.|Low after onboarding. Manual impact analysis.|One tested lifecycle. Cannot express cross-artifact readiness alone.|High fit, low migration and limited profile reach. Avoid public API commitment.|Compare directly before retaining overlay. Risk of opaque defaults.|

A small report and optional decisions are sufficient to **test** the product hypothesis. They cannot establish demand for general automation. A future automation trial can bind local trigger fixtures to the same explicit input and authority boundary. Durable schedules, remote connectors, credentials and human waits require their own evidence.
