# Go application host

Import `github.com/awis/awis/workflowhost` from a Go application. Call
`Compile` with intent YAML, a namespace, and a map of exact
`component@version` references to native handlers. The returned definition,
binding list, and package info use the authoring compiler. Deterministic
workflow bytes have a stable SHA-256 in the package info.

Open a SQLite database with the handlers, register the definition, and
submit by namespace, ID, and version. Drive the worker with `Run` or
`Tick`. Read the projection with `Instance` and the execution log with
`Events`. The invoice and artifact tests show the complete path.

Use a persistent database path for restart recovery and one worker per
database. Reopen with the same bindings and reuse the registered workflow
definitions. The registry keys definitions globally by ID and version. Choose
unique IDs when sharing a database across application namespaces.

The host accepts trusted in-process Go handlers. The application owns
identity, authorization, data access, and side-effect idempotency. A cached
completion proves the handler reported success. External data remains under
the handler's control. The authoring graph profile supports native chains
and boolean branches with exact bindings and one attempt per step.
Registered V1 definitions may also use the existing native runtime features,
including signals, retries, and compensation.
