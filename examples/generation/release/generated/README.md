# Dataset release screening

Workflow `research-demo/dataset-release@1.0.0` · Go requirements v1 · `experimental-go-fixture-v1`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `screen` | `Adapter.Screen`, `ScreenInput`, `ScreenOutput` | `Classification` ← `workflow.inputs.classification`, `Dataset` ← `workflow.inputs.dataset` | `pure` |
| `manifest` | `Adapter.Manifest`, `ManifestInput`, `ManifestOutput` | `Dataset` ← `steps.screen.outputs.dataset` | `pure` |
| `hold` | `Adapter.Hold`, `HoldInput`, `HoldOutput` | `Dataset` ← `steps.screen.outputs.dataset` | `pure` |

The application supplies business rules, output values, and error handling.
Effects describe the required adapter behavior. AWIS trusts native adapters.
The application owns any external effects, durable deduplication, and
reconciliation needed for its use case. The generated profile configures one
attempt per step and supplies an in-memory session for fixtures.

## Routing

Starts at `screen`. Successful terminal steps: `manifest`, `hold`.

- `screen` → `manifest` on success when `steps.screen.outputs.publishable == true`.
- `screen` → `hold` on success when `steps.screen.outputs.publishable == false`.

## Verify

- Use Go 1.26 or newer and a module that resolves `github.com/awis/awis` to
  a compatible AWIS checkout. Resolve its Go dependencies.
- From this generated package directory, run
  `go test . -run '^TestGeneratedDefinitionCompiles$'` to check the generated
  definition and bindings.
- From the application module, run `go test ./...` with application tests for
  adapter behavior, errors, and each applicable route. For in-memory tests,
  pass the adapter to `Open`, call `Submit` with a request key and `Inputs`,
  drive `Tick` from one worker, and check `Instance` or `Events`. Close the
  session when done. Use `Compile` for direct Go host integration.
- [qualification.json](qualification.json) records generation fingerprints.
  Use application test results as evidence of application behavior.

Generate into a fresh directory and review differences before updating
generated files. Keep the adapter and its tests in separate files.
