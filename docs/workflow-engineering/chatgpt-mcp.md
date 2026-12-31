# Development MCP integration

For systemd installation, the dashboard, and the managed qualification tools,
see [Local MCP operations](local-mcp-operations.md). The foreground procedure
below remains available for development.

For an isolated check on the product branch, run the
[local stdio probe](README.md#profiles-architecture-and-replay).
The [eight tools](#tools-and-bounds) include Go validation, fresh publication
and bounded inspection. Use a separate binary and private workspace.
The operator instructions below describe the existing development tunnel.
No live service or tunnel change is part of candidate qualification.

## Existing tunnel setup

Use OpenAI Secure MCP Tunnel to run the existing AWIS stdio server as a private
child process. The Linux checkout can use this route from ChatGPT web. A local
plugin requires a supported ChatGPT Desktop host. Streamable HTTP would add
a listener that this tunnel does not require. See the official
[custom MCP instructions](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt),
[plugin guide](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt),
[tunnel guide](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels),
and [MCP stdio specification](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports).

## Prerequisites

- Linux or macOS host, Go 1.26, Git, and the official
  [tunnel-client binary](https://github.com/openai/tunnel-client/releases/latest)
  on PATH. The client needs outbound HTTPS to `api.openai.com:443` (or
  `mtls.api.openai.com:443` if your organization requires control-plane mTLS).
  Python 3 is used for the optional local verification command.
- In ChatGPT web, check that **Add custom MCP server** offers **Tunnel** on
  the account you will use. Check whether the account can run write tools such
  as AWIS generation. OpenAI documents full MCP support for Business and
  Enterprise/Edu. For managed workspaces, check **Create plugins with MCPs**
  in workspace settings.
- In [Platform tunnel settings](https://platform.openai.com/settings/organization/tunnels),
  select or create a dedicated AWIS development tunnel and associate it with the
  intended Platform organization and ChatGPT workspace. Creating it requires
  Tunnels Read + Manage. The operator and the restricted runtime API key require
  Tunnels Read + Use. Use the real tunnel ID assigned in Platform.
- Confirm the founder's plan, workspace permission, tunnel entitlement, and
  organization association in the founder's account.

## Start the server and tunnel

Run in Bash or zsh on the AWIS host. Run as an ordinary OS user with an exclusive
development workspace. Use synthetic specifications and fixtures. If
`command -v tunnel-client` returns no path, install the matching official
release and add its directory to PATH before building.

```bash
command -v tunnel-client
cd /mnt/data/projects/AWIS/AWIS-workflow-engineering
git switch workflow-engineering
git pull --ff-only origin workflow-engineering
umask 077
AWIS_DEV_DIR="$(mktemp -d /tmp/awis-chatgpt.XXXXXXXX)"
mkdir -p "$AWIS_DEV_DIR/workspace" "$AWIS_DEV_DIR/go-build" "$AWIS_DEV_DIR/go-mod"
export GOCACHE="${AWIS_GO_BUILD_CACHE:-$AWIS_DEV_DIR/go-build}"
export GOMODCACHE="${AWIS_GO_MODULE_CACHE:-$AWIS_DEV_DIR/go-mod}"
go build -o "$AWIS_DEV_DIR/awis" ./cmd/awis
AWIS_MCP_COMMAND="$(command -v env) -i $AWIS_DEV_DIR/awis mcp serve --stdio --development --workspace $AWIS_DEV_DIR/workspace"
AWIS_MCP_PROFILE="${AWIS_DEV_DIR##*/}"
```

Optional local protocol check. The probe starts and stops its own server.

```bash
PYTHONDONTWRITEBYTECODE=1 python3 examples/authoring/mcp_development.py "$AWIS_DEV_DIR/awis"
```

Use the Platform tunnel ID and enter the restricted runtime key at the hidden
prompt. The profile saves an environment reference to the key. The AWIS child
starts with an empty environment. Keep one client running per stdio tunnel.

```bash
awis_start_tunnel() {
  local CONTROL_PLANE_TUNNEL_ID CONTROL_PLANE_API_KEY
  command -v tunnel-client >/dev/null || return 1
  printf 'Tunnel ID from Platform: ' >/dev/tty
  IFS= read -r CONTROL_PLANE_TUNNEL_ID </dev/tty || return 1
  printf 'Restricted tunnel runtime key: ' >/dev/tty
  IFS= read -rs CONTROL_PLANE_API_KEY </dev/tty || return 1
  printf '\n' >/dev/tty
  test -n "$CONTROL_PLANE_TUNNEL_ID" && test -n "$CONTROL_PLANE_API_KEY" || return 1
  export CONTROL_PLANE_TUNNEL_ID CONTROL_PLANE_API_KEY

  tunnel-client init --sample sample_mcp_stdio_local --profile "$AWIS_MCP_PROFILE" \
    --tunnel-id "$CONTROL_PLANE_TUNNEL_ID" --mcp-command "$AWIS_MCP_COMMAND" \
    --health-listen-addr 127.0.0.1:0 &&
  tunnel-client doctor --profile "$AWIS_MCP_PROFILE" --explain &&
  tunnel-client run --profile "$AWIS_MCP_PROFILE"
}
awis_start_tunnel
```

Proceed when the client reports ready. To check independently, use the
`health_url` printed at startup and append `/readyz`. See
[OpenAI client setup](https://github.com/openai/tunnel-client/blob/master/docs/end-user-guide.md).

## Add AWIS in ChatGPT

1. Open [ChatGPT Plugins](https://chatgpt.com/plugins) in the associated
   workspace. Select **+** → **Add custom MCP server**.
2. Name it **AWIS Development**. Under **Connection**, select **Tunnel**.
   Select the dedicated tunnel or enter the same ID from Platform.
3. Select **No authentication** for the AWIS server. The private child uses
   trusted stdio. OpenAI enforces tunnel access and authenticates
   `tunnel-client` with the restricted runtime key. The ChatGPT form does
   not receive the runtime key.
4. Review and accept the risk prompt, then select **Create as a plugin**.
   Verify the eight tools listed below. Install the plugin privately and
   start a new chat. Type `@` and select **AWIS Development**.
5. Attach `examples/authoring/routed.intent.yaml` and
   `examples/authoring/routed-cases.json` from this checkout. Use this prompt:

> Use AWIS Development. Call discover. Validate the attached intent in memory
> as fixture-intent. Create a fresh bundle from the same intent and validate
> the published bundle. Inspect only workflow.yaml. Run test with the attached
> fixture suite and the workflow SHA-256 returned by create. Report the exact
> bundle and artifact digest and the result of each case.

Accept the generation confirmation if prompted. Both cases should pass.
The approval case should return `approved`, and the rejection case should
return `rejected`. See [OpenAI connection steps](https://developers.openai.com/plugins/deploy/connect-chatgpt).

## Tools and bounds

| Tools | Operation |
| --- | --- |
| `discover`, `inspect` | Version, supported formats, and the trusted component catalog. |
| `awis_validate` | In-memory validation for `fixture-intent` YAML and `go-requirements` JSON. |
| `create`, `validate` | Publish a fixture package once and check it against the compiler. |
| `awis_generate` | Validate Go requirements v1 or v2 and publish to a fresh bundle. Returns workflow identity, stage status, a specification reference and the file inventory. |
| `awis_inspect` | Compare an artifact with a fresh render and return up to 8 KiB. Select a Go operation with `step:<id>` to check its bundle and see exact obligations. |
| `test` | Run declarative fixtures against the validated bundle and expected workflow digest. Return case assertions and terminal outputs. |

Use `examples/generation/specs` for schema 1 or `examples/parcel/specs/dispatch.json` for schema 2.
The MCP test runs built-in fixture handlers with in-memory SQLite. Go package
generation and artifact checks do not run generated code. The server caps
frames at 512 KiB, documents and artifacts at 64 KiB, active calls at four, and
fixture suites at 16 cases. The call deadline is 15 seconds and the fixture
budget is 5 seconds. The workspace publisher rejects replacement and path
escape. Normal `awis mcp serve` keeps the original authoring interface.

### Reusing requirements on one private connection

For a new Go package call `awis_generate` with a fresh `bundle` name and
`specification` containing the JSON text. It includes validation. For review
before publication, call `awis_validate` with `format="go-requirements"`
and that text. Pass the resulting `specification_ref` as the next generation
or inspection call's `specification` string. The original JSON still works.

For example, after generating `examples/parcel/specs/dispatch.json` under
`parcel`, use these `awis_inspect` arguments, substituting the actual reference.

```json
{"format":"go-requirements","bundle":"parcel","specification":"<specification_ref>","artifact":"step:review"}
```

A step view verifies all seven files against a fresh render. A file preview
verifies only that file. Use an exact basename such as `bindings_gen.go`.
While `truncated` is true, pass `next_artifact` unchanged as `artifact`.
Concatenate the UTF-8 previews in byte-offset order and compare the full
digest. Any change requires fresh verification.

The server keeps at most eight distinct validated Go documents, in memory,
in insertion order per stdio process. A reference selects only those bytes.
It cannot select a filesystem path, approve a provider or start an application.
After eviction or reconnection, send the original requirements again. Never
share the process across trust boundaries. Use synthetic, nonsecret inputs.
The trusted local `awis-gen qualify` command has no MCP counterpart. Use a
separate local binary and workspace when testing this branch. No change to a
running service is required.

## Stop and disconnect

Press Ctrl+C in the foreground tunnel terminal. The tunnel client stops the
AWIS child. The runtime key leaves scope when the setup function returns.

In ChatGPT **Plugins** → **Installed**, open **AWIS Development** and disable
it from its menu. Disconnect its app in **Settings** → **Apps** if it is
listed there. If the tunnel is no longer needed, revoke the dedicated runtime
key and remove the tunnel association in Platform. Generated artifacts
remain in `$AWIS_DEV_DIR/workspace`.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Server does not start | Check the build output and confirm the binary and private workspace exist. Run the local probe. |
| No tools appear | Check `doctor`, readiness, the workspace association and that only one client uses the tunnel. Reopen the plugin and review its discovered tools. |
| Authentication fails | Check the runtime key's Tunnels Read + Use and its Platform organization. Keep server auth set to No authentication for this stdio route. |
| Generation or qualification is refused | Use supported input and a fresh bundle. Pass the workflow digest from that bundle, and use a declarative fixture suite. |
| Tunnel or custom MCP option is missing | Verify the workspace plan, RBAC, and tunnel entitlement with the workspace and Platform administrators. |

The stdio protocol probe and ChatGPT configuration are independent checks.
ChatGPT discovery, authentication, and tool calls require the founder's
workspace and its live tunnel.
