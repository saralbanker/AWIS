# Simulated checkout

Workflow `commerce-demo/checkout@1.0.0` · Go requirements v1 · `experimental-go-fixture-v1`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `validate` | `Adapter.Validate`, `ValidateInput`, `ValidateOutput` | `Cart` ← `workflow.inputs.cart`, `Customer` ← `workflow.inputs.customer`, `Scenario` ← `workflow.inputs.scenario` | `pure` |
| `price` | `Adapter.Price`, `PriceInput`, `PriceOutput` | `Cart` ← `steps.validate.outputs.cart` | `pure` |
| `reserve` | `Adapter.Reserve`, `ReserveInput`, `ReserveOutput` | `Cart` ← `steps.validate.outputs.cart` | `simulated` |
| `pay` | `Adapter.Pay`, `PayInput`, `PayOutput` | `Reservation` ← `steps.reserve.outputs.reservation`, `Scenario` ← `workflow.inputs.scenario`, `Total` ← `steps.price.outputs.total` | `simulated` |
| `persist` | `Adapter.Persist`, `PersistInput`, `PersistOutput` | `Customer` ← `steps.validate.outputs.customer`, `Payment` ← `steps.pay.outputs.payment`, `Reservation` ← `steps.reserve.outputs.reservation`, `Scenario` ← `workflow.inputs.scenario`, `Total` ← `steps.price.outputs.total` | `simulated` |
| `receipt` | `Adapter.Receipt`, `ReceiptInput`, `ReceiptOutput` | `Order` ← `steps.persist.outputs.order`, `Scenario` ← `workflow.inputs.scenario` | `simulated` |

The application supplies business rules, output values, and error handling.
Effects describe the required adapter behavior. AWIS trusts native adapters.
The application owns any external effects, durable deduplication, and
reconciliation needed for its use case. The generated profile configures one
attempt per step and supplies an in-memory session for fixtures.

## Routing

Starts at `validate`. Successful terminal steps: `receipt`.

- `validate` → `price` on success.
- `price` → `reserve` on success.
- `reserve` → `pay` on success.
- `pay` → `persist` on success.
- `persist` → `receipt` on success.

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
