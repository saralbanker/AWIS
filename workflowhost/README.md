# Go application host

Import `github.com/awis/awis/workflowhost` from a Go application. Call
`Compile` with intent YAML, a namespace, and a map of exact
`component@version` references to bindings. The returned definition,
binding list, and package info use the authoring compiler. Deterministic
workflow bytes have a stable SHA-256 in the package info.

Open a SQLite database with the handlers, register the definition, and
submit by namespace, ID, and version. Drive the worker with `Run` or
`Tick`. Read the projection with `Instance` and the execution log with
`Events`. Call `workflowhost.Failures(events)` for ordered error records,
including retry attempts and failed compensation. Provider messages can
contain private data. The invoice and artifact tests show the complete path.

Use a persistent database path for restart recovery and one worker per
database. Reopen with the same bindings and reuse the registered workflow
definitions. The registry keys definitions globally by ID and version. Choose
unique IDs when sharing a database across application namespaces.

The host accepts trusted in-process Go handlers. The application owns
identity, authorization, data access, and side-effect idempotency. A cached
completion proves the handler reported success. External data remains under
the handler's control.
Schema 1 authoring supports chains and boolean branches with exact native
bindings and one attempt per step. The [schema 2 application graph](../docs/workflow-engineering/README.md#author-your-own-requirements)
also accepts typed signal contracts without handlers, restricted joins,
native retry and timeout policy, terminal error targets and simulated undo.
Both compile into V1 runtime definitions. For raw schema 2 bindings, the
runtime renders selectors as text. Generated native bindings decode boolean
text, while undo receives the original recorded value. See
[direct catalog tests](extended_test.go) and the
[two-version host](../examples/parcel/execution_test.go).

For the private Linux retained-state checks and their separate restrictions
see [managed hosting](../docs/workflow-engineering/managed-host.md).
