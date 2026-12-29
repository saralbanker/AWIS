# Build and verify a Go workflow

AWIS compiles a reviewed JSON workflow into a Go package. It supplies typed
ports, routing, binding and a local execution session. Your application
supplies the business operations and decides whether the results are right.
You can use the tools directly or with an agent. No AI service is required.

## Quick start

Start in the repository root on `awis-product-completion`. The replay target
is Linux, Go 1.26 with cgo, Git, Bash and Python 3. The dependency download
needs the standard Go module cache or a proxy. Use a trusted checkout and
an existing private workspace. Keep the commands in one Bash session.

```bash
repo=$PWD
work=$(mktemp -d)
go mod download all
go build -o "$work/awis-gen" ./cmd/awis-gen
go build -o "$work/awis" ./cmd/awis
export PATH="$work:$PATH"
awis-gen help
go run ./examples/parcel/cmd/parcel -ref P2 -grams 3501 -decision approve -reviewer Ada
```

Expect `completed` with `release.label` equal to `P2:1025:Ada`. This synthetic
application executes the generated workflow. A new process starts a fresh
session. To keep the tools, copy the two binaries into a directory on PATH.

## Create a package from requirements

Start with the [editorial brief](../../examples/editorial/requirements.md).
Bad slugs must fail, missing rights must put a story on hold, and only a
sponsored, eligible story requires a review signal. Establish these outcomes
before implementing the application. The [JSON](../../examples/editorial/story.json)
expresses validation, rights, sponsorship, a wait and four possible results.

```bash
mkdir "$work/editorial"
cp examples/editorial/story.json "$work/editorial/"
(
  cd "$work/editorial"
  awis-gen inspect -spec story.json -step review
  awis-gen generate -spec story.json -out generated
  cat generated/README.md
)
```

Generation validates the full graph. A fresh package contains
`contracts_gen.go`, `bindings_gen.go`, `host_gen.go`, `compile_gen_test.go`,
`workflow.intent.yaml`, `README.md` and `qualification.json`. The last file
fingerprints the other six. `verify` compares all seven files byte for byte to a new
render and rejects missing, extra or modified entries. The CLI inventory
includes all seven hashes. A digest identifies bytes and confers no approval.

### Integrate the application

Read the generated `Adapter` interface first. The generated package is named
`workflow` regardless of directory name. Alias it when importing. Choose
business providers by reviewing their domain, units, errors and mutation
rules. In the [consumer](../../examples/editorial/testdata/story.go),
`Rights` requires a credit even for staff, and two terminal methods call the
same formatter. No review handler is missing. The application sends the
typed signal through `Session.SignalReview`.

```bash
(
  cd "$work/editorial"
  export GOWORK=off GOTOOLCHAIN=local
  go mod init example.test/editorial
  go mod edit -require=github.com/awis/awis@v0.0.0 -replace="github.com/awis/awis=$repo"
  cp "$repo/go.sum" "$repo"/examples/editorial/testdata/*.go .
  go mod tidy
  go doc ./generated.Adapter
  awis-gen qualify -spec story.json -out generated -app . -test TestEditorialAcceptance
  go test -race -count=1 ./...
)
```

Expect `declared_test_passed`, `handler_executed: true` and 29 passing
tests including the parent. The race run adds separate held-out cases.
For a new application, replace the copied Go source with your own adapter,
entry point and tests. Keep these files outside the generated directory.

### Author your own requirements

Start with the [two-step quote](../../examples/parcel/specs/quote.json).
The first step is the entry. Omitting `routes` builds a chain in step order.
For an explicit graph include every edge. Use the [dispatch example](../../examples/parcel/specs/dispatch.json)
for decisions, parallel work and failure handling. The [reservation](../../examples/reservation/requirements.json)
shows an ordered undo plan.

| Field or rule | Go application schema 2 |
| --- | --- |
| Document | UTF-8 JSON object up to 64 KiB, unique lowercase keys, no nulls, unknown fields or Unicode replacement characters. Each artifact has a 64 KiB ceiling too. |
| Identity | `schema_version: 2`, `namespace`, `id`, `name` (1–100 bytes), complete SemVer `version` (≤32 bytes). Reserve `author-fixture` for fixtures. Use globally distinct workflow IDs in a shared database. |
| Names | Workflow, namespace and step IDs match `[a-z][a-z0-9-]{0,47}`. Reserve step ID `inputs`. Port names use underscores in place of hyphens. Exported Go names must be unique in each scope. |
| Data | Up to 16 workflow inputs. Declare names in `inputs` and optional types in `input_types`. Default string. Up to 16 input and 16 output ports per operation. Output types are `string` and `boolean`. Validate richer values and units in Go. |
| Steps | 1–16 steps including at least one native operation. A native declares `id`, `effect` (`pure`, `simulated`, `extension`), optional input selectors and output types. AWIS trusts the effect declaration. |
| Selectors | `workflow.inputs.grams` or `steps.rate.outputs.cents`. Read only guaranteed successful ancestors. Types are inferred. A failed origin has no available output. |
| Edges | At most 32. Each uses `from` and `to`. Give a normal step one unconditional edge or two edges with `when` on the same local boolean `output`, one `equals: true` and one `equals: false`. Multiple decisions are allowed. |
| Fork and join | 2–4 unconditional successors. Each arm is a nonempty chain of pure concurrency-safe native operations ending at one common all-parent join. No nested forks, arm error routes or merging alternatives. A sibling can run without its result settling. |
| Native policy | `timeout` from 10ms through 1m, default 2s. `max_attempts` from 1 through 5, default 1. Only pure steps can retry. Only returned Go errors (`handler_error`) qualify for immediate retries. A deadline cannot terminate a native goroutine. |
| Failure | One optional `on_error: true` edge from a pure native step with a success path to a dedicated native terminal. It handles terminal errors, including timeouts. The workflow can then complete successfully. |
| Wait | Supply only `id`, `wait_timeout` from 1s through 1m, and nonempty payload `outputs`. Authorize the sender. Signal intake does not guarantee delivery. Keep ticking to observe timeout or cancellation. An expired wait fails the workflow. |
| Undo | Set `compensate: true` on simulated native steps with recorded outputs in a single chain in declaration order. Reserve the `undo-` prefix for each such ID (≤43 bytes before prefix). No branches or error routes in this chain. |

[Schema 1](../../examples/generation/README.md) retains the original profile.
It supports string input selectors, string and boolean results, chains and
binary decisions with one 2s attempt. Full version syntax is now enforced
even if a historical prefix check accepted a malformed suffix. Workflow
versions such as `2.0.0` are independent of the requirements schema.

### Diagnose an unsupported graph

Move an effect into a parallel arm in a disposable copy. Expect
`invalid_graph` identifying fork `lookup` and step `screen`. An unselected
sibling result can be discarded after failure. Keep actual mutations in a
subsequent sequential step and validate the original pure graph again.

```bash
sed 's/"id":"screen", "effect":"pure"/"id":"screen", "effect":"simulated"/' \
  examples/parcel/specs/dispatch.json > "$work/effectful-arm.json"
if awis-gen validate -workspace "$work" -spec effectful-arm.json; then
  echo 'Unexpected acceptance' >&2
  exit 1
fi
awis-gen validate -spec examples/parcel/specs/dispatch.json
```

## Execute, inspect and recover

Use the generated `Open` with a real adapter. `Submit` requires a request
key of 1–128 bytes. Identical inputs under an acknowledged key return the
same instance, even on failure. Changed inputs conflict. The key map and
SQLite session disappear on close. Scope keys to the caller. If a reply can
be lost or a process restarted, own durable admission and reconciliation.

Run one worker. Schema 2 `Drive` ticks until wait, terminal status, an error
or a 96-tick bound. Each tick can advance other instances. Inspect
`state.Status` even when the Go error is nil. Drive again after a signal,
deadline or cancellation. On completion `ReadResult` checks workflow identity
and shape. Exactly one terminal pointer is set. `completed` may mean refused
or unavailable. For other statuses inspect `Instance`, `Events` and
`workflowhost.Failures(events)`. Keep provider messages and traces private.

```bash
go build -o "$work/parcel" ./examples/parcel/cmd/parcel
if "$work/parcel" -grams 0; then echo 'Unexpected acceptance' >&2; exit 1; fi
"$work/parcel" -grams 1
"$work/parcel" -ref unknown
"$work/parcel" -grams 2501 -express -decision cancel -trace
go test -count=1 ./examples/reservation -run '^TestWorkshopReservation$'
```

Zero grams fails at `rate`. One gram yields `P1:375:auto`. An unknown
destination gives two recorded `lookup` failures and a completed
`unavailable` result. The final parcel run cancels a waiting dispatch.
`Cancel` stops forward work without undo. Where a plan exists,
`CancelAndCompensate` requests undo. Unhandled workflow failure after
completion of at least one step also triggers the plan. Undo uses only
recorded eligible outputs, in reverse order, with one native 30s attempt per
undo. Failure stops the plan. Inspect `compensated` or `compensation_failed`
and the original events. The application reconciles uncertain effects.

## Change a version

The [new pricing rule](../../examples/parcel/specs/requirements.md) gives
members 100 cents off quotes. The [guarded change](../../examples/parcel/specs/member.change.json)
adds a boolean and revises only the quoting step. Both versions and dispatch
reuse [BaseRate](../../examples/parcel/providers.go) for grams and cents.

```bash
cp examples/parcel/specs/{quote.json,member.change.json} "$work/"
awis-gen validate -workspace "$work" -spec quote.json
awis-gen evolve -workspace "$work" -spec quote.json -change member.change.json -out member
awis-gen diff -workspace "$work" -base quote.json -spec member/requirements.json
awis-gen verify -workspace "$work" -spec member/requirements.json -out member/generated
diff -r "$work/member" examples/parcel/member
"$work/parcel" -workflow quote -version 1.0.0 -grams 501 -express
"$work/parcel" -workflow quote -version 2.0.0 -grams 501 -express -member
go test -count=1 ./examples/parcel -run '^TestQuoteVersionsShareHost$'
```

Expect `P1:700` and `P1:600`. The last test admits both versions on one host.
Use `requirements_sha256` from validation as `base_sha256`. Even whitespace
changes the guard. Set a distinct `version`. Optional replacements are
`name`, the full `inputs`, `input_types`, whole existing steps in
`replace_steps`, or the complete `routes`. For graph membership, sequence
or schema changes, supply a full new document and use `diff`. Positions
start at zero. Review unchanged operations for changed policy as well.
Keep both original definitions and required handlers available. Rebuild
and requalify both versions. There is no automatic migration.

## Command reference and troubleshooting

Use `awis-gen COMMAND -spec FILE` with relative paths inside
`-workspace DIR` (default current directory). The parent of a destination
must exist. Successful commands emit JSON. Omitting the command preserves
`awis-gen -spec FILE -out DIR` with a plain destination on success. Exit 1
indicates an operation failure and 2 indicates usage errors.

| Command and flags | Result and next action |
| --- | --- |
| `validate` | Check schema, graph and rendering in memory. For `invalid_mapping` check step, field type, selector and availability on the path. |
| `inspect [-step ID]` | Review exact methods, types, selectors, routing and obligations. Omit the filter to see all steps. Inspect local providers using Go documentation and source navigation. |
| `generate -out DIR` | Publish all seven artifacts in one fresh directory. For `already_exists` use a new path, then review differences. |
| `verify -out DIR` | Compare the complete package. On `artifact_mismatch` inspect the reported file and regenerate elsewhere. Keep application code separate. |
| `diff -base OLD` | Compare the new `-spec` with the same workflow identity at another version. Review type, selector, effect, policy and route changes. |
| `evolve -change FILE -out DIR` | Publish self-contained `requirements.json` and `generated/` together. On `stale_base` review the exact previous input before changing the guard. |
| `qualify -out DIR -app DIR -test TestName` | Check the exact inventory and compile test, build the consumer and run one trusted top-level Go test. On failure see the private evidence directory on stderr. |

**Qualification executes local code.** Use one trusted, quiescent Go module
with dependencies prepared. The command disables workspace mode, toolchain
downloads and module proxy access. It clears GOFLAGS. Tests have a 2-minute
limit within a 5-minute operation. Use `.` or a simple relative package
directory, a unique Go test name and deterministic setup. Package setup
runs twice. The no-test control must leave the generated handler uncovered.
The named run must execute it, pass its descendants without skips, use the
same test binary as the control and rebuild identically afterwards.
Requirements bytes and the inventory are rechecked. Keep the reported
directory for raw logs, coverage, binary identities and `report.json`.

A consumer without a normal build dependency on the workflow gets
`fixture_test_passed`. `declared_test_passed` covers the selected test.
Process-wide coverage cannot establish assertion quality or attribute
conditional setup and asynchronous work to a test. Neither result qualifies
host readiness, retained compatibility, recovery or arbitrary application
semantics. Review independent expected outcomes and adverse cases.

## Profiles, architecture and replay

The JSON generator and [Go host](../../workflowhost/README.md) share the
authoring compiler. It resolves exact component and handler references and
emits the existing V1 execution definition. The Execution Core owns ordering,
activation and recovery under [EC-01 through EC-14](../08-engine-hardening/execution-properties.md).
Public `workflowhost.Open` can use a file path. Its caller owns compatibility,
shutdown and worker coordination. The [private managed Linux profile](managed-host.md)
checks retained versions, ownership and recovery separately. Its demonstrated
crash cut is after committed pure invoice validation, before mutation.
This excludes arbitrary retained databases, live waits in managed startup,
distributed workers and exactly-once external effects.

```bash
bash examples/authoring/demo.sh "$work/awis" "$work"
python3 examples/authoring/mcp_development.py "$work/awis"
```

[Fixture authoring](../../examples/authoring/README.md) offers `awis author`
discovery, creation, validation, tests and execution of built-in operations.
The [development MCP tools](chatgpt-mcp.md#reusing-requirements-on-one-private-connection)
can validate, generate and inspect Go packages on an isolated connection.
Use `awis_generate` then `awis_inspect` with the returned reference and
`artifact="step:review"`. Only declared fixtures run remotely. The example
above starts its own stdio process and requires no live tunnel.

For the comprehensive offline workflow replay use a clean checkout and a
non-root Linux account after downloading dependencies. Allow scratch space
for fresh consumers, test binaries, private SQLite databases and logs.

```bash
bash scripts/qualify-workflows.sh /tmp
```

Review the printed directory, `status.tsv` and individual evidence including
skips. This includes parcel evolution and controls, both editorial suites,
simulated undo, the original generation and authoring suites, isolated MCP
and managed invoice recovery. Repository regression gates, the capability
matrix, decisions and verified subjects are in the [completion ledger](completion.md).
Consult the [architecture](unified/02-target-architecture.md),
[roadmap](unified/05-roadmap.md), [preservation record](preservation.md) and
[earlier review](awis-review/README.md) for historical context.
