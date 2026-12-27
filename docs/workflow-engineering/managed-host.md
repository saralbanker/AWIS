# Managed Host Lifecycle

This private experiment combines stored-state verification and continuous lifecycle ownership. It uses applications with trusted Go dependencies, local SQLite, manual admission, native steps and simulated effects.

## Deployment and trust

Use one dedicated non-root Linux service UID, a dedicated local directory with mode `0700`, private single-link SQLite files with mode `0600`, and a clean absolute path. The launcher controls mounts and filesystem permissions. It reserves the UID for trusted processes which all enter through the managed open operation. The application supplies this ownership declaration. Startup checks filesystem prerequisites and takes a nonblocking lease on the directory inode before touching SQLite. Kernel file permissions exclude other unprivileged UIDs. The lease excludes competing managed processes. Same-UID raw writers, privileged processes and hosts with shared mounts are outside this profile. The lease is advisory to raw writers. The fixture runner uses an isolated scratch workspace under a trusted test account and a read-only witness connection.

Release records identify the approved definition, required native and undo handlers, executable or approved build, adapter, semantic configuration, dependency closure and data schema. The application supplies the expected records and attestations for its actual bindings. The helper compares those records with the provenance persisted for every retained version. An instance-to-version binding pins the original selection independently of the mutable runtime projection. The invoice fixture launcher hashes the specific test binary and passes its approved identity to both processes. Their assembly hashes the executing binary and pins the adapter, compiled policy and simulated store schema. Function pointers, handler names and graph digests alone cannot establish compatible behavior. Mutable business records such as budgets, vendors and journals are application data.

## Startup and execution

The private storage path checks the pinned SQLite schema before engine use. It compares the exact stored definition bytes and row identity against the trusted inventory. This rejects unknown or duplicate fields, alternate serialization, corrupt bytes, payload identity drift and unapproved dormant or live definitions. The startup transaction checks retained state and atomically inserts approved missing definitions and their compatibility records. An incompatible database has no readiness handle. File creation, SQLite journal maintenance and a fully committed inert definition/provenance set may survive interruption. Restart checks the complete state. The ordinary Execution Core registration contract still rejects duplicate registration.

The application may admit an approved subset of versions. The dispatcher can still reach all retained compatible work. Keep the required historical handlers available until the application reconciles and retires that work under a separately approved procedure. The host exposes bounded ticks and technical instance and event inspection. Shutdown closes admission to new operations, drains current calls and in-process handler tails, closes storage, then releases the lease. Handlers must keep effects within their declared lifetime.

This is a manual, native profile with one attempt per forward or undo step. Retained event sequences must be contiguous. The projection must agree with complete replay. The host refuses unmatched starts, incomplete or inconsistent cache records, pending cancellation, active compensation, unresolved failure, claim-only cuts and projection lag. It also refuses signal and wait state, domain-event and trigger dispatch, unsupported schema objects and retained state without trusted provenance. A fully settled cancellation or compensation must have compatible retained evidence to reopen. The simulated crash qualification covers the named cut after a committed pure validation step and before the first application mutation.

## Shared invoice assembly

Both invoice comparators compile their own v1 and v2 definitions, inject their own simulated stores and adapters, and call the same managed assembly. The generated workflow packages retain their original rendered files. One assembly replaces duplicate persistent open, handler aggregation, register-and-ignore retry logic, and startup cleanup. The application still selects its definitions and bindings, controls its launch identity, authorizes operations, manages request durability and repository transactions, interprets business results, and owns effect receipts and reconciliation. Across the fixture assembly and compatibility-check functions, handwritten comparator code dropped from 67 to 35 source lines and generated comparator integration dropped from 55 to 34. This removes 53 recurring source lines across both comparators. The counts exclude comments and blank lines, shared infrastructure, and test changes. The measurement concerns assembly code only.

Run the Linux startup suite and the shared fixture qualification from the repository root. Use a non-root account and an isolated local scratch directory. The runner approves each compiled test binary for its own fixtures.

```sh
go mod download
go test -race -count=1 ./internal/managedhost
PYTHONDONTWRITEBYTECODE=1 python3 testdata/workflow-engineering/awis-corrected-experiment/run-managed.py \
  --modules "$(go env GOMODCACHE)" --cache "$(go env GOCACHE)" \
  --output "$(mktemp -d)/managed-host"
```

## Boundaries and follow-up

This experiment is private. Production activation, public API stabilization, real external effects, automatic in-flight migration, destructive retirement, multi-dispatcher execution and arbitrary existing database import require separate work. The generation profile retains its limits for joins, loops, live waits, generic retries and compensation, external effects, durable application admission and application/database transaction coupling. The Execution Core retains EC-01 through EC-14 within their existing scope.

The smallest Engineering Planning Interface assignment is a read-only report for one existing generation fixture. Derive it from the existing compiler result. Show remaining application obligations, their owners and missing evidence, with distinct statuses for render, build, host readiness and qualification. Compare it against the same fixture with current diagnostics. A compile-only adapter and a stale execution receipt are sufficient initial negative controls. Begin only after founder review.
