# Where the engineering work went

[Decision](README.md) · [Sources and replay](05-evidence.md) · [Risks](02-register.md)

**Finding.** The trial purchased less graph plumbing. It still paid for a consumer API, two host lifetimes, domain validation, state, error interpretation and proof. It also paid to translate a complete brief into another representation, learn its conventions, and connect the generated package. The evidence supports this mechanism. It cannot assign a causal time saving to any individual fix.

## Starting position

The coordinator wrote both requirements and change requests together, copied identical briefs to both arms, built the generator, and specified exported Go types, admission, success, failure and restart outcomes. Both workflows have six operations, a single boolean decision, a first pure step and simulated mutations. All four agents could see v2 before implementing v1. They had unusually detailed requirements, yet no common application adapter. They also wrote their own tests. Thus planning from an incomplete business request, use of an established service, switching developers and a surprise maintenance request all remain open questions. See T1–T4 and C in the [index](05-evidence.md).

## Reconstructed paths

The ranges below are physical lines in the short JSONL transcripts. They identify tool actions. They do not rely on private reasoning. H means handwritten AWIS-hosted. G means generated.

|Path|How the agent got to v1|What went wrong and what changed|
|---|---|---|
|A1 · ticket H|2–33 read requirements, workflow schema, DSL, event log, host, SDK and examples. 36–41 wrote types, classification and SLA rules, workflow, host and tests.|43–63 offline checksum failure, invalid graph ID, internal compiler lookup, rewrite using SDK builder and duration fix. 65–73 edited business logic, workflow, host and tests for VIP. 75–81 checked counts and reported. The final builder masks a failed initial graph path.|
|A2 · ticket G|2–25 read examples including generated calibration code, host and SDK. 29–45 wrote spec, investigated the ID rejection, edited twice and created missing parent. 47–60 read four emitted files, queried SDK then core fields, wrote shared state, adapter, persistent host and tests.|63–76 checksum retry, duplicate registration on reopen, fixture text correction and hash baseline. “download” contains “down” under this spec. 78–88 wrote v2 spec, generated sibling, read contracts, wrote adapter and tests, edited shared host, built and compared hashes. 90–94 reported.|
|B2 · invoice H|2–44 searched for graph intent and event payload layout, read SDK, fixtures and internal event source. 46–56 wrote store guard, policy, inline graph and handlers, host and crash tests. Corrected helpers.|58–73 checksum and ID failures. Looked up graph validation and rewrote v1 graph with hyphenated IDs, mapping back for inspection. 75–82 added discount workflow, edited host and crash helper, tested both. 84–90 checked API and reported.|
|B1 · invoice G|2–14 reviewed generation examples, adapter and tests. 19–34 wrote JSON, tried to repair IDs, rewrote spec after an edit mismatch, created missing parent. 36–57 opened six emitted files including intent, read SDK and host tests, wrote types, adapter, session, host, temporary v2 hook and tests.|59–73 checksum and compile failures. Used SDK then core docs to correct instance fields, status and raw event payload. 75–87 hashed selected files, added discount spec, compared contracts, replaced hook with v2 implementation and tested. 89–95 counted lines and reported.|

The coordinator created acceptance tests during wave one and corrected W1 after running them, including fixture reuse and step spelling (C 59, 77–96, T3). Independent tests use the same final suite across each pair. The worker-kill checks are workspace tests. The independent suites check reopen and versions, without independently killing workers. D4 exercises direct registration or a helper and checks for an error. It cannot establish equality checking at startup.

## Measurements

Per-session counters recomputed from `PLANNER_RESPONSE` records. Input is the reported `input_tokens` field, separate from cache reads. Seconds span the first to last transcript timestamp and include reporting. Reads count explicit `read_file` calls only. Source counts exclude tests, whitespace is counted. See T2 and T3.

|Path|Seconds|Steps / tools|Repo + workspace reads|Input|Cache reads|Output|App Go + spec lines|Test Go lines|
|---|---:|---:|---:|---:|---:|---:|---:|---:|
|A1|273|28 / 51|22 + 2|138,626|1,969,818|49,366|1,298 + 0|887|
|A2|259|34 / 59|19 + 7|196,837|1,844,880|51,001|804 + 282|954|
|B2|257|30 / 59|29 + 2|152,973|2,227,373|55,189|1,380 + 0|1,062|
|B1|265|35 / 59|16 + 8|141,768|1,920,189|51,143|901 + 222|998|

**Paired totals.** H → G took 530 → 524 agent-seconds, 58 → 69 steps, 110 → 118 tool calls, 51 → 35 repository reads and 4 → 15 workspace reads. The net explicit read reduction was only five. Command output, diffs, prompt replay and file size escape that count. Input plus output rose 396,154 → 440,749 (+11.3%). Cache reads fell 4,197,191 → 3,765,069 (−10.3%). Output fell 104,555 → 102,144 (−2.3%). All three counters summed fell 4,593,345 → 4,205,818. None yields a bill. The concurrent waves make summed seconds different from calendar time.

### Attribution by observed activity

These are review classifications of contiguous response windows. The table charges a response to the activity it initiated, including its whole context. Results of a read often arrive in the next window. The columns measure consumption during work, never the token size of a particular file or thought. Discovery includes requirements and planning. Implementation includes integration and self-tests because tools wrote multiple files together. Change includes requalification. Report includes final checks. Corrections during specification or implementation stay there.

|Path|Activity|Response ordinal|JSONL lines of responses|Input|Cache reads|Output|
|---|---|---|---|---:|---:|---:|
| A1 | Discovery | 1–7 | 2–33 | 51286 | 186993 | 2203 |
| A1 | Implement | 8–9 | 36–41 | 18783 | 99388 | 24595 |
| A1 | Verify+repair | 10–20 | 43–63 | 38195 | 864772 | 7305 |
| A1 | Change | 21–24 | 65–73 | 14501 | 384879 | 10305 |
| A1 | Report | 25–28 | 75–81 | 15861 | 433786 | 4958 |
| A2 | Discovery | 1–6 | 2–25 | 34889 | 99357 | 2272 |
| A2 | Spec+render | 7–14 | 29–45 | 21954 | 297146 | 7517 |
| A2 | Implement | 15–19 | 47–60 | 77741 | 196987 | 20110 |
| A2 | Verify+repair | 20–26 | 63–76 | 28132 | 527598 | 2952 |
| A2 | Change | 27–31 | 78–88 | 20154 | 428035 | 9891 |
| A2 | Report | 32–34 | 90–94 | 13967 | 295757 | 8259 |
| B2 | Discovery | 1–11 | 2–44 | 65189 | 404550 | 4348 |
| B2 | Implement | 12–15 | 46–56 | 33184 | 286352 | 28233 |
| B2 | Verify+repair | 16–23 | 58–73 | 22945 | 729836 | 7418 |
| B2 | Change | 24–26 | 75–82 | 18766 | 323309 | 11079 |
| B2 | Report | 27–30 | 84–90 | 12889 | 483326 | 4111 |
| B1 | Discovery | 1–3 | 2–14 | 20388 | 29926 | 1062 |
| B1 | Spec+render | 4–11 | 19–34 | 26335 | 231328 | 7771 |
| B1 | Implement | 12–18 | 36–57 | 29976 | 290969 | 22290 |
| B1 | Verify+repair | 19–25 | 59–73 | 23393 | 485186 | 2723 |
| B1 | Change | 26–31 | 75–87 | 24578 | 488866 | 10344 |
| B1 | Report | 32–35 | 89–95 | 17098 | 393914 | 6953 |

**What explains the small net change**

1. **Translation consumed much of the writing gain.** G saved 973 application Go lines. JSON added 504. Even this understates rewrites. The G v1 spec and render windows consumed 15,288 output tokens, including edits and retries. The H implementation windows used 52,828 output tokens against G's 42,400. H also paid more in verification and repair (14,723 versus 5,675 output). These are descriptive windows with different mixes of work. Removing retries alone cannot be valued by subtracting their full contexts.
2. **Verification persisted.** Self-test lines were 1,949 H and 1,952 G. The six-step interfaces did not decide how to observe a durable prefix, prevent a second mutation, release a reservation or retain a posted journal. Nearly identical test volume is reasonable. A useful tool should eliminate repeated harness setup while keeping independent business oracles.
3. **Reporting and cache behavior matter.** G final windows used 15,212 output tokens versus H's 9,069. A2 line 56 alone recorded 57,060 input and zero cache reads between lines 54 and 60 with 51,866 and 57,058 cached. This is the only noninitial zero-cache response in these four runs. It is comparable to W1's 58,211 input increase. Its cause and alternative bill are unknown. Do not discard it or attribute it all to source reading. The coordinator incurred another 180,944 input, 2,393,856 cache reads and 76,349 output across preparation, supervision, checks and reporting. Those costs cannot all be assigned to one arm.
4. **Change remains coupled.** Reported change intervals are 58 → 34 seconds for tickets and 46 → 50 for invoices. A2's phase clock excludes the gap between v1 pass and v2 start. Timestamps are agent milestones. Both changes were visible up front. W2 changed one step contract but still needed six v2 methods. Versioned packages define distinct named Go types. The business helpers were reusable, the method signatures were package-specific.
5. **Preservation has a denominator.** A2 lines 76 and 88 hashed one spec, three application/test files and seven generated files. The shared `persistent.go` was edited at 84 and excluded. B1 lines 75 and 87 hashed five application/test files and seven generated files, excluding the temporary stub removed at 83. The counts 11 and 12 include generated output. They support selected-file preservation. They do not establish zero integration edits. Fresh publication itself preserved the old package in replay.

|Keep human or application judgment|Remove repeated technical discovery where possible|
|---|---|
|Define substring precedence, VIP override, time normalization, currency, rounding, budget invariants and post-commit behavior.|Derive accepted names, exact port paths and Go selectors, show invalid names together, map logical names explicitly.|
|Choose repositories, authentication scope, transaction and effect keys, operational owner and rollback limits.|Supply checked host assembly, immutable registration comparison, version inventory, instance and event access examples.|
|Review changed adapters, business fixtures, safety boundaries and unexplained generated diffs.|Report dependency and output changes, verify source and build identities, run approved checks and point to failed assertions.|

**Evidence limits.** A1 used the builder after the failed graph attempt. B1 searched public docs and adjusted IDs without reading internal generator source. Treat the defect register's broad “all” characterizations with care. H used 5 s step timeouts (A1 `triage/workflow.go:271`, B2 `invoice/workflow_v1.go:115`) versus G’s fixed 2 s. The trial does not establish equivalence under slow dependencies. Different handwritten techniques and implementations, offline checksum setup, parallel execution and agent reporting confound the comparison. No recorded split isolates pure planning, business implementation, host integration, time spent waiting or human review. Further detail would require new instrumentation.
