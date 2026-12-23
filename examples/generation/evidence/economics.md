# Engineering cost observations

Both checkout implementations run the same eight application cases against
the same typed operation contracts and fixture adapter. The handwritten
baseline uses a synchronous function that calls each operation and stores
completed results by request key. Shared fixtures control differences in
business logic. This measures marginal orchestration work under the same
fixture requirements. It is one implementation by the prototype author, with
the generated contracts available to both paths.

| Observation | Generated checkout | Handwritten checkout |
| --- | --- | --- |
| Commands after source and tool are available | One generation command, then one checkout acceptance command | One checkout acceptance command after writing orchestration |
| Workflow-specific handwritten source | 16 JSON requirement lines and 154 Go adapter lines | 82 Go orchestration lines and the same 154 Go adapter lines |
| Shared types | 81 generated Go contract lines | Imports the same contracts. A from-scratch baseline would need its own contracts or equivalent types. |
| Additional generated source | 421 Go implementation lines and 19 smoke-test lines, plus intent, qualification manifest and instructions | None beyond the shared contracts |
| Warm-cache run | 0.0203 s to generate, 0.5292 s for the selected Go acceptance command | 0.3999 s for the selected Go acceptance command |
| Fixture effects and failures | All eight business cases pass. AWIS records instance identity, step results and terminal history. | All eight business cases pass. The function returns a result with no execution history. |
| Durability | The checkout session and fixture stores disappear on exit. A separate release test proves that the direct Go host can resume pure work on SQLite after a clean reopen. | The in-process function has no restart or durable history support. |

Physical line counts include blank lines and comments. Independent acceptance
tests are excluded from the source counts. The second workflow uses 17
requirement lines and 37 Go adapter lines, and emits 288 Go implementation
lines and 19 smoke-test lines. Both generated packages use the same templates
and library. Command times include process startup. They measure a single
replay and do not estimate engineering speed or execution throughput.
[Command receipts](command-replay.json)

## Initial investment and recurring work

The one-time implementation contains 385 lines of CLI and library Go source
and 228 template lines, plus qualification, test, and documentation work.
The first generator code was written after 16:16:20 UTC and both requirements
first rendered before 16:19:44 UTC on 23 December 2026. Those timestamps bracket
an initial elapsed interval. Research, later hardening, fixture development
and hosted verification are separate work. Active engineering time was not
instrumented for either implementation or for the second package.

The prototype needed a typed-nil validation correction, file-level drift
evidence and two environment corrections for relocated Go caches. A replay
attempt supplied an absolute output path and was rejected. The replay then
used a workspace-relative path. All eight business cases passed on the first
completed joint acceptance run. No correction count from an independently
timed handwritten trial is available.

The version-change drill edited one requirement value. It refused to
replace the customized package, kept its custom Go file byte-identical and
compiled a fresh version in a sibling directory. Actual commands and times
are in the replay receipts. This exercise did not measure human review or
adoption time. A contract change would also require adaptation of affected
Go methods and application tests.

Both paths still require application code for customer data, prices,
inventory, payment, order storage and receipt delivery. A fully durable
comparison needs a shared target for identity, ledger transactions,
restart recovery, reconciliation and operator evidence. The current
comparison supports scoped functional equivalence only.

No model adapter or inference call participated in generation or these
runtime fixtures. The observed application workload used zero AI input
or output tokens and issued no billable AI calls. Development-time assistant
tokens, separate billed usage, context reads and active engineering minutes
were unavailable. There is no measured recurring economic advantage.
