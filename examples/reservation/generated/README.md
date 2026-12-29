# Workshop reservation

Workflow `reservation-demo/workshop-reservation@1.0.0` · Go requirements v2 · `experimental-go-application-v2`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `hold-seat` | `Adapter.HoldSeat`, `HoldSeatInput`, `HoldSeatOutput` | `Guest` ← `workflow.inputs.guest` | `simulated` |
| `lock-voucher` | `Adapter.LockVoucher`, `LockVoucherInput`, `LockVoucherOutput` | `Seat` ← `steps.hold-seat.outputs.seat`, `Voucher` ← `workflow.inputs.voucher` | `simulated` |
| `consent` | `Session.SignalConsent`, `ConsentOutput` | Application supplies payload | Wait up to `10s` |
| `confirm` | `Adapter.Confirm`, `ConfirmInput`, `ConfirmOutput` | `Approved` ← `steps.consent.outputs.approved`, `Receipt` ← `steps.lock-voucher.outputs.receipt` | `pure` |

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
| `hold-seat` | `2s` | 1 |
| `lock-voucher` | `2s` | 1 |
| `confirm` | `2s` | 1 |

Only returned Go errors (`handler_error`) qualify for immediate retries when
the limit exceeds one. Failure routes handle terminal step errors, including
timeouts. A successful error target can complete the instance. Inspect its
terminal output and events to distinguish a handled failure.

## Simulated compensation

On workflow failure or a `CancelAndCompensate` request the engine considers
completed operations in reverse plan order. Implement these methods in the
application. Each takes the recorded output of its own forward operation.

- `Adapter.UndoHoldSeat(sdk.StepContext, HoldSeatOutput) error` for `hold-seat`.
- `Adapter.UndoLockVoucher(sdk.StepContext, LockVoucherOutput) error` for `lock-voucher`.

One undo attempt uses the native 30s default. An undo error stops the plan.
Inspect the original failure and `compensated` or `compensation_failed` state.
An operation that failed before recording completion is ineligible. The
application owns partial, late or uncertain effects and reconciliation.
A handled business refusal is not a workflow failure.

## Routing

Starts at `hold-seat`. Successful terminal steps: `confirm`.

- `hold-seat` → `lock-voucher` on success.
- `lock-voucher` → `consent` on success.
- `consent` → `confirm` on success.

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
  Every tick can advance other instances. Plain `Cancel` never requests undo.
- On completion, call `ReadResult(instance)`. Check the single non-nil result
  field `Confirm`. The instance also exposes
  `DefinitionID`, `DefinitionVersion`, `CurrentSteps` and `Variables`.
  Use `Events` for failures and the order of recorded attempts.
- [qualification.json](qualification.json) records generation fingerprints.
  Use application test results as evidence of application behavior.

Generate into a fresh directory and review differences before updating
generated files. Keep the adapter and its tests in separate files.
