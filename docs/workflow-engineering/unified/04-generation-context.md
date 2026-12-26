# D · Generation completeness and context strategy

Use implementation obligations as the unit of progress. Count work displaced at the accepted application boundary. Generated line count and reduced read count are diagnostic measurements. The trial still required 147 and 267 lines in two generated persistent host files, including application-specific work. It also required six v2 invoice bindings for one changed step contract. The reusable portion must be measured, with app-specific glue kept visible. [Evidence](08-evidence.md)

|Work|Preferred implementation|Selection and remaining work|
|---|---|---|
|Graph orchestration, exact binding identity and port marshalling|Existing generator plus compiler. Use narrow typed code for per-workflow contracts, maps and binding descriptors.|JSON owns topology. Generate wrappers. Verify actual branches and values independently.|
|Persistent registration, host lifecycle and event access|One optional shared Go assembly built over workflowhost, with a thin generated version set and composition call.|App selects DB, driver lifecycle and dependencies. Guard all resumable work and preserve technical state. App supplies business authorization and projection.|
|Dependency injection and configuration|Generate constructor/forwarding code for exact approved selections. Reuse app configuration facilities.|Choose nominated provider, signature, lifetime, error contract and config handle. App initializes tenant-specific dependencies and secrets.|
|Technical errors and inspection|Shared status/error reporting and event references. Emit exact generated selectors/types and relevant app obligations.|Preserve original error and distinguish pending. App chooses domain result, privacy and escalation.|
|Typed transforms and deterministic operations|Generate closed, lossless field projections. Reuse approved, independently tested Go functions for arithmetic, format checks and named conversions.|App approves semantics and inputs. A checked money primitive can centralize arithmetic; FX rate, rounding rule, bounds and thresholds remain explicit owner choices. Compile and boundary tests required.|
|Domain mutation, authorization and effects|Typed app slot or named approved app operation. App repository owns concurrency, transaction, reconciliation and commit rules.|When missing, show implementation task with semantic and testing obligations. Decline unsupported guarantees and leave unknown outcomes explicit.|
|Test harness and recovery|Shared fixture harness and generated structural checks/case wiring. Separate independent fixtures and assertions.|Verifier defines business oracles and controls. A declared crash point requires witnessed cut and test scope.|
|Version and regeneration|Shared inventory/diff and evidence invalidation with fresh deterministic package output and compatibility report.|App approves new version, changes composition root and retires versions with proof. Preserve existing files and review all adoption edits.|
|App interface diversity|Private profiles only for recurring integration shapes. Express irreducible app differences in Go.|No package scanning or name similarity as an authoritative binding choice. Escalate missing provider, unit or ownership to app.|

## Minimal authored information

A plan starts as current JSON and owner-approved requirements. The resolution tool can infer graph entry, edges, selected port types and Go names, affected bindings, generated file inventory and technical host defaults from the compiler and selected profile. It can derive stable diagnostics, artifact locations and a pending proof list. It cannot infer actor authority, legal input precision, commit boundary, business outcomes, coherent transactions, secret handling or compatibility between provider implementations. No authored policy should appear twice.

An optional private example for the CSV use case may contain these data. Each identifier is illustrative and resolves against app-approved references. The actual graph remains in the existing JSON file.

```json
{
  "graph": "specs/inventory-csv-v1.json",
  "profile": "go-fixture-ephemeral",
  "bindings": {
    "check-report": "inventory.ValidateCSVv1@approved-revision"
  },
  "acceptance": "inventory.csv-v1"
}
```

The selected provider contract must match the required inputs, outputs and approved semantics. The resolver can emit a narrow forwarding method or a blocking reason with the exact mismatch. The app supplies narrow bridges for otherwise incompatible providers. The acceptance reference points to independently governed evidence requirements. It cannot replace a required suite or clear a control. Avoid new declaration fields unless their consumer, acceptance case and expected displaced work are explicit. One local provider experiment can run without a registry.

## Interaction contract

Proposed private names, sequenced for a normal consumer. Each transport calls the same internal planning and reporting code. The current `awis-gen` and fixture tools retain their existing scope. [Current tools](08-evidence.md)

|Agent operation|Illustrative CLI|Illustrative future MCP|Main response|
|---|---|---|---|
|Check and preview| `awis plan check --spec invoice-v2.json --out invoice/generated_v2 --base r1` | `plan_check(spec_ref, target_ref, base_ref)` |Resolved graph/choices, blockers, edges, tasks, changed contracts and impact, review digest. Use plain JSON graph or optional approved references.|
|Publish| `awis plan render p2` | `plan_render(plan_ref)` |Readiness for render, actual files, digest and publication state. Requires separate write authority and unchanged inputs.|
|Get work or contract| `awis plan inspect r2 --step validate-invoice` | `plan_inspect(report_ref, selector, cursor)` |Go signature, module-resolved import when available, inputs/outputs with units and source locations, provider and dependency references, cases and remaining app tasks.|
|Check built integration and request approved proof| `awis plan verify r2 --suite invoice-v2` | `plan_verify(report_ref, suite_ref)` |Separate build and execution records or a bounded job reference through an authorized runner. Selecting a suite requests a check. Qualification uses the verifier’s required gates.|
|Read result| `awis plan result j2 --case large-eur` | `plan_result(job_ref, case_selector, cursor)` |Evidence freshness, scoped result, failed assertions with expected/actual values, affected owners, sources and rerun requirements.|

In a normal path use preview, publish and approved verification. Open more views only when needed. Resolve exact import paths only when module, target path and build context are known. Otherwise return package and symbol names with the missing context. A report page includes subject/profile identity, claim origin (resolver, compiler, build, verifier or app), status, proof reference and continuation key bound to the report revision. Each task includes an owner, blocking stage, selected signature or path, source pointer, independent check and missing dependency. Authorization applies to handles and each referenced artifact. Use bounded pages for steps, diagnostics, tasks, evidence and changes. Return counts and coverage even if a page omits detail. Distinguish failed, missing, stale, skipped, unsupported and inconclusive. A blocked report cannot imply readiness.

For invoice v2, the report should show `/steps/0`, the exact `ValidateInvoice` signature and generated Go symbol location, the discount range reference, a required app validation method or approved delegate, and its consumers. A failed `large-eur` case should identify the affected evaluated amount, expected review, observed posting, state delta and linked provider or app function. An unselected live workflow should block host readiness with the affected identity and the requirement to supply compatible bindings. These results require different evidence sources.

Use byte and time bounds, rooted references, opaque job IDs and authenticated access. Implementation must distinguish a cancelled request from an uncertain publication response and allow reinspection rather than blind retries. Reject stale cursors and data drift. Keep source and full diffs available for mismatches, review or investigation. Prove agent context benefit against equally equipped docs users, with all reads available in both arms. [Economics](06-economics.md)
