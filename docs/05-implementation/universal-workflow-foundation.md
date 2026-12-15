# Universal workflow engineering foundation

Status **PROPOSED for founder review**. Keep the existing authoring compiler and
add a local contract layer for explicit workflow proposals. The prototype showed
that the layer can reject a structurally compatible but semantically mismatched
connection and can rerun exact synthetic qualification. The first-use experiment
showed additional authoring artifacts and latency. It did not measure a reduction
in authoring or maintenance effort.

## Baseline and capability matrix

The development worktree starts at remote main
`7a42ef803db178c8cdb0d3316f354772650aaff5`, tree
`28bf4875190240ae32ac2f2bff7a2f88ffff7fc5`. The second parent is approved
`9b370ffc132986998d5bfbc990d60e480754d4a1`. The qualified commit
`f43ea8d927a5c93ca76c474435e5fe53fa3fb2e3` is an ancestor. PR #5 is
merged and PR #4 closed. The post-merge run passed Linux, macOS and EEOS
documentation lint. Existing worktrees, including the older
`workflow-authoring-foundation` branch, remain available.
[PR #5](https://github.com/saralbanker/AWIS/pull/5) ·
[PR #4](https://github.com/saralbanker/AWIS/pull/4) ·
[Main CI](https://github.com/saralbanker/AWIS/actions/runs/49543388550)

| Capability | Main as verified | Prototype |
| --- | --- | --- |
| Discovery | CLI and MCP expose the exact built-in fixture catalog. Go hosts supply trusted in-process bindings. | Local manifest discovery exposes application ports, meaning labels, exact references and contract digests. Admission uses host approvals. |
| Graph authoring | V1 authoring compiles an explicit tree of at most 16 steps. It supports string maps from workflow inputs or ancestors and complete boolean branches. The built-in catalog includes a signal fixture. | Preserves the graph restrictions. Allows multiple input values from the current path and checks each port's shape and meaning. Supports native handlers in this profile. |
| Runtime | SQLite engine supports broader graphs, signals, retries, timeouts, compensation and recovery under the accepted Loop A conditions. The application authoring profile configures one native attempt. | Reuses the runtime and configures one attempt. Joins, parallel routes, signals, error routes, compensation, subprocesses and provider steps are outside this prototype profile. |
| Package and selection | CLI and MCP produce deterministic intent, workflow and lock for built-in fixtures. Go compile returns definition, handlers, and package identity. The host submits exact namespace, ID and version. | Emits the compiler artifacts and a semantic composition and lock. The lock pins selected contract digests and namespaced versioned handler IDs. |
| Application integration | Public Go `workflowhost` and SDK accept application native handlers and existing V1 definitions. CLI/MCP fixtures run in isolation. | Compiles native bindings and exercises exact submission through the same public host in memory. |
| Qualification | Eight laboratory lanes cover authoring, engine, CLI/MCP parity, models and process exits. | Adds one lane for four applications, adversarial cases, common acceptance and receipts. |

Source paths include [compiler](../../internal/authoring/compose.go),
[intent and package](../../internal/authoring/package.go),
[CLI](../../cmd/awis/author.go), [MCP](../../internal/authormcp/tools.go),
[Go host](../../workflowhost/host.go), [SDK](../../sdk),
[execution correctness](../08-engine-hardening/execution-correctness.md),
and the [laboratory](../../examples/authoring/qualify.sh).

## Alternatives

| Approach | Reliability, independence and trust | Cost and decision |
| --- | --- | --- |
| Extend the current catalog and graph fields directly | Shares graph validation and determinism. Application discovery, trust policy and semantic compatibility would enter existing authoring surfaces. | Smallest initial code change. Public transport compatibility and catalog maintenance increase the cost. Keep changes to the current compiler internal and additive. |
| Put contracts and explicit composition over the compiler | Requires exact bindings, keeps application policy outside the graph compiler and preserves runtime behavior. An agent can propose a plan and get deterministic diagnostics. | Choose for the trial. Adds a manifest, approvals, semantic plans, and a lock. Reuse pays off only if later workflows share these artifacts. |
| Introduce a richer IR and planner | Can model conversions, multi-step alternatives and constraints if there is authoritative metadata. Adds search choices and a second semantic model that must correspond to the backend. | Defer. A general planner would increase maintenance, ambiguity and validation cost. Revisit after real compositions fail for a shared reason and a small pattern library cannot address it. |

Use explicit graph construction now. If repeated graphs emerge, test a few
parameterized patterns that expand to the same graph format. Keep tie-breaking
explicit where more than one capability is eligible. An AI agent may propose a
graph or pattern. The compiler and qualification use deterministic local
operations and synthetic handlers.

## External research and consequences

Primary sources were inspected on 2026-12-15. The benefit of each mechanism
below is scoped to its documented behavior and this experiment.

| Mechanism | AWIS consequence |
| --- | --- |
| JSON Schema 2020-12 (published 2022) validates instance structure. OpenAPI 3.1.2 (September 2025) describes HTTP operation identity and request/response schemas. Its links describe possible design-time relationships. | Consider a local import adapter when a real host has useful structured contracts. Maintain dialect and reference handling outside the compiler. Require host-supplied port meaning, effect policy, and error interpretation. [JSON Schema](https://json-schema.org/draft/2020-12) · [OpenAPI 3.1.2 Link Object](https://spec.openapis.org/oas/v3.1.2.html#link-object) |
| MCP 2025-11-25 lists tools and schemas. The specification addresses trust in tool annotations. | Reuse the current MCP transport after approval of discovery and result shapes. Keep tool metadata declarative. Server trust, invocation authority and remote discovery introduce integration work. [MCP tools](https://modelcontextprotocol.io/specification/2025-11-25/server/tools) |
| CWL Workflow 1.2.1 specifies explicit connections and dependency ordering. Its workflow language also handles cases beyond the AWIS authoring profile. | Adapt explicit connections. AWIS already validates ordering and supports a compatible subset. A full CWL import would add expression, requirements and execution semantics. [CWL Workflow](https://www.commonwl.org/v1.2/Workflow.html#Workflow) |
| npm CLI v11 describes exact trees and artifact integrity in its lock. in-toto Statement v1 associates a subject digest with an evidence predicate. | Record every selected dependency and bind receipts to the package, suite and executable digests. A registry, signed attestations and verifier policy add operational costs. Defer those features. [npm lock file](https://docs.npmjs.com/cli/v11/configuring-npm/package-lock-json/) · [in-toto Statement v1](https://github.com/in-toto/attestation/blob/v1.1.0/spec/v1/statement.md) |
| AWS Step Functions can start an immutable version explicitly. Temporal Worker Versioning documents pinning executions to workers that can serve the required code version. | Preserve AWIS exact submission. Retaining versioned executable handlers requires host lifecycle policy. The prototype records the qualification executable digest and uses versioned binding names. [AWS versions](https://docs.aws.amazon.com/step-functions/latest/dg/concepts-state-machine-version.html) · [Temporal Worker Versioning](https://docs.temporal.io/worker-versioning) |

## Contract, adaptation and trust

The minimum contract has a namespace, operation ID, numeric
`major.minor.patch`, named input and output ports, and a declaration of effect,
attempt count and timeout. A port has a structural type and a versioned
application meaning label. Exact equality checks the declared meaning at a
connection. The application defines and reviews what each label means. A shared
string shape can represent different units, stages or permissions. The contract
avoids a general precondition language, permission taxonomy and schema
compatibility algorithm.

Discover treats supplied manifests as declarations. Build checks schema version,
size, keys, known fields, exact references, pinned digests and effect/retry
allowance before passing the graph to the compiler. The example host provides
the independent approval map that binds contract digests to reviewed Go code.
Plan and manifests accept no commands, paths to handlers, URLs, provider
options, or code. File operations reuse the authoring workspace's bounded reads,
symlink and hard-link rejection, and atomic publication into a new directory.
Use a trusted workspace owner and launcher. The prototype verifies the required
files and executes the compiled in-memory snapshot. A lock hash authenticates
content only relative to an independently trusted catalog and expected plan.

A trusted host can mechanically map names, types, exact refs and IDs, and
generate registration stubs. It must supply business logic, identity,
authorization, input normalization and conversions, error mapping, fixture
oracles, data access and any external effects. An SDK metadata importer could
derive structural candidates where types are available. This prototype uses
local explicit manifests because they can carry meaning and provenance with
a small adapter. The current profile admits only declared `effect: none`,
one attempt and a bounded timeout. Even pure declarations need trusted code
review. Native handlers run in the process. A timeout bounds the worker's wait,
and a noncooperative handler can continue after that timeout. Use only the
reviewed synthetic fixtures in this trial.

The CLI hashes its executable. The internal host API takes an implementation
digest from the trusted caller. That value alone does not measure closure state,
dynamic configuration or external dependencies. The local receipt is unsigned
and contains no case inputs, outputs, error payloads, instance IDs or timestamps.
Treat manifest identifiers, case IDs and source fixture data as publishable
synthetic data. Use an application-owned policy for sanitizing runtime logs and
other integration evidence with real data.

## Version and qualification policy

- Select exact component versions. A manifest can describe multiple versions.
  The trial rejects a composition that selects two versions of the same ID.
  The semantic lock includes only selected dependencies. Each exact reference
  has a contract digest and a namespaced, versioned native handler ID.
- Treat any selected contract or plan drift as a review and requalification
  event. Keep contract releases immutable, including their meaning labels.
  Use a new workflow version for a changed package. Compare direct port type and
  meaning, requirements and policies before adoption. Treat meaning or effect
  changes as incompatible unless an explicit adapter and evidence establish the
  intended behavior. Automatic SemVer range evaluation and compatibility
  classification are proposed work.
- Register a new definition for new instances. Keep old definitions and their
  exact handler bindings available while any retained instances can execute them.
  The database keys definition ID and version globally, so hosts sharing that
  database need unique workflow IDs. Existing instances retain their recorded
  definition identity. Live migration and live replacement of handler code
  require a separate decision and evidence.
- Select the pure native fixture profile only after structural, semantic and
  trust checks pass. Require a successful fixture for each final step and allow
  explicit negative cases. Read durable events to check monotonicity, exact
  execution order, terminal type, one attempt, stable failure code and output
  shape. Optional observations compare resolved inputs and intermediate outputs.
  Recompute a receipt by rerunning the listed cases. Package, suite, executable
  or observed behavior drift invalidates the receipt.
- The composition cases give bounded direct evidence for EC-01, EC-04, EC-05
  and EC-13. One-attempt traces and fail-stop behavior exercise a subset of
  EC-03 and EC-06. Lead engine/storage tests supply the separate durability,
  cancellation, failure-route, cache and compensation evidence. Side-effect
  semantics remain application-owned under EC-12. See the
  [execution property register](../08-engine-hardening/execution-properties.md).

Use the accepted local SQLite, one-dispatcher and intact-storage assumptions.
The W9 durable recovery fence and incomplete cancellation outcome, EDR-012
reconstruction boundary and LA-Q2 parked behavior retain their accepted scope.
LA-R9, EDR-014 Phase 2, a W9 terminal operator outcome, multiple dispatchers and
broader production qualification are deferred.

## Demonstration and review

| Synthetic domain | Archetype and evidence |
| --- | --- |
| Invoice disposition | Boolean choice between review and hold recommendations. Both final routes complete. |
| Note processing | Sequential normalization and task draft. Empty input fails before drafting. The success and failure cases check intermediate data where applicable. |
| Document validation | Validation gate with fail-stop containment. Valid input renders a preview and invalid input never starts the renderer. |
| Field observation, held out | Three-step enrichment with final inputs from two ancestors. The fixture labels robin and other cases and rejects an empty name. |

The held-out design began after
`e8fdb40a1f1f34ca539c5ce3556a0e1fdf9b4ea2`. A separate contributor authored
the manifest, plan, suite and synthetic Go handlers, reviewed and copied the
discover hashes into the trusted approvals, and verified the result. The example
host needed one registration entry. The compiler and prototype mechanism needed
zero domain changes. The operation logic is application test code.

The negative tests exercise same-shape meaning mismatch, missing or ambiguous
selection, invalid ancestors, cycles, unsupported joins and waits, version
conflicts, unknown or duplicate fields, attempted command metadata, selected
contract drift, unsafe retries, declared effects, workspace traversal and links,
oversized or malformed JSON, package tampering, incorrect outputs and
observations, and receipt mismatch. The tests use synthetic inputs and no live
effects. Performance thresholds, real authorization, application transaction
semantics, retry/compensation suitability and cross-platform production behavior
remain unqualified for the prototype.

## Engineering economics

The note experiment uses the same two operations and two acceptance cases.
Both require the exact task text on success and a single failed normalization
with no draft on empty input. The manual comparison runs plain Go and uses
actual calls to record the path. Existing authoring uses V1 intent and a Go host.
The foundation adds contract validation, package verification and receipt
checks. The shared test harness exercises all three with one Go test command.
Their durability and evidence scopes differ. [Experiment](../../examples/foundation/economics_test.go)

| Measure for the note scenario | Manual Go | Existing AWIS authoring | Foundation |
| --- | ---: | ---: | ---: |
| Workflow source | 11 lines of Go orchestration | 20 lines of V1 intent YAML | 37 lines of explicit plan JSON, generated V1 YAML |
| Application binding source | Direct calls to two shared operations | 22 lines for host bindings and an ID wrapper | 5 lines for the notes approval entry, plus a 44-line manifest |
| Task-specific inputs for a first workflow | One Go function | Intent and Go bindings | Manifest, plan and Go approvals |
| Shared acceptance inputs | One suite, two cases | Same | Same, plus qualification checks of declared shape, observations and package identity |
| Operator invocations in the example | One test command | One test command | Discovery, build, qualify and receipt verify after building the tool |
| Compile preparation median | No compile stage in benchmark | 0.275 ms | 0.383 ms |
| Two-case acceptance median | 0.803 μs | 10.77 ms | 11.02 ms |

Counts include formatting lines and exclude the two shared operation bodies and
test harness. The illustrative package writes five files. The preparation
benchmark excludes publish and process startup. Acceptance measures fresh
SQLite hosts in both AWIS paths and includes artifact reads and validation in
the foundation path. Manual code uses no database. Each measurement is the
median of five Linux amd64 runs at `-test.cpu=1 -test.benchtime=150ms` on a
Ryzen 7 7730U with Go 1.26.5. Reproduce with
`go test -run '^$' -bench BenchmarkNote -cpu 1 -benchtime=150ms -count=5 ./examples/foundation`.

The three foundation files contain 713 lines of Go. CLI, application fixtures,
examples, and verification are additional one-time trial costs. Marginal
creation with an approved catalog adds a plan and suite and can reuse its
existing manifest, approvals and handlers. The held-out domain required a
manifest, plan, suite, bindings and one host registration edit. If a component
changes, selected dependents must update an exact reference or pin and rerun
qualification. Unselected components do not enter the package lock. Repeated
creation and upgrades were not timed with developers. The trial did not
measure person-hours, developer corrections against a control, or model input
and output token consumption. It gives no empirical savings estimate.

For an unfamiliar agent, the [quickstart](../../examples/foundation/README.md),
one discovery result and one plan expose the runnable workflow input. Stable
codes distinguish trust, structural and semantic failures. The discovery result
lists the local manifest rather than providing pagination or retrieval by
compatibility. Measure contextual reads, correction attempts, completion time
and actual billed tokens in a controlled comparison with reusable catalogs
before claiming an agent-efficiency benefit.

## Reproduce and decide

The executable evidence revision is
`03c19bd0d186b2ab3e9247564e9adf60b36c7887`, tree
`60a9e3ea452d23362c22ba1dbe453d2fa4734273`.
The [captured receipts](../../examples/foundation/receipts.jsonl) contain
four packages and nine cases. The capture compiled with Go 1.26.5,
`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false ./examples/foundation`.
The executable SHA-256 is
`d8bfbb36fb2a444bbf50e0a333a75a642597574576ff2fc1ad26df3b409a7e26`.
Regenerate with the same flags and execute the quickstart with each fixture
directory. A build with a different executable digest yields a new receipt.

Run `make verify`, `make contract`, `make integration`,
`bash scripts/docs-lint.sh`, and `bash examples/authoring/qualify.sh`.
The laboratory records each exit status and the new case receipts. An
isolated consumer with `GOWORK=off` can use the existing
[workflowhost interface](../../workflowhost/README.md). Keep the
[feature branch CI](https://github.com/saralbanker/AWIS/actions/workflows/ci.yml?query=branch%3Auniversal-workflow-engineering-foundation)
with the exact revision used for review.

1. **Founder decision now** — endorse or reject the internal contract-layer
   direction and the bounded, effect-free native profile as the next pilot.
   Keep the experimental formats internal while the pilot explores more than
   one application and repeated assembly from an already approved catalog.
2. **Pilot before public APIs** — measure marginal authoring, corrections,
   maintenance, diagnostics and actual context use. Evaluate single-operation
   inspection, compact discovery results, and automated upgrade drift reports.
   Adopt patterns only when they reduce observed work.
3. **Founder decision before stabilization** — approve specific public SDK,
   CLI/MCP and package schemas, their compatibility contract and the host
   approval source. If richer graphs require frozen V1 changes, propose a
   separate engineering decision with an EC impact matrix.
4. **Founder decision before effectful profiles** — approve the evidence and
   authorization model for real effects, retries, timeouts, compensation and
   executable version lifetime. Evaluate imports only with an application
   willing to own semantic adapters. Defer planning, registries, live
   migration and generalized provenance until a demonstrated need.

Delegation used three requested GPT-6.1 Terra High launches for primary-source
research, read-only code review and the held-out application. The principal
checked the sources, inspected the code changes and reproduced the evidence.
The review led to intermediate input/output assertions and a clearer executable
identity and timeout boundary. The environment advertised both requested tiers
and accepted the Terra launch settings. It exposed no independent runtime
identity check for the principal or workers, so execution on the requested
models cannot be independently attested.
