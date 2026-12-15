# Workflow authoring demo

From the repository root, build AWIS and run the demonstration.

```sh
go build -mod=readonly -o /tmp/awis ./cmd/awis
examples/authoring/demo.sh /tmp/awis
```

The script prints the directory containing the generated packages and JSON
evidence. Pass an existing directory as its second argument to choose where
to store the run. Each run creates a fresh child directory.

Use the three main commands directly from the repository root.

```sh
mkdir -p .awis/bundles
/tmp/awis --json author create --intent examples/authoring/review.intent.yaml \
  --out .awis/bundles/review --check
/tmp/awis --json author test .awis/bundles/review \
  --fixture examples/authoring/review-cases.json
/tmp/awis --json author execute .awis/bundles/review --profile fixture \
  --inputs examples/authoring/review-approve.json --request-key review-demo-001
```

Create publishes `intent.yaml`, `workflow.yaml`, and `awis.lock.json` together.
The output parent must exist and the bundle path must be new. Validation is
always enabled. Use `author validate` to recheck an existing bundle.

The test command checks approval, rejection, and signal timeout. Its JSON
includes each terminal result and an ordered trace of event types and step IDs.
The request key correlates one execution with its evidence. Every invocation
opens a fresh in-memory SQLite database, so the key has no cross-run
deduplication semantics.

## Compose a graph

Use `awis --json author discover` to list capabilities and
`awis --json author inspect prepare-request@1.0.0` to inspect an exact version.
Both declarative intents use the same built-in prepare and finalize components.

- [Direct graph](direct.intent.yaml) maps a workflow input through two uses of
  the prepare component and then finalizes.
- [Routed graph](routed.intent.yaml) waits for a boolean fixture signal and uses
  that result to choose between finalize and close.

Declare string inputs and map them from `workflow.inputs` or from a preceding
step's declared output. An outgoing route is either unconditional or covers
both values of a declared boolean output. This profile supports acyclic
graphs with one initial step and one predecessor for each other step.
The catalog contains in-process fixture bindings. A graph selects exact
versions and cannot define its own handlers or subprocesses.

## Use MCP over stdio

Give the harness an existing dedicated output directory. The server accepts
inline intent YAML and fixture JSON. The tool caller supplies a simple bundle
name within that directory. Treat the launcher and the directory owner as
trusted. Use a directory reserved for AWIS fixture bundles.

```sh
mkdir -p .awis/mcp-bundles
/tmp/awis mcp serve --stdio --workspace .awis/mcp-bundles
```

The available tools are `discover`, `inspect`, `create`, `validate`, and
`test`. The server uses MCP stdio protocol version `2025-11-25`. A fixture
test returns the same structured results as `awis --json author test`.

Use the Python stdlib harness to invoke all five MCP tools and compare the
package bytes and structured fixture results with the CLI. It runs the AWIS
stdio server as a local subprocess with an empty environment.

```sh
python3 examples/authoring/mcp_demo.py /tmp/awis
```

The fixture profile accepts up to 16 steps and 16 cases per suite. Each
invocation has a five-second fixture budget. Signal timeouts use a virtual
clock. The workspace requires a filesystem with atomic no-replace directory
rename support. The published platform targets are Linux and macOS.

## Run platform qualification

```sh
bash examples/authoring/qualify.sh
```

Pass an existing directory as the first argument to retain the generated
evidence there. The suite exercises direct and composed routes, approval,
rejection and timeout, deterministic package bytes, and CLI/MCP parity. It
also runs the public Go host scenarios and the engine cases for crash
recovery, cancellation, retries and compensation. JSON and JSONL evidence is
written into the printed directory.

The execution checks write bounded model results to `execution-model.jsonl`,
strict process-exit results to `execution-crash.jsonl`, and strict Loop A
results to `recovery-strict.jsonl`. The suite records each exit code in
`status.tsv` and returns a failure if any check fails. See the
[execution property register](../../docs/08-engine-hardening/execution-properties.md)
for the known counterexamples and their qualification scope.

The invoice scenario binds application-defined inspection, booking, and
review handlers. The artifact scenario writes a temporary file, reopens
SQLite between steps, and checks that both exact workflow versions call their
own publisher. Both live in [workflowhost](../../workflowhost).

For the known failure reproductions, run:

```sh
LA_DEFERRED=1 go test -count=1 -json ./internal/engine -run TestLA
```
