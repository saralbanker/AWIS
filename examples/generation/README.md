# Go workflow generation with schema 1

For schema 2, typed signals, parallel work and application qualification,
start with the [Go workflow guide](../../docs/workflow-engineering/README.md).

Use Go 1.26 on Linux or macOS. Run these commands from the AWIS repository
root. Go module dependencies must be available in the module cache or through
the normal Go module proxy. No AI account or service is required.

```sh
out=$(mktemp -d examples/generation/review.XXXXXX)
go run ./cmd/awis-gen -spec examples/generation/specs/checkout.json -out "$out/checkout"
go run ./cmd/awis-gen -spec examples/generation/specs/release.json -out "$out/release"
diff -r examples/generation/checkout/generated "$out/checkout"
diff -r examples/generation/release/generated "$out/release"
go build "./$out/..."
go test -count=1 -v ./examples/generation/checkout ./examples/generation/release
```

The two diffs confirm that the fresh packages match the packages used in the
independent executable demonstrations. Remove the temporary review directory
after inspection. Run the full qualification lab with
`bash examples/authoring/qualify.sh /existing/evidence-parent`.

## Package layout

| File | Purpose |
| --- | --- |
| `workflow.intent.yaml` | Authoring graph in JSON syntax accepted by the YAML compiler |
| `contracts_gen.go` | Go input and output types and the application Adapter interface |
| `bindings_gen.go` | Native operation wrappers and exact bindings to the existing compiler |
| `host_gen.go` | In-memory host integration and session-scoped duplicate admission |
| `compile_gen_test.go` | Structural smoke test |
| `qualification.json` | Declared operations, compiled workflow digest and hashes of generated files |
| `README.md` | Package-specific instructions and effect declarations |

The application adapters and independent acceptance tests are next to each
generated package. The checkout adapter uses fixture data for one customer,
two products, inventory, a simulated payment ledger, and an in-memory order
store. It validates multiple cart lines and calculates a USD total in cents.
The release-screening adapter validates a dataset ID and takes one of two
branches based on its supplied classification. Both adapters run inside tests.

## Author a package

Use the checkout or release requirements as a reference. Declare schema
version 1, the workflow identity, a distinct namespace, input names, and
1–16 steps. The first step is the entry point. Omit routes for an ordered chain.
Explicit routes may choose between both outcomes of one boolean output.
Inputs map to a workflow input or a string output from an ancestor. Use
`workflow.inputs.<port>` and `steps.<step>.outputs.<port>`. Boolean outputs
are suitable for conditions. Encode more complex application values as
strings and validate them in the adapter. Mark each step as pure, simulated,
or an extension. The labels describe application intent.

Keep implementations in application-owned Go files. Generate each revision
into a fresh directory, inspect the diff, and select only the generated files
to update. Adjust adapters and acceptance tests if the contracts change.
Generation rejects an existing destination and never edits its files.
The workspace root and its filesystem must be trusted by the caller.

## Checkout recovery boundaries

| Interruption | Supported fixture outcome |
| --- | --- |
| Customer, cart or stock rejection | AWIS stops forward work. No payment or order exists. |
| Simulated decline | The adapter releases the reservation before returning failure. |
| Order write rejected before commit | The adapter voids the simulated charge and releases stock before returning failure. |
| Receipt fails after commit | The order and charge remain. The fixture rebuilds the receipt from the stored order. |
| Same key and identical input in one session | The session returns the original instance, including a failed instance. |
| Same key and changed input in one session | The session rejects the request before submission. |
| Process restarts, submission acknowledgment is lost, or an effect has an ambiguous outcome | The caller needs a durable request ledger and reconciliation policy. |

The fixture rollback paths run in the application adapter. Schema 1
supplies no automatic compensation graph. Its session uses ephemeral SQLite,
an in-memory key map, and one worker. Key retention is the session lifetime.
The application must scope keys to authenticated callers before admitting
requests. Real identity, inventory and payment APIs, transaction boundaries,
late effects, taxes, discounts, currencies, and receipt delivery remain
application work.

## Linux lifecycle qualification

Run `bash examples/generation/qualify-linux.sh /tmp` from the repository root.
It exercises the three clean packages in a separate consumer module. The
calibration demonstration includes worker interruption, SQLite recovery and
regeneration from a revised requirement. See the
[scope, results and regression instructions](evidence/linux-qualification.md).
