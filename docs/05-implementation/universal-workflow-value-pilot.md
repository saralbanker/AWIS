# Universal workflow engineering value pilot

**Recommendation for founder review — retain as experimental.** Reusable
catalogs worked across two domains. Composition provided an early semantic
check and exact dependency evidence. The pilot did not show a recurring
effort advantage over existing AWIS authoring. Keep the interface internal.

## Controlled comparison

The trial starts at prototype commit
`b9b30cc95957527d6d4e9aebf66f59f2be1e2d69`, above the integrated Loop A
commit `7a42ef803db178c8cdb0d3316f354772650aaff5`. Notes and invoices each
have one reusable approved catalog and five workflows. The workflows cover
direct calls, fail-stop sequencing, direct entry at an already normalized
boundary, fixed policy choices, two-way routing and inputs from two
ancestors. Approval pins are in host code. All operation bodies use synthetic
data and process-local computation. [Prototype review](universal-workflow-foundation.md) ·
[Workflow requirements](../../examples/foundation/testdata/pilot/requirements.md)

One fresh CLI session per arm authored all ten workflows, in the same order,
with the same prewritten cases and operation bodies. Existing AWIS received
reusable V1 bindings before timing began. Composition received the approved
catalogs at the same point. The manual arm received the handlers and a call
recorder. Each arm ran one named acceptance command before advancing to the
next workflow. The composition test also built, qualified and verified a
receipt. Every arm passed all 16 functional cases and all ten first
acceptance attempts.

| Creation measure | Manual Go | Existing AWIS | Composition |
| --- | ---: | ---: | ---: |
| First workflow after shared preparation, elapsed s | 13.0 | 21.6 | 11.8 |
| Median elapsed s for the next nine workflows | 10.2 | 9.2 | 10.0 |
| Total elapsed s within the ten workflow stages | 107.4 | 105.6 | 98.0 |
| Whole session elapsed s | 175.0 | 166.8 | 162.5 |
| Shell command calls, excluding measurement markers | 25 | 25 | 25 |
| Calls used to read context | 5 | 15 | 15 |
| Failed acceptance attempts | 0 | 0 | 0 |
| Initial workflow source files | 1 | 10 | 10 |
| Model input tokens, including cached input | 1,058,192 | 1,286,720 | 1,322,254 |
| Cached input tokens | 1,041,679 | 1,261,801 | 1,291,925 |
| Model output tokens | 4,936 | 4,488 | 4,463 |

The elapsed measure runs from the start marker to the first passing
acceptance result. It includes model and tool wait. Whole-session time also
includes setup reads, markers and the closing response. A context read is a
shell call used to display files or search results. Calls can read multiple
files. Token totals come from CLI turn telemetry, including repeated cached
input. Per-workflow tokens, billed cost, principal setup tokens and human
active time are unavailable. The three arms each had one fresh session.
Session variation and fixed order can affect the comparison. One manual
upgrade context read also displayed the start of the following workflow.
The initial shell wrapper ended after the three completed turn events.
All 30 named acceptance results and all three usage records were available.

Shared handler and catalog source preparation took 24 s in one principal
session and included a failed environment check. A separate timed harness
setup is outside this interval. Time for an isolated first-use setup per
arm is unavailable. Manual used no separate catalog. V1 used one shared
Go binding file. Composition used two manifests totaling 176 lines plus
the independent Go approvals. A new composition adds one plan and a common
suite. Its build generates five package files. The pilot reuses the same
prewritten suite for all three arms. Initial authored workflow lines were
106 Go, 201 YAML and 19 JSON. The agent compacted the JSON. The checked-in
format expands it to 432 lines. These counts show formatting and source
maintenance surface. [Per-workflow measurements](../../examples/foundation/testdata/pilot/trial-metrics.json)

## Version change and discovery

The synthetic host approved `review-invoice@1.1.0` alongside 1.0.0. The new
handler keeps the declared semantics and changes the review prefix to
`review-queue:`. Three consumers adopted it as workflow version 1.1.0.
All five new cases passed in each arm. The two unaffected workflows select
no review operation. Publishing both component versions left all five old
invoice packages byte-identical, including their dependency locks. The
updated packages selected only the new review binding. Other locked
dependencies stayed identical. The same executable reproduced the old
receipts and rejected them for the new packages. A rebuilt executable
requires its own receipts. [Release requirements](../../examples/foundation/testdata/pilot/upgrade.md) ·
[Release checks](../../examples/foundation/pilot_release_test.go)

| Upgrade measure for three affected workflows | Manual Go | Existing AWIS | Composition |
| --- | ---: | ---: | ---: |
| Total elapsed s within the three stages | 39.6 | 36.5 | 37.5 |
| Shell command calls, excluding markers | 11 | 13 | 11 |
| Calls used to read context | 5 | 7 | 5 |
| Failed acceptance attempts | 0 | 0 | 0 |
| Workflow source files changed or added | 1 | 3 | 3 |
| Model input tokens, including cached input | 333,028 | 385,728 | 393,909 |
| Cached input tokens | 324,197 | 366,017 | 377,339 |
| Model output tokens | 1,875 | 1,506 | 1,699 |

Shared release preparation took 24 s for both AWIS binding paths, handler and
case setup. That time is outside the table. Both AWIS arms changed the
workflow version and one component reference per consumer. Manual added three
versioned entries. The prepared artifacts preserve the prior selections.

An injected selected-contract change showed the original diagnostic named the
reference but omitted both digests. The example command now reports changed
or missing selected references, including the locked and current digests
where available. An added unselected version yields an empty change list.
In the four-operation invoice catalog, full discovery returned 2,450 bytes.
`list` returned 198 bytes for exact reference selection. `inspect` returned
677 bytes for the selected review operation and its complete declaration.
The commands avoid reading the full declaration set for those two lookup
tasks. The trial authors used the catalog files and examples. No timed
authoring or token saving is attributed to these commands. The drift report
compares declarations and the supplied lock. Build and verify enforce the
independent approval and package checks. [Diagnostic checks](../../examples/foundation/pilot_release_test.go)

The agents repeated explicit input maps and branch wiring. All cases passed
on the first attempt, and the fixed review and hold archive variants share
one small shape. The observed repetition did not justify trialing a separate
pattern syntax. Keep semantic plans explicit in this pilot.

## Verification and economics

Run the existing laboratory and the receipt capture from the repository root.

```sh
bash examples/authoring/qualify.sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 bash examples/foundation/pilot-receipts.sh
```

The laboratory's composition lane includes deterministic rebuilds of the
13 pilot packages, exact selected versions, receipt recomputation and both
invoice routes. A task assignment that receives normalized note text
compiles under V1's string shape check. Composition rejects it on declared
meaning before execution. The receipts cover 21 cases and record the
workflow, package, suite and executable identities. This capture used Go
1.26.5, Linux amd64, `-trimpath` and `-buildvcs=false`. The executable digest
is `1520cda6974dbfb715c4491baba57ee606e3c75cdc1a965a6c2642f7c830ee4f`.
[Captured receipts](../../examples/foundation/testdata/pilot/receipts.jsonl)

The matched comparison covers functional output, fail-stop behavior and
observed step order. The two AWIS paths use the same SQLite engine. The
manual arm calls handlers directly. Composition traces directly exercise
bounded EC-01 order, EC-03 and EC-06 one-attempt bounds, EC-04 terminal
order and failure, EC-05 path and output selection, and EC-13 exact
identity. The existing laboratory supplies crash, rebuild, retry,
cancellation, signal and compensation evidence under the accepted engine
assumptions. Effects and their application guarantees are outside this
pilot. [Execution properties](../08-engine-hardening/execution-properties.md)

Across all ten creation stages, composition was 7.5 s faster than V1 in
aggregate. Its median later workflow was 0.8 s slower. Its three-consumer
upgrade took 0.9 s longer. Creation input tokens increased by about 3%
including cached tokens and 22% excluding cached reads. Creation output
tokens were nearly equal. The trial establishes no positive marginal rate
for a break-even calculation. Even if the 0.75 s per workflow aggregate
difference repeated, every 10 s of additional setup would take about 14
workflows to recover before maintenance. Catalog approval and maintenance
also have a cost. Keep public-interface stabilization deferred.

## Delegation

The CLI accepted a GPT-6.2 Sol High launch for the principal architecture
review. Six fresh GPT-6.1 Terra High launches authored the three creation
arms and the three upgrade arms in isolated checkouts. The coordinating
session prepared the shared fixtures, integrated the source, implemented
the observed diagnostic changes and ran the verification gates. There were
no model substitutions. Runtime model identities, including the
coordinating session, were not independently observable.
