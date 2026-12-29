# Parcel dispatch

Workflow `parcel-demo/parcel-dispatch@1.0.0` · Go requirements v2 · `experimental-go-application-v2`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `lookup` | `Adapter.Lookup`, `LookupInput`, `LookupOutput` | `Reference` ← `workflow.inputs.reference` | `pure` |
| `rate` | `Adapter.Rate`, `RateInput`, `RateOutput` | `Express` ← `workflow.inputs.express`, `Grams` ← `workflow.inputs.grams` | `pure` |
| `screen` | `Adapter.Screen`, `ScreenInput`, `ScreenOutput` | `Zone` ← `steps.lookup.outputs.zone` | `pure` |
| `combine` | `Adapter.Combine`, `CombineInput`, `CombineOutput` | `Cents` ← `steps.rate.outputs.cents`, `Permitted` ← `steps.screen.outputs.permitted`, `Remote` ← `steps.screen.outputs.remote` | `pure` |
| `decide` | `Adapter.Decide`, `DecideInput`, `DecideOutput` | `Total` ← `steps.combine.outputs.total` | `pure` |
| `review` | `Session.SignalReview`, `ReviewOutput` | Application supplies payload | Wait up to `1s` |
| `release` | `Adapter.Release`, `ReleaseInput`, `ReleaseOutput` | `Approved` ← `steps.review.outputs.approved`, `Reference` ← `workflow.inputs.reference`, `Reviewer` ← `steps.review.outputs.reviewer`, `Total` ← `steps.combine.outputs.total` | `simulated` |
| `decline` | `Adapter.Decline`, `DeclineInput`, `DeclineOutput` | `Reviewer` ← `steps.review.outputs.reviewer` | `pure` |
| `automatic` | `Adapter.Automatic`, `AutomaticInput`, `AutomaticOutput` | `Reference` ← `workflow.inputs.reference`, `Total` ← `steps.combine.outputs.total` | `simulated` |
| `blocked` | `Adapter.Blocked`, `BlockedInput`, `BlockedOutput` | None | `pure` |
| `unavailable` | `Adapter.Unavailable`, `UnavailableInput`, `UnavailableOutput` | `Reference` ← `workflow.inputs.reference` | `pure` |

The application supplies business rules, output values, and error handling.
Effects describe the required adapter behavior. AWIS trusts native adapters.
The application owns any external effects, durable deduplication, and
reconciliation needed for its use case. Use one worker. All parallel arms
must be concurrency-safe and pure. A sibling may execute without its result
being settled if another branch fails. A native deadline does not kill the
underlying goroutine. A wait timeout fails the instance. Authorize signal
senders in the application before calling a typed signal method.

| Native step | Deadline | Maximum attempts |
| --- | --- | --- |
| `lookup` | `250ms` | 2 |
| `rate` | `2s` | 1 |
| `screen` | `2s` | 1 |
| `combine` | `2s` | 1 |
| `decide` | `2s` | 1 |
| `release` | `2s` | 1 |
| `decline` | `2s` | 1 |
| `automatic` | `2s` | 1 |
| `blocked` | `2s` | 1 |
| `unavailable` | `2s` | 1 |

Only returned Go errors (`handler_error`) qualify for immediate retries when
the limit exceeds one. Failure routes handle terminal step errors, including
timeouts. A successful error target can complete the instance. Inspect its
terminal output and events to distinguish a handled failure.

## Routing

Starts at `lookup`. Successful terminal steps: `release`, `decline`, `automatic`, `blocked`, `unavailable`.

- `lookup` → `rate` on success.
- `lookup` → `screen` on success.
- `lookup` → `unavailable` on terminal failure.
- `rate` → `combine` on success.
- `screen` → `combine` on success.
- `combine` → `decide` on success when `steps.combine.outputs.allowed == true`.
- `combine` → `blocked` on success when `steps.combine.outputs.allowed == false`.
- `decide` → `review` on success when `steps.decide.outputs.review == true`.
- `decide` → `automatic` on success when `steps.decide.outputs.review == false`.
- `review` → `release` on success when `steps.review.outputs.approved == true`.
- `review` → `decline` on success when `steps.review.outputs.approved == false`.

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
- For an in-memory session, `Drive(ctx, id)` returns on wait or terminal
  status. Inspect the status even when the Go error is nil. Call it again
  after a signal, a `Cancel(ctx, id, reason)` request or a wait deadline.
  Every tick can advance other instances. Cancellation does not undo effects.
- On completion, call `ReadResult(instance)`. Check the single non-nil result
  field `Release` `Decline` `Automatic` `Blocked` `Unavailable`. The instance also exposes
  `DefinitionID`, `DefinitionVersion`, `CurrentSteps` and `Variables`.
  Use `Events` for failures and the order of recorded attempts.
- [qualification.json](qualification.json) records generation fingerprints.
  Use application test results as evidence of application behavior.

Generate into a fresh directory and review differences before updating
generated files. Keep the adapter and its tests in separate files.
