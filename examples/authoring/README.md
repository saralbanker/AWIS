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

Use the installed Codex harness to discover all five tools, invoke them, and
compare the package bytes and fixture results with the CLI. The demo uses an
ephemeral Codex thread and sends no model request.

```sh
python3 examples/authoring/mcp_demo.py /tmp/awis
```

The fixture profile accepts up to 16 steps and 16 cases per suite. Each
invocation has a five-second fixture budget. Signal timeouts use a virtual
clock. The workspace requires a filesystem with atomic no-replace directory
rename support. The published platform targets are Linux and macOS.
