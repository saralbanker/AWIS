# AWIS · Founder architecture review

24 December 2026 · Linux · Investigation complete · No implementation authorization assumed

**Recommendation — authorize one comparison of a concise engineering report against better documentation. Keep a mandatory blueprint, a new compiler and production interfaces deferred.** Plan-driven engineering is worth testing when the plan can be derived from decisions the application already has to make. The available evidence does not show that asking for a larger specification saves work.

## Why the current approach stalls

AWIS owns the graph and much of the Go wiring. A developer still has to establish which code is missing, how to reopen a durable application safely, how to interpret results and which evidence proves the changed workflow is fit to use. The current unit of delivery is a rendered package. The economic unit is an accepted application change.

The two trial paths together saved 973 handwritten application Go lines and added 504 specification lines. Test volume barely changed. Across the paired sessions, repository reads fell by 16 while workspace reads rose by 11. Steps rose from 58 to 69. Combined agent time fell from 530 to 524 seconds. Reported input plus output rose 11.3%, while cache reads fell 10.3%. One unusual cache observation, different implementation strategies and a sample of two workflows limit inference. No billed cost was available. [Reconstruction and token accounting](01-lifecycle.md)

## What the original passes missed

- **A successful workflow can violate the business requirement.** Both invoice applications auto-posted a large valid EUR invoice with a negative converted amount. The correct result fits int64. An intermediate multiplication overflowed. This is a trial application and oracle defect. The generator has no basis to invent the correct monetary policy.
- **A duplicate is not evidence of equality.** The generated-path triage wrapper ignored a registration conflict. A different namespace failed at submission. With the same namespace, ID and version but reversed routing conditions in the stored definition, the app queued a critical security ticket. The unchanged control escalated it. The engine followed the stored definition in both cases. A typed duplicate error by itself would leave that startup defect intact.
- **A graph digest cannot identify the tested system.** Changing an effect classification altered only the README and manifest. The compiled workflow hash stayed equal. Qualification needs separate evidence for application code, policy, build and tests.
- **Maintenance cost can move outside the measured files.** Selected hashes included generated artifacts and excluded an edited shared host. One changed invoice operation still required binding all six methods in a new Go package.

The [evidence index and disposable probes](05-evidence.md) distinguish these results from engine behavior. The nine laboratory lanes, Linux lifecycle, four workspace suites, four independent acceptance runs, seven negative controls and four generation comparisons passed within their stated scope.

## Decision requested

1. **Retain** exact execution and recovery semantics, frozen contracts, authoring compiler, SDK types, workflowhost, existing fixture CLI and MCP boundaries, fresh-directory publication and independent laboratory. Keep the experimental composition branch separate.
2. **Test first** a read-only report over current JSON. Show accepted names, operation contracts, artifact inventory, integration duties, unsupported requests and missing proof. Compare it with the same generator and a concise schema and SDK guide. Require equal acceptance and measure the whole task.
3. **Evaluate separately** a reusable persistent host path with definition comparison before worker startup. Add optional binding, ownership and acceptance references only if the simpler options leave measurable recurring work. Keep business logic, authorization, transaction decisions, effects and adoption under application control.
4. **Defer** a general planner, catalog rollout, new execution features, migration, public CLI/MCP commitments, web work and real effects. No Loop A reopening or Loop B work.

**Next bounded assignment, subject to founder review.** Freeze the independent controls for currency bounds, registration drift and stale evidence. Then compare documentation alone with the derived report on the same Linux generator and an unfamiliar application task. Require unchanged output, actionable failures and independent outcome tests. Stop at the simpler option if the report adds work or hides a failure. This experiment does not require an authored blueprint or host change.

Still missing are production-like integration and unseen maintenance comparisons, reviewer effort, actual provider bills, measured reuse and proof of positive payback. Astra 6.3 High was not selectable in this session. Serving-model identity is unverified. The trial logs label the earlier sessions `gemini-helium-high`.

## Review packet

|Deliverable|Read for|
|---|---|
|[A · Lifecycle](01-lifecycle.md)|Four session paths, phase attribution, necessary work and avoidable effort|
|[B · Register](02-register.md)|44 findings, owners, priorities, verification and EC-01 through EC-14|
|[C, D, E · Architecture](03-architecture.md)|Decision model, example, diagram, alternatives, hypothetical CLI/MCP and change plan|
|[F, G · Roadmap and economic protocol](04-roadmap.md)|Dependencies, gates, controls, payback and rejection criteria|
|[Evidence index](05-evidence.md)|Git provenance, exact paths, tests, transcripts, limits and reproducible counterexamples|

This page is deliverable H. All recommendations remain proposals for founder review.
