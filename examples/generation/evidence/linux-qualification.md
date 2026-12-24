# Linux workflow generation qualification

## Review decision

The evidence supports a bounded engineering productivity trial on Linux using
controlled Go adapters. Trial readiness depends on the Ubuntu lifecycle and
regression gates for the reviewed commit. Cost savings require measurement
during the trial.

The starting refs were generation `12da7937abe03f7de43fbb6c03b98021e52e7f4d`,
integrated Loop A `7a42ef803db178c8cdb0d3316f354772650aaff5`, and experimental
composition `b1c8e84842e93be601cdaae3201a87c338734174`. The baseline Ubuntu and
docs jobs passed. The macOS job was cancelled.
[Baseline CI](https://github.com/saralbanker/AWIS/actions/runs/51381741268)

## Reproduce

From the repository root on Linux with Go 1.26, Git, Bash and a C compiler
for the Go race detector, run these commands. Use an existing evidence
directory as the optional argument. The suites create new directories and
print their paths.

```sh
bash examples/generation/qualify-linux.sh /tmp
bash examples/authoring/qualify.sh /tmp
make verify
make integration
bash scripts/docs-lint.sh
```

The Linux suite downloads normal Go dependencies during setup. Generation,
build and acceptance then run with the module proxy off and the standard
OpenAI and Anthropic API key variables unset. It builds the real CLI and
generates packages in a standalone consumer module with `GOWORK=off`.
The local module replacement binds that consumer to the checkout under test.
Its `run.log` contains the Git SHA, toolchain, test output and expected
failure diagnostics. It also keeps the generated and revised packages for
inspection. The existing lab records command output, JSONL events and exit
codes. The Ubuntu CI lifecycle step runs the same Linux suite and records
the checkout SHA in its log.
[Generation branch CI](https://github.com/saralbanker/AWIS/actions/workflows/ci.yml?query=branch%3Amulti-file-workflow-generation-foundation)

## Verified scope and limits

| Capability | Evidence and boundary |
| --- | --- |
| Generate and build | Fresh CLI output for checkout, dataset release and calibration matches a repeat run and the checked-in fixtures. All three build as independent Go packages with the module workspace disabled. |
| Reject invalid requirements and paths | Negative controls check duplicate fields, invalid types and routes, unsupported retry fields, linked and traversing paths, occupied targets and rejected specs that leave no package. Two publishers to one target produce one complete result. Use a trusted workspace. |
| Integrate | Go checks the Adapter interface and field types. The generated source supplies bindings and identifies operations that the application must implement. Compilation proves type compatibility. Acceptance checks business behavior. |
| Execute and contain failure | Checkout checks stock, simulated charge and order state at each failure boundary. Dataset screening checks both routes and rejection. Calibration checks numeric data flow, both terminal records and a malformed reading that fails before measurement. |
| Persist and recover | Dataset release recovers after a clean SQLite reopen. Calibration survives worker SIGKILL after normalization committed, with the same three-event prefix, one start per visited step and exact version selection. Use the direct host, one worker per database, and the exact bindings. Generated sessions are ephemeral. |
| Admit duplicates | Eight concurrent submissions of one key and input get one instance. A changed input conflicts. Checkout checks reuse of a failed instance. The ledger lasts for one live session and applies to acknowledged submissions. |
| Version and regenerate | The host rejects absent versions and changed definitions at an existing version. Regenerate into a fresh directory and replace only reviewed generated files. Calibration v2 changes the data source for the reference value. A stale adapter fails at compile time if its input field disappears. |
| Retry and compensation | Generated operations get one attempt. Checkout performs fixture rollback and receipt reconstruction in application code. Runtime retry, compensation, signal waits and in-flight crash cuts retain their established Loop A evidence. |
| Outside the qualification | Durable request deduplication, automatic migration of in-flight instances, multiple workers per database, real effects, ambiguous effect reconciliation, and generated retry or compensation graphs require additional design or application code. Production MCP generation, other platforms and productivity savings are outside this trial decision. |

## Calibration demonstration and recovery receipt

The synthetic maintenance bench normalizes a millivolt reading, computes the
signed difference from a reference and routes to certificate or quarantine
using a five-millivolt tolerance. For sensor `S-42` and reading `1004`, v1 uses
the fixture reference `1000` and stores `certified:S-42:4`. Version 2 uses the
supplied reference `990` and stores `quarantined:S-42:14`. Each version was
interrupted at the same durable boundary and recovered its own registered
definition. The result is the terminal record in the SQLite projection.
The suite compares both application Go files byte for byte across regeneration.
A second v2 control renames the measurement port to `target`. Its generated
package builds and its existing application fails with `input.Reference undefined`.

## Defect register

| Class | Observation | Status |
| --- | --- | --- |
| Critical, High, Medium, Low | No reproducible generator or runtime defect found in the exercised paths. A bounded Terra Medium source review also found no general generator defect. | No product fix required for this qualification. |
| Unsupported capability | Persistent duplicate admission and effect reconciliation across process loss. | Application responsibility. Seek founder authorization before adding a runtime guarantee. |
| Unsupported capability | Retry, compensation, signals and version migration in generated packages. | Deferred. Existing runtime regression evidence remains applicable inside the Loop A scope. |

The principal model and its effort setting are controlled by the host session.
The delegation requested Terra Medium. Serving model identity was not
independently attested. The investigation required no escalation.

## Regression basis and next assignment

The existing nine-lane laboratory covers CLI and MCP authoring paths, host
and SDK contracts, and Loop A regressions. The prior
[EC-01 through EC-14 coverage map](qualification.md#property-coverage)
defines the division between generated acceptance and runtime verification.
The new calibration checks add durable-prefix and version evidence to
EC-01, EC-02, EC-03, EC-05, EC-09 and EC-13 within the stated cut. Coverage
for the other properties retains the limits in that map.

After founder review, run a paired Linux productivity trial with controlled
adapters. Use the same acceptance criteria for manual and generated paths.
Measure elapsed engineering time, review and rework time, and defects across
initial integration and a requirements change.
