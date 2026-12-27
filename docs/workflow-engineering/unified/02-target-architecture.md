# B · Target architecture

**Proposal for founder review.** Use one bounded Go generation path, an optional shared persistent assembly profile, and a compact report derived from the same resolution and compiler pass as generation. Add a private blueprint only for affirmative decisions that select implementation or block unsafe use. Start with existing JSON and zero additional mandatory declarations. Keep the integrated engine, SDK, authoring compiler, rooted publication and qualification lab as the base. [Evidence and scope](08-evidence.md)

```mermaid
flowchart LR
  Req["Application owner · rules, authority, cases"] --> Graph["Existing JSON · workflow graph"]
  Req --> Select["Application choices · profile, exact bindings"]
  Graph --> Resolve["Bounded Go resolver and compiler"]
  Select --> Resolve
  Resolve --> View["Derived report · choices, ports, work, impact"]
  Resolve --> Publish["Existing renderer and fresh publisher"]
  Publish --> Pkg["Go package · contracts, bindings, assembly call"]
  App["App Go · providers, authorization, lifecycle"] --> Host["Shared checked assembly, then workflowhost"]
  Pkg --> Host
  Host --> Engine["Integrated engine and local SQLite"]
  Pkg --> Verify["Authorized runner and independent oracle"]
  App --> Verify
  Engine --> Verify
  Verify --> Receipt["Scoped evidence and compatibility record"]
  Receipt --> View
```

|Component|Responsibility and reason|Evidence and unresolved assumption|
|---|---|---|
|Go profile and narrow resolver|Parse the current JSON, invoke the same compiler, resolve exact local selections and hand one in-memory result to render and report. A profile declares supported behavior, required integrations and exclusions. Preserve the existing invocation and output when new options are absent.|G2, G3 and A already cover graph lowering and Go templates. Unknown whether profiles are useful beyond a persistent fixture and a small binding case.|
|Code and artifact generator|Emit workflow-specific typed contracts, input maps, handlers and small composition functions. Materialize compiled intent and compile checks as derived artifacts. Generate lossless wiring or forwarding from exact selections and keep app-code obligations visible. Use sorted, bounded inputs and pinned toolchain, compiler, templates, profile and capability revisions for repeatability.|G1–G3 and Q establish the base. Prove each added conversion or forwarding shape with compile and behavioral controls.|
|Shared persistent assembly|Reuse one reviewed Go implementation for definition comparison, handler checks, technical inspection, lifecycle and typed failure reporting. Generate descriptors and small calls from workflow data. Support direct Go users through the same experimental implementation.|I, H and T5/T6 show a viable host seam and repeated integration. Access to safely compare every relevant stored definition and establish exclusive startup ownership is a gate.|
|Application composition root and providers|App selects DB, lifecycle, repository, config, principal, scope, version admission, data policy and providers. App adds the import and one reviewed assembly call, supplies genuine app methods and business result mapping, and approves retirement. Keep app authorization on any action.|R1/R2b, T1 and T6 establish why app decisions are mandatory. Measure how well the seam fits an established service before widening it.|
|Evidence and change reader|Link render, build, execution and approval receipts to exact subjects and claims. Diff complete inventory and recorded dependencies. Show unknown impact for incomplete closure. Needed for freshness and maintenance decisions.|R3 and T5/T6 show distinct identity and incomplete inventories. Dependency coverage and report trust require experiments.|
|Clients and runner|Use CLI as the first client. Later MCP projects the same library results. Only an authorized runner may build or execute an approved fixture set. The independent verifier supplies acceptance conditions and observes outcomes.|M exposes bounded fixture authoring, while Q supplies executable gates. Transport parity and trust are separately gated.|

Source keys refer to the [evidence index](08-evidence.md).

## Sources of truth

|Decision|Owner and input of record|What AWIS derives or checks|
|---|---|---|
|Business behaviors and failure invariants|App-approved brief, explicit decisions and examples. App owns range, rounding, effects, error mapping, acceptance of late outcomes and data retention.|Surface gaps against declared obligations. Human review resolves contradictions in prose. Structural checks cannot certify completeness of business rules.|
|Executable structure|Existing versioned generator JSON owns identity, ports, mappings, effects and routes. Preserve omission-as-chain and show resolved entry and edges.|Compiler owns reachability, topology and exact port rules. Intent, compiled definition, Go files and report are derived. Runtime stores the accepted immutable definition and per-instance history.|
|Implementation choice|Default built-in structural wiring. App can select a Go profile or specify an exact approved provider, conversion, terminal projection, config handle or application slot.|Check allowlisted identity, exact Go signature, required dependency and declared units. Treat same-shape values as potentially different meanings. Missing selection stays open.|
|Operational authority|App and launcher choose trusted workspace, DB, secrets source, authentication and authorization, write scope and runner privileges.|Validate declared compatibility and enforce configured authority at operation boundaries. Refer to identities for config and principals without logging secret values.|
|Independent acceptance|Verifier owns fixture state, suite, cut points, controls, acceptance rubric and scope. Founder approves product gates.|Join immutable results to current subjects and show freshness and scope. A structurally valid or built package can still fail acceptance.|

The optional private blueprint consists of references to a graph, a profile, selections keyed by existing step or port IDs, approved configuration handles, baseline and suite references. Store a declaration only when it changes generated behavior, rejects a concrete incompatibility or establishes a checkable obligation. Keep units with the owner of the contract and reference that contract from the step. Check duplicate and unknown keys, exact versions, bounds, cycles in references and unavailable selections. Use an in-memory resolved record with provenance, with no second authored workflow graph or independently executable language. Application approval is separate from mechanical signature validation.

## Persistent integration and version safety

1. Resolve and validate the complete handler set, exact definition identities and approved executable/configuration binding inventory before exposing admission or a worker. A session may stage app dependencies before a host opens. Verify readiness again when the approved subject changes. Exact handler names and graph hashes are insufficient.
2. Use an app-owned database with one lifecycle owner and one dispatcher. A startup guard must cover everything the worker can dispatch or recover in that DB, including versions closed to new admission. Engine tick scans compensation, triggerable work and running instances DB-wide. Check the entire dispatch/recovery scope, including an unselected live definition. Refuse startup when that scope or exclusive ownership cannot be established. The first experiment may require a dedicated DB and conservative checks across its entire inventory. Preserve namespace and tenant authorization separately. [Tick and host source](08-evidence.md#implementation-and-tests)
3. Use the existing storage boundary from trusted Go code. Treat a duplicate as a request to load and compare the stored definition, including namespace, identity and all persisted semantics. Freeze a comparison rule for the stored representation and metadata, with explicit normalization, preservation of order where meaningful, corruption checks and treatment of unknown fields. A normal JSON decode can drop unknown fields. If a lossless, fail-closed comparison is infeasible through existing contracts, stop that experiment for founder review. The generated workflow digest is over emitted workflow YAML. It cannot serve as a stored-definition comparator.
4. Preflight the set before inserting missing entries. On failure withhold readiness, close resources and leave any already committed equal entries for checked reopen. Preserve storage immutability. Exercise interrupted/partial setup, ambiguous insert result, locked storage and unknown retired version. Expose only guarded execution and submission operations on this integration path.
5. Keep version admission separate from worker retention. Pin the reviewed app executable and semantic configuration for each admitted or resumable version through app deployment control and checkable references. Qualification receipts establish which build was tested. Runtime proof that a deployed image and its providers match requires app-controlled deployment evidence. Never infer compatibility from a digest of a different subject. Disable new admissions first during rollback, retain compatible old and new handlers/readers while either is live, then retire with verified drain and owner approval.

The host may return technical status, typed failure and event references. The app maps those to business outcomes. A bounded tick count can return pending or incomplete. The app owns business deadlines, deduplication scopes, durable admission, effect keys, outbox or repository transactions, and reconciliation. SQLite history and app changes have separate commit boundaries. Reject stronger effect or cancellation claims without application proof. This proposal uses local simulation only.

## Evidence and ownership boundaries

- **Resolved/rendered.** Record graph, selected inputs and dependencies, generator/compiler/template/profile identity, compiler output identity and actual rendered file inventory with hashes. Record assumptions, unfilled slots and workspace action. Rendering can succeed with declared app tasks.
- **Built.** Record actual inspected source and dependency snapshot, toolchain and effective build flags, resulting artifact identity, real binding targets and diagnostics. Building proves executable shape. A smoke adapter can embed an interface while concrete required behavior is absent.
- **Executed and reviewed.** Record exact build, suite and case revisions, initial app and SQLite state, platform, app config policy identity, controls, observed results and raw evidence references, cut points and exclusions. The verifier approves scope. Failed, skipped, stale, inconclusive, unsupported and missing receipts remain visible. Do not trust self-issued render metadata as independent acceptance.
- **Adopted.** Compare reviewed plan and target before publish. The launcher supplies write authority. Recheck content and rely on existing no-replace publication for race safety. Compare entire workspace ownership before generation, after generation and after app adoption. Review generated sibling and changes at the composition root. Refuse unexplained differences and changed inputs. Rebuild and repeat the required acceptance gates on the adopted subject. Preserve source and audit history.
- **Freshness.** Invalidate the direct claim and dependent claims when its subject changes: effect declarations and policy review, source/build/config and execution, tests/suite and acceptance. An unchanged graph can accompany any of those changes. Use claim-specific dependency closures and conservative invalidation if dependencies are unknown. Bind consent to an exact subject and execution policy. A digest records identity and conveys no privilege.

All discovery uses bounded allowlisted reads at an approved root. Report redaction and bounded payloads, and avoid printing persisted application payloads by default. Limit app-provided inputs and exercise secret canaries in tests, diagnostics and stored state. Separate authorization, source resolution, confined builds and app code execution. For the initial experiments use isolated fixtures with controlled filesystem access, no production credentials, no network effects and no arbitrary commands from plans.

## Architecture choice

|Approach|Disposition and comparison|
|---|---|
|Improved generator diagnostics and concise public examples|First comparator and useful baseline. Trial naming and SDK discovery support this work. Its effect on total delivery remains unknown.|
|Derived report|Test on the same generator and docs. Keep only views that reduce context/rework and preserve accurate blockers. Reports do not implement functions.|
|Shared profile and persistent library|Prototype independently of report adoption after safety controls. Both manual and generated users can use it. Compare documented assembly, shared helper with manual calls, and helper with generated calls.|
|Optional engineering blueprint and approved capability reuse|Test one exact binding/transform slice against explicit Go calls with the same provider and helper. Private references can resolve recurring work without describing business code twice. A broad catalog remains conditional on measured repeated use and manageable upgrade fan-out.|
|Expanded deterministic generation|Keep workflow-specific wiring, lossless projections and adapters to approved components where contracts suffice. Preserve Go for new domain code. A generated success stub or generic repository framework adds risk without evidence of completion.|
|Mandatory blueprint, new planner/IR, second application language, whole-project templates|Defer. One compiler path and bounded Go templates fit the observed cases. A future experiment needs an established recurring problem which current selections or Go reuse cannot express economically.|
|AI-led implementation|Optional client workflow for clarification and scoped app slots. No inference requirement in discovery, generation, verification tooling or runtime. Existing fixture CLI and MCP stay within their current authority.|

Taken together, the report addresses context, while shared assembly and deterministic binding address completeness. Each can earn its place independently. The prior composition pilot supplies ideas for exact selection and semantic mismatch controls. Its code and interfaces remain experimental. [Prior evaluation](../awis-review/03-architecture.md) · [New gates](05-roadmap.md)
