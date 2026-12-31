# Local MCP operations

The Linux user service supervises the existing OpenAI Secure MCP Tunnel and its AWIS stdio child. Coding agents can launch their own AWIS stdio process while the tunnel is stopped. AWIS artifacts, tests, and results stay on the laptop. The ChatGPT connector still uses the existing outbound OpenAI control plane and requires the account's existing tunnel entitlement.

## Install and control

Use a clean checkout of the review branch. Requirements are Linux with a running systemd user manager, Python 3.11+, Go 1.26, Git, and the official `tunnel-client` on PATH. The tunnel health schema and flags were checked with tunnel-client 0.0.23. Port 8794 must be available on loopback for the dashboard.

```bash
scripts/mcp-local/awis-mcpctl install
ctl="$HOME/.local/bin/awis-mcpctl"
"$ctl" start dashboard
"$ctl" status
```

Open [the local console](http://127.0.0.1:8794/). Install builds a revision-specific AWIS binary and two compiled Go test binaries under `~/.local/share/awis-mcp/releases`. Go may need to populate its normal module and build caches during install. Use writable `GOCACHE` and `GOMODCACHE` if your defaults are unavailable. An install updates the current symlink. Restart each running service to load the new revision. The dashboard shows both installed and running revisions.

Use the existing AWIS stdio profile and its restricted runtime key. Locate the profile with `tunnel-client profiles list`. If a foreground tunnel is still running, stop it before starting the managed tunnel. Only one client should use this profile's tunnel ID.

```bash
"$ctl" configure "$HOME/.config/tunnel-client/EXISTING-PROFILE.yaml"
"$ctl" start tunnel
"$ctl" status
"$ctl" logs
"$ctl" restart tunnel
"$ctl" stop tunnel
```

Enter the key at the hidden terminal prompt. The installer copies the profile and the key goes into a separate mode-0600 file. Systemd loads the key as a service credential. The tunnel passes it as a file reference and launches AWIS via `env -i`. The wrapper overrides the old stdio command and health endpoint. Use the existing basic stdio profile with an environment reference for the API key and no inline secrets. The local journal records only supervisor state changes and client exit status. A repeating exit is a reason to check the profile, runtime key permissions, and client version. To see the client's own setup diagnostics, stop the managed tunnel and run the provider's [doctor procedure](https://github.com/openai/tunnel-client/blob/master/docs/end-user-guide.md) locally with the restricted key and a valid stdio command. Treat its output as private.

`start` enables the selected service for the next user-manager startup and starts it now. `stop` disables and stops it. `restart` restarts it now, retaining its enabled or disabled state. These commands also accept `dashboard` as the target. Dashboard actions control the tunnel. At boot, a lingering user manager starts enabled units without waiting for interactive login. Check with `loginctl show-user "$USER" -p Linger`. Where linger is unavailable or disabled, startup waits for login. The operator controls any change to linger.

Systemd retries failed tunnel processes after ten seconds. The client retries brief interruptions. The supervisor checks the child's state and control-plane polling every five seconds and recycles the service after 120 seconds without healthy polling and a running child. After wake it resumes those checks. The laptop must be awake and able to reach the network for remote requests to complete. The dashboard reports client readiness, recent successful polling, and whether the current child has served tool discovery. To verify a ChatGPT session, make a tool call from that session.

For local coding agents, use `~/.local/bin/awis-mcpctl local` as the stdio command. It launches the standard development profile against `local-bundles`. The ordinary `awis mcp serve --stdio --workspace DIR` entry point also works.

```bash
"$ctl" remove
```

Removal stops and unregisters the units and removes the installed command and runtime key. Versioned binaries, the copied profile, local bundles and qualification evidence remain available for operator archival. Platform tunnel settings and the ChatGPT plugin are managed by the founder.

## Approved qualification

Use `create`, `test`, `awis_generate`, and `awis_inspect` as described in the [development MCP guide](chatgpt-mcp.md). Fixture tests run synchronously against built-in handlers. Generated Go submissions are rendered and checked for artifact integrity. The Go workflow check below executes the repository's compiled reservation acceptance test with its approved reference workflow.

| `check` | Workload |
| --- | --- |
| `workflow` | Workshop reservation acceptance |
| `concurrency` | Concurrent tick serialization regression |
| `concurrency-bench` | One burst of four concurrent Tick callers and sixteen submitted native workflows against the on-disk WAL store |
| `performance` | One NFR-P-02 native dispatch benchmark with its existing fixed sample count and thresholds |
| `recovery` | Restart of an in-flight step with retry |

Call `qualification_start` with one check name and retain the returned job ID. Call `qualification_result` with that ID until the job reaches a terminal state. The test process can outlive the initiating MCP request and has a 90-second deadline. There is one active check and no queue. The result includes the source revision, status, elapsed time, and up to 8 KiB of output. A job interrupted by process loss reports `interrupted` after reconnect. Completed jobs remain retrievable after restart. When the 64-job limit is reached, stop the tunnel and archive selected `job-*` directories from `remote-jobs` before starting it again.

The caller selects a check name and can retrieve a result by its ID. Each check runs a fixed executable and arguments with a minimal environment and a fresh private working directory. Remote bundles and jobs have separate directories from local bundles and jobs. The remote development profile is for one trusted ChatGPT authorization boundary. Users with access to the same connector share its workspace and may retrieve a result if they know its ID. Linux file permissions protect workspace data and the runtime key against other OS users. The service and local operators run under the same Linux account. The dashboard is intended for a single-user laptop. Local processes able to reach its loopback port can operate the tunnel.

## Independent ChatGPT verification

1. Configure and start the managed tunnel. Confirm the dashboard shows the expected running revision, a running MCP child, and recent successful polls.
2. In the founder's associated workspace, refresh the private AWIS Development connector's tool list. If the installed connector caches tools, reopen its configuration and refresh discovery there. Verify the two qualification tools appear alongside the existing eight.
3. In a new ChatGPT conversation select AWIS Development. Attach `examples/authoring/routed.intent.yaml` and `routed-cases.json`. Ask it to call `discover`, publish the intent with `create` under a fresh bundle name, then call `test` with the returned workflow digest and fixture JSON. Verify both cases pass.
4. Call `qualification_start` with `{"check":"concurrency-bench"}`. Poll `qualification_result` with the returned ID and verify `passed`, the running source revision, and the four-caller, sixteen-workflow benchmark line.
5. Restart the tunnel locally. Once polling resumes, repeat `discover` and retrieve the same job in the original conversation. Test a new conversation if the original session fails. After a planned network interruption, wake, or reboot, repeat this pair of calls. Record any refresh or reconnect needed in ChatGPT separately from the service recovery time.

The account, workspace association and connector controls are described in the [Secure MCP Tunnel guide](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels).

## Founder review evidence

The prior installation used a foreground shell, an environment reference for the runtime key and a profile pointing to a temporary workspace. On inspection the two referenced temporary paths were absent and the tunnel process was stopped. User linger was already enabled.

| Check | Observed result |
| --- | --- |
| Existing MCP compatibility | The independent development stdio probe passed. Normal development mode advertised eight tools. |
| Local tunnel transport | The official tunnel client's in-memory dev proxy advertised ten tools. Generation and the routed approval and rejection fixture cases passed. |
| Approved checks | The reservation acceptance, concurrent tick serialization, in-flight restart, and native dispatch benchmark passed. A representative concurrency burst measured 16.18 ms for four callers and sixteen workflows. The native dispatch fixture recorded P95 1.517 ms across 500 samples. These are single-host observations. |
| Job boundaries | Extra command arguments, arbitrary check names and traversal IDs were rejected. A second active job was refused. A killed server's pending job reported interruption. A completed result survived server restart and was unavailable from another job directory. |
| Credential boundaries | The test runtime key was mode 0600, its value was absent from process arguments, and the AWIS child environment was empty. Dashboard requests with unexpected Host or foreign Origin were refused. |
| Service lifecycle | Install, manual start, dashboard stop, restart and removal passed. The intentional stop stayed inactive and disabled beyond the restart interval. Removal unregistered both units and removed the test key while preserving result files. |
| Failure recovery | The managed client and stdio child each returned to ready after separate SIGKILL tests. The loopback control plane was taken offline and restored. An established client resumed polling after a short outage without a PID change. During sustained loss the supervisor recycled the service after 120 seconds, and polling resumed when the endpoint returned. |
| Live session, sleep and reboot | The restricted live key was unavailable. The laptop was kept online. The ChatGPT session, hardware suspend/resume and full reboot still require the independent checks above. |
