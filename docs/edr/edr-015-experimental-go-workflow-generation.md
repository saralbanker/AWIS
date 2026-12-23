# EDR 015 · Experimental Go workflow generation

Status · Prototype for founder review

## Decision

Render a bounded structured workflow description into a Go source package
with a small set of fixed templates. Use the main-branch authoring compiler
to validate the graph before publication. Bind generated handlers through
`workflowhost.Compile` and run them through the existing Go host and SDK.
The experimental `awis-gen` command calls an internal generator library.
The library exposes in-memory rendering and workspace publication so other
interfaces can call the same implementation later.

| Approach | Decision |
| --- | --- |
| Copy or parameterize whole projects | Rejected. Each workflow shape would require another project template or domain-specific branches. |
| Construct all Go source through AST nodes | Rejected for this profile. Typed graph data already defines the variable structure and the Go boilerplate fits readable templates. |
| Structured requirements and fixed Go templates | Selected. The authoring compiler checks graph rules, and the Go formatter checks source syntax. Applications write policy behind typed bindings. |

## Evidence and reuse

The remote `main` was verified at
`7a42ef803db178c8cdb0d3316f354772650aaff5`. The experimental pilot branch was
verified at `b1c8e84842e93be601cdaae3201a87c338734174` and was preserved.

| Source | Reuse decision |
| --- | --- |
| `workflowhost`, `sdk`, and `internal/authoring` on main | Use exact native bindings, existing graph validation, SQLite-backed history and worker execution. |
| `internal/authoring/workspace` on main | Reuse rooted path reads, bounded files and staged publication with a no-replace rename. |
| Experimental `internal/foundation/contract.go` and `compose.go` | Recover strict declaration parsing and the pattern of validating exact bindings before execution. The pilot catalog, semantic ports, admission policy and composition resolver remain experimental. |
| Experimental qualification and pilot receipts | Recover the use of negative controls and separate business outcomes, evidence and costs. Use the existing main-branch lab for compatibility. |

The main-branch authoring CLI and MCP emit and qualify workflow bundles against
their fixture catalog. The Go host can run application bindings, but developers
must supply intent graphs, typed contracts and glue. The prototype fills that
source-generation gap without changing those entry points or the frozen
contracts. The checked-in examples use the same render path for a checkout
chain and for a dataset release screen with mutually exclusive branches.

## Ownership and limits

Generation accepts one bounded JSON object with known fields and unique
lowercase keys. The compiler accepts the existing native authoring profile
with string inputs and string or boolean outputs. It rejects invalid mappings,
joins and incomplete routes. Each step has one attempt. The adapter is trusted
Go code supplied by the application. Its effect declaration is metadata.
Generated build artifacts contain no configuration secrets or host paths.

Files publish together into a fresh directory on Linux or macOS. The caller
chooses the trusted workspace root. In-place editing is unsupported.
Regeneration is a review and explicit update of generated files. This keeps
manual business code outside generator ownership and makes shape changes
visible. The qualification manifest names and hashes the generated files.
It describes the package at render time. Executable acceptance evidence is
recorded separately.

The session wrapper admits acknowledged duplicate requests within one
in-memory session. Persistent request admission, transactional compensation,
workflow upgrades while running, and real effect reconciliation require
application-owned mechanisms. The native Go host remains available to
applications that need a persistent runtime database. No interface is frozen.

## Next milestone

After founder review, have a developer who did not implement the generator
create a third workflow and make a contract change in both an AWIS-generated
and a handwritten AWIS-hosted package. Use the same requirements, adapter,
durability target and acceptance tests. Capture engineering time, retries,
context reads and provider usage from both paths before deciding whether to
integrate the generator into production CLI or MCP.
