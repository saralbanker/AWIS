#!/usr/bin/env python3
"""Qualify AWIS fixture authoring through the installed Codex app-server."""

import argparse
import json
from pathlib import Path
import queue
import shutil
import subprocess
import tempfile
import threading
import time


class Codex:
    def __init__(self, process):
        self.process = process
        self.responses = queue.Queue()
        self.request_id = 0
        threading.Thread(target=self.read_responses, daemon=True).start()

    def read_responses(self):
        try:
            for line in self.process.stdout:
                self.responses.put(json.loads(line))
        finally:
            self.responses.put(None)

    def send(self, message):
        self.process.stdin.write(json.dumps({"jsonrpc": "2.0", **message}) + "\n")
        self.process.stdin.flush()

    def call(self, method, params):
        self.request_id += 1
        self.send({"id": self.request_id, "method": method, "params": params})
        expires = time.monotonic() + 30
        while True:
            remaining = expires - time.monotonic()
            if remaining <= 0:
                raise RuntimeError(f"Codex did not answer {method}")
            try:
                response = self.responses.get(timeout=remaining)
            except queue.Empty:
                raise RuntimeError(f"Codex did not answer {method}") from None
            if response is None:
                raise RuntimeError(f"Codex exited during {method}")
            if response.get("id") == self.request_id:
                if "error" in response:
                    raise RuntimeError(f"{method}: {response['error']}")
                return response["result"]


def command_json(argv):
    result = subprocess.run(argv, check=True, capture_output=True, text=True, timeout=20)
    return json.loads(result.stdout)


def qualify(awis, fixture_dir, temp):
    mcp_workspace = temp / "mcp"
    mcp_workspace.mkdir()
    cli_workspace = temp / "cli"
    cli_workspace.mkdir()
    for name in ("routed.intent.yaml", "routed-cases.json"):
        shutil.copyfile(fixture_dir / name, cli_workspace / name)

    # This subprocess gets only the workspace and fixture inputs. No provider
    # credentials are needed by the AWIS server or passed to it.
    args = ["-i", str(awis), "mcp", "serve", "--stdio", "--workspace", str(mcp_workspace)]
    config = 'mcp_servers={awis_qualification={command="/usr/bin/env",args=' + json.dumps(args) + "}}"
    with subprocess.Popen(
        ["codex", "app-server", "-c", config],
        cwd=temp,
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        text=True,
    ) as process:
        try:
            codex = Codex(process)
            codex.call("initialize", {"clientInfo": {"name": "awis_qualification", "version": "1"}})
            codex.send({"method": "initialized"})
            servers = codex.call("mcpServerStatus/list", {
                "serverName": "awis_qualification", "detail": "toolsAndAuthOnly",
            })["data"]
            tools = set(servers[0]["tools"])
            if tools != {"discover", "inspect", "create", "validate", "test"}:
                raise RuntimeError(f"Unexpected MCP tools: {sorted(tools)}")
            thread = codex.call("thread/start", {
                "cwd": str(temp), "ephemeral": True, "approvalPolicy": "never", "sandbox": "read-only",
            })["thread"]["id"]

            def tool(name, **arguments):
                result = codex.call("mcpServer/tool/call", {
                    "threadId": thread, "server": "awis_qualification", "tool": name, "arguments": arguments,
                })
                value = result["structuredContent"]
                if result.get("isError"):
                    raise RuntimeError(f"MCP {name}: {value['error']['code']}")
                return value

            start = time.monotonic()
            catalog = tool("discover")["components"]
            component = tool("inspect", ref="prepare-request@1.0.0")
            package = tool("create", bundle="routed", intent_yaml=(fixture_dir / "routed.intent.yaml").read_text())
            validated = tool("validate", bundle="routed")
            cases = tool("test", bundle="routed", fixture_json=(fixture_dir / "routed-cases.json").read_text())
            mcp_seconds = time.monotonic() - start
        finally:
            process.stdin.close()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()

    cli = [str(awis), "--json", "author"]
    options = ["--workspace", str(cli_workspace)]
    expected_catalog = command_json([*cli, "discover"])["components"]
    expected_component = command_json([*cli, "inspect", "prepare-request@1.0.0"])
    expected_package = command_json([*cli, "create", "--intent", "routed.intent.yaml", "--out", "routed", *options])
    expected_validation = command_json([*cli, "validate", "routed", *options])
    expected_cases = command_json([*cli, "test", "routed", "--fixture", "routed-cases.json", *options])
    actual = (catalog, component, package, validated, cases)
    expected = (expected_catalog, expected_component, expected_package, expected_validation, expected_cases)
    if actual != expected or cases["status"] != "passed":
        raise RuntimeError("CLI and MCP results differ or the fixture suite failed")
    for name in ("intent.yaml", "workflow.yaml", "awis.lock.json"):
        if (mcp_workspace / "routed" / name).read_bytes() != (cli_workspace / "routed" / name).read_bytes():
            raise RuntimeError(f"Published package bytes differ in {name}")
    return {
        "harness": subprocess.check_output(["codex", "--version"], text=True, timeout=10).strip(),
        "listed_tools": sorted(tools),
        "tool_calls": len(actual),
        "mcp_seconds": mcp_seconds,
        "cli_equivalence": "identical package bytes and structured results",
        "package": package,
        "test": cases,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("awis", type=Path, help="path to the built AWIS binary")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="awis-mcp-demo-") as root:
        result = qualify(args.awis.resolve(strict=True), Path(__file__).resolve().parent, Path(root))
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
