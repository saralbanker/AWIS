# Compose and qualify a synthetic application workflow

This experimental Go command reads local JSON contracts and generates a native
AWIS package. It runs only the synthetic fixture bindings compiled into the
command. Use the existing AWIS CLI and MCP tools for their built-in catalogs.

From the repository root, build the command and create a fresh workspace.

```sh
work=$(mktemp -d)
go build -mod=readonly -o "$work/foundation" ./examples/foundation
cp examples/foundation/testdata/notes/{manifest,plan,suite}.json "$work/"
"$work/foundation" -workspace "$work" discover manifest.json
"$work/foundation" -workspace "$work" build manifest.json plan.json package
"$work/foundation" -workspace "$work" qualify manifest.json plan.json package suite.json > "$work/receipt.json"
"$work/foundation" -workspace "$work" verify manifest.json plan.json package suite.json receipt.json
```

An agent can start with the discovery JSON and the [note plan](testdata/notes/plan.json).
Select exact references. Connect required string ports with the same meaning.
Map values from a workflow input or a step on the current path. A boolean
output can select two routes that cover both values. Every step except the
initial step has one predecessor. Components must already have locally
approved bindings. Build reports a machine-readable diagnostic for each
rejected request.

| Diagnostic | Action |
| --- | --- |
| `unresolved_component` | Select an exact reference returned by discovery. |
| `semantic_mismatch` | Select a matching port or ask the application to supply an explicit conversion operation. |
| `untrusted_component` | Have the application owner review the contract digest and handler binding. |
| `invalid_graph` | Check reachability, predecessors and the two boolean outcomes. |
| `invalid_mapping` | Check the required inputs, declared output types and ancestor path. |
| `incomplete_coverage` | Add a successful case for each final step. |
| `qualification_mismatch` | Compare expected status, path, observations and output with the fixture behavior. |
| `evidence_mismatch` | Regenerate the receipt with the selected package, suite and executable. |

The package contains the semantic composition, the compiler intent and
workflow YAML, the existing AWIS lock and the semantic lock. Verification
regenerates the package with the original plan and approved application
catalog. Qualification compares ordered events, checks attempts, checks
output shapes and expected final values, and can check named intermediate
input and output values. Receipts contain identity digests, case statuses,
and ordered event types and step IDs.

Run the laboratory from the repository root. Its composition lane writes
the package and receipt for each example to the printed evidence directory.

```sh
bash examples/authoring/qualify.sh
```

The [architecture review](../../docs/05-implementation/universal-workflow-foundation.md)
covers the scope, alternatives, engineering measurements and approval decisions.
