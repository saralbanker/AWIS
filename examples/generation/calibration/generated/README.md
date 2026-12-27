# Sensor calibration verification

Workflow `maintenance-demo/sensor-calibration@1.0.0` · Go requirements v1 · `experimental-go-fixture-v1`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `normalize` | `Adapter.Normalize`, `NormalizeInput`, `NormalizeOutput` | `Reading` ← `workflow.inputs.reading`, `Sensor` ← `workflow.inputs.sensor` | `pure` |
| `measure` | `Adapter.Measure`, `MeasureInput`, `MeasureOutput` | `Millivolts` ← `steps.normalize.outputs.millivolts`, `Reference` ← `steps.normalize.outputs.reference` | `pure` |
| `certify` | `Adapter.Certify`, `CertifyInput`, `CertifyOutput` | `Delta` ← `steps.measure.outputs.delta`, `Sensor` ← `steps.normalize.outputs.sensor` | `pure` |
| `quarantine` | `Adapter.Quarantine`, `QuarantineInput`, `QuarantineOutput` | `Delta` ← `steps.measure.outputs.delta`, `Sensor` ← `steps.normalize.outputs.sensor` | `pure` |

The application supplies business rules, output values, and error handling.
Effects describe the required adapter behavior. AWIS trusts native adapters.
The application owns any external effects, durable deduplication, and
reconciliation needed for its use case. The generated profile configures one
attempt per step and supplies an in-memory session for fixtures.

## Routing

Starts at `normalize`. Successful terminal steps: `certify`, `quarantine`.

- `normalize` → `measure` on success.
- `measure` → `certify` on success when `steps.measure.outputs.in_range == true`.
- `measure` → `quarantine` on success when `steps.measure.outputs.in_range == false`.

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
