# Prototype qualification

The lab on the prototype worktree passed all nine lanes on 23 December 2026
with Go 1.26.5 on Linux. Its new generation lane ran with `GOPROXY=off`.
The existing CLI and MCP authoring demonstrations passed through their normal
entry points. SDK and storage contract tests, tagged integration tests,
docs-lint and the targeted generator race checks passed.

| Evidence | Result |
| --- | --- |
| Strict Loop A selection | 167 top-level passes |
| Forward crash cuts and stranded-start variants | 48 child-test passes across three uncached runs |
| Seed 120207 failure-route matrix | 88 leaf scenarios passed |
| Generator and demonstration tests | 10 top-level passes and 35 subtest passes |
| Fresh output | Both CLI generations built and matched checked-in packages byte for byte |
| External Go consumer | A separate module imported the generated release package and AWIS using a local module replacement. With `GOWORK=off` and `GOPROXY=off`, it built and printed `dataset-release completed map[manifest:DS-0001]` after normal Go dependency setup. |
| Independent probes | A separate agent reproduced deterministic CLI output, rejection of an existing destination, and rejection of traversal and symlinked output. Its findings prompted typed-nil rejection and file hashes. |

The broad engine lane disables deferred tests and reports eight skips. Six
contention tests ran under the strict selector. The other two are subprocess
worker entry points exercised through parent tests. The qualification record
reports named Go tests separately from package results. Route matrix leaf
counts exclude the four scenario grouping nodes.
[Lane results and raw stdout hashes](qualification.tsv)
[Generator and demo test results](generation-tests.tsv)

The lab writes the original JSONL events, command output and error streams
when reproduced. This run stored them under
`../generation-evidence/awis-qualification.5mpcIr` relative to the worktree.
The three-run crash receipt is in the adjacent `strict-crash-three.jsonl`.
The external consumer's Go dependencies were fetched during setup because the
initial cache lacked some dependency test modules.

## Property coverage

All EC identifiers retain the original scope in the
[execution property register](../../../docs/08-engine-hardening/execution-properties.md).
The prototype changes generated source and adds tests. The existing lab
supplies evidence for the unchanged mechanisms across the original schedules.

| Property | Added prototype evidence and boundary |
| --- | --- |
| EC-01, EC-02 | Checkout asserts increasing sequences and an unchanged failed history. The release workflow preserves the committed prefix and resumes after a clean SQLite reopen. Offline reconstruction remains covered by the runtime lab. |
| EC-03 | Checkout expects one start per step and no additional admissions for an acknowledged duplicate. Claim and crash fences are covered by the runtime lab. |
| EC-04 | Checkout asserts terminal failure, no later forward step and stable history after another instance completes. Cancellation arbitration stays in the lab. |
| EC-05 | The dataset screen selects the expected branch, and invalid input reaches neither branch. Joins and parallel graphs are outside this generation profile. |
| EC-06, EC-07 | The generated profile uses one attempt and fails forward on handler error. Retry and conditional error-route recovery stay in the lab. |
| EC-08 | Signal delivery stays in the lab. Generated packages have no signal waits. |
| EC-09, EC-10 | A completed release step survives a clean reopen. Crash-window cache settlement and recovery budgets stay in the lab. |
| EC-11 | Checkout observes fixture release and void boundaries and order retention after a receipt failure. Automatic undo, retries and crash ambiguity stay in the lab and are outside the generated package profile. |
| EC-12 | Checkout asserts simulated effect counts and outcomes. An acknowledged duplicate shares the same session instance. External effects, acknowledgment loss, process loss and cross-session idempotency need application-owned evidence. |
| EC-13 | Exact workflow identity and wrong-namespace rejection are observed with generated release artifacts; SQLite reopen retains the selected version. |
| EC-14 | A later checkout executes after a failed checkout. In-flight cancellation and shutdown stay in the lab. |

Separate negative controls cover unsupported requirements, duplicate fields,
wrong input types, cross-branch mappings, incomplete branches, invalid
paths, linked paths, concurrent publication and preservation of custom files.
The generated compile smoke test alone makes no claim about business behavior.

## Operating record

The active assistant could request Terra High using the
`gpt-6.1-terra` model and `high` reasoning setting for the lab investigation
and independent generation probes. The session exposes no control for
changing the principal to Sol High and no independent serving-model
attestation. Model identities and development billing remain unverified.
