# Remote workflow qualification

The managed AWIS Development server publishes 12 tools. It runs application simulations from declarative data against the exact generated Go package. The normal local coding-agent profile continues to publish its original eight development tools. The managed profile adds four qualification operations.

## MCP catalog

All fields are strings unless indicated. Fields listed as required must be nonempty. Objects accept only listed properties. Inline YAML, JSON and reference fields accept up to 64 KiB each. Bundle labels match `^[a-z][a-z0-9-]{0,63}$`.

| Tool | Input |
| --- | --- |
| `discover` | `{}` |
| `inspect` | `{ref}`, an exact fixture component reference of up to 128 bytes |
| `create` | `{bundle, intent_yaml}` |
| `validate` | `{bundle}` |
| `test` | `{bundle, fixture_json, workflow_sha256}`, with the exact workflow digest from `create` or `validate` |
| `awis_validate` | `{format, specification}` |
| `awis_generate` | `{bundle, specification}` |
| `awis_inspect` | `{bundle, format, specification, artifact}`, with a listed artifact, a returned pagination cursor, or `step:<id>` |
| `qualification_start` | `{check}` for a fixed check. For `check:"generated"`, also supply `bundle`, the original inline `specification`, and `suite_json`. |
| `qualification_result` | `{id}`, the exact `job-<digits>` from start or list |
| `qualification_cancel` | `{id}`, the exact job ID |
| `qualification_list` | `{}` |

For Go generation, use `format:"go-requirements"` where the tool requires a format. The validation and generation tools return a temporary `specification_ref` usable for authoring during the same stdio connection. Retain the original JSON for qualification and reconnects. For fixture YAML, use `format:"fixture-intent"` with the generic validation and inspection operations. Use `create` and `test` to publish and qualify V1 fixture packages.

`discover` returns the running Git revision, requirements and suite examples, field guidance, supported operations and resource limits. Use the detailed validation diagnostics to fix rejected inputs. The generator accepts Go requirements schemas 1 and 2, with up to 16 steps and string or boolean ports. Schema 2 adds conditional and failure routing, bounded retry, signal waits and simulated compensation. The existing generator and host validate the graph and execution contracts.

## Generated workload example

Pass the following object as serialized JSON to `awis_validate` and `awis_generate`. Choose a fresh bundle name such as `stage2-example-echo`.

```json
{
  "schema_version": 2,
  "namespace": "campaign",
  "id": "echo",
  "version": "1.0.0",
  "name": "Echo a request label",
  "inputs": ["label"],
  "steps": [
    {
      "id": "echo",
      "effect": "pure",
      "inputs": {"label": "workflow.inputs.label"},
      "outputs": {"label": "string"}
    }
  ]
}
```

Call `qualification_start` with `check:"generated"`, the same bundle, the same serialized specification, and the following object serialized as `suite_json`.

```json
{
  "cases": [
    {
      "name": "accept",
      "inputs": {"label": "reference"},
      "adapters": {"echo": {"copy": {"label": "label"}}},
      "expect": {"status": "completed", "outputs": {"echo": {"label": "reference"}}}
    },
    {
      "name": "reject",
      "inputs": {"label": "rejected"},
      "adapters": {"echo": {"fail_attempts": 1}},
      "expect": {"status": "failed",
                 "events": [{"type": "StepFailed", "step": "echo", "code": "handler_error", "attempt": 1}]}
    }
  ]
}
```

An adapter can assert its typed input values, return literal outputs or copy typed inputs to outputs, delay, and fail the first N attempts. Declare `undo-<step>` adapters for simulated compensation. Supply all possible successful output ports in the adapter. A missing adapter or a mismatched adapter input assertion fails the qualification case even when the resulting engine failure matches an expected terminal status.

To qualify routing, assert the chosen step's output and ordered events. Tests can assert terminal status, a subset of step output values, an ordered event subsequence, forward step IDs in compensation order, and minimum overlapping adapter calls within a single instance. Set `signals` to a map from step ID to payload. Omit the payload to exercise the declared deadline. Set `restart_at_wait` to a signal step ID for a single-instance case. AWIS closes and reopens its on-disk SQLite host, checks that the waiting state survived, then continues the fixture. For the repository's in-flight crash/retry regression, use `{"check":"recovery"}`.

Compare a one-instance case with a case that admits multiple concurrent instances before ticking one worker. To observe parallel native arms inside an instance, add short deterministic delays to both arms and assert `min_parallel:2`. Results include terminal counts, the first instance's bounded event trace, adapter overlap, elapsed time, P50 and P95 admission-to-terminal latency, and terminal instances per second. The execution receipt measures sandbox wall time and the test process's user and system CPU time and peak RSS. CPU and memory are job-level measurements. Small samples describe the laptop run and its fixture delays.

Use `qualification_result {"id":"job-123"}` to poll the job, and `qualification_cancel {"id":"job-123"}` to stop it. A deliberately failing business case can pass its acceptance test. An incorrect expected outcome fails the job and gives a case diagnostic. Treat `passed` with `build:"contract_passed"` as a successful generated qualification. `qualification_list {}` lists retained job summaries. Completed receipts survive a server restart, and a running job interrupted by server loss reports `interrupted`. Evidence includes the Git revision, requirements, workflow and suite fingerprints, and the compiled binary fingerprint. The exact specification and normalized suite are retained in the local job directory for replay.

## Execution boundaries

| Limit | Bound |
| --- | --- |
| Jobs | 1 active, no queue, 128 retained before operator archival |
| Suite | 12 cases, 16 instances per case, 256 bytes per text value, 3 s per adapter delay |
| Compile | 120 s wall, 75 CPU seconds and 4 GiB address space per process, 512 MiB temporary filesystem, 64 MiB per file, two Go build workers |
| Execute | 75 s wall, 35 CPU seconds, 2 GiB address space, 48 MiB temporary filesystem, 12 MiB per file, 128 open descriptors |
| Fixed checks | 90 s wall, the installed test executable and its fixed arguments, 8 KiB output |

The Linux compiler sandbox uses a pinned source snapshot with vendored dependencies, the installed Go toolchain, and a local build cache. Its network namespace has no host network route. The execution sandbox mounts only the compiled test, minimal devices, and a private temporary filesystem. Separate namespaces, a read-only root, disabled nested user namespaces, and syscall filtering restrict access to the host. The execution filter denies sockets and child process creation while permitting Go runtime threads. CPU, memory, file, and wall limits are enforced by the launcher and kernel. AWIS exposes generated compilation and execution only for declarative suites. Adapter values, delays, and assertions are data. Remote Go source, imports, executable uploads, filesystem paths, shell commands, and real business effects are outside this interface. An unavailable sandbox prevents generated execution. The fixed checks and V1 fixture suite remain available.

## Start Stage 2 and Stage 3 in ChatGPT

1. In a fresh ChatGPT conversation select **AWIS Development** and call `discover`. Verify the full deployed revision, managed qualification mode, and the four qualification operations. Call `qualification_list` to confirm the job interface is available.
2. For each new workflow, validate the specification, generate it under a unique campaign bundle, and inspect contracts and relevant steps. Keep the exact specification and its returned fingerprints.
3. Submit an independently authored declarative suite. Assert the positive and negative paths and exercise applicable routing, retry, timeout, compensation and recovery. Poll the job and record the job ID, revision, digests, and assertions.
4. For Stage 3, compare single-instance, parallel-arm and concurrent-instance cases, and capture the case and job metrics. Use the fixed checks for reference workload comparisons. Record coverage or scale gaps explicitly.

If the connector still shows eight tools, an authorized account holder should open **AWIS Development** in ChatGPT Plugins and select **Refresh**. For an admin-managed shared catalog an authorized workspace admin must refresh the shared tool list. Start a new conversation and verify again. The running tunnel uses the existing authorization. Connector tool metadata is managed in ChatGPT. [OpenAI connector refresh instructions](https://developers.openai.com/plugins/deploy/connect-chatgpt#refresh-metadata) · [Workspace tool discovery settings](https://developers.openai.com/api/docs/guides/custom-mcp-server)

## Local verification

Use a managed release binary with the acceptance probe. It creates an isolated bundle store and job store and runs only verification workflows. It also reopens the MCP server to test receipt persistence.

```bash
python3 scripts/mcp-local/verify-qualification.py "$HOME/.local/share/awis-mcp/current/awis"
CGO_ENABLED=0 AWIS_VERIFY_SANDBOX=1 go test ./internal/authormcp -run '^TestQualificationSandbox$' -v
```

The sandbox probe checks filesystem, network and process denials and deliberately exceeds CPU, memory, file-size and wall limits. Compare the running service, loopback proxy and actual ChatGPT connector separately. Before the remote qualification update, the installed and running commit `200d1e99cc0e24152031b312eb70d9c0e887dd17` advertised ten tools over local stdio. The ChatGPT connection exposed eight and reported only `0.1.0-dev`. This catalog mismatch identifies the connector discovery path as a separate gate. The exact ChatGPT discovery setting requires account-side inspection.
