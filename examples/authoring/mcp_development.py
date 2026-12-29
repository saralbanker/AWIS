#!/usr/bin/env python3
"""Qualify the development stdio process with an independent JSON-RPC client."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from mcp_demo import MCPClient


def verify(client, root):
    initialization = client.call("initialize", {
        "protocolVersion": "2025-11-25",
        "capabilities": {},
        "clientInfo": {"name": "awis-development-probe", "version": "1"},
    })
    assert initialization["protocolVersion"] == "2025-11-25"
    client.send({"method": "notifications/initialized"})
    tools = {tool["name"]: tool for tool in client.call("tools/list", {})["tools"]}
    assert set(tools) == {
        "discover", "inspect", "create", "validate", "test",
        "awis_validate", "awis_generate", "awis_inspect",
    }
    for name, tool in tools.items():
        schema = tool["inputSchema"]
        assert schema["type"] == "object" and schema["additionalProperties"] is False
        assert set(schema.get("required", [])) == set(schema["properties"])
        assert tool["annotations"] == {
            "readOnlyHint": name not in {"create", "awis_generate"},
            "destructiveHint": False, "openWorldHint": False,
        }

    def call(name, failure=None, **args):
        response = client.call("tools/call", {"name": name, "arguments": args})
        value = response["structuredContent"]
        assert json.loads(response["content"][0]["text"]) == value
        if failure:
            assert response["isError"] and value["error"]["code"] == failure, value
        else:
            assert not response.get("isError"), value
        return value

    examples = Path(__file__).resolve().parent
    intent = (examples / "routed.intent.yaml").read_text()
    suite = (examples / "routed-cases.json").read_text()
    fixture = {"format": "fixture-intent", "specification": intent}
    discovery = call("discover")
    assert discovery["version"] == initialization["serverInfo"]["version"]
    assert "fixture-intent" in discovery["formats"]
    assert call("inspect", ref="prepare-request@1.0.0")["id"] == "prepare-request"

    planned = call("awis_validate", **fixture)["artifact_sha256"]
    assert not list(root.iterdir())
    call("awis_validate", "invalid_intent", format="fixture-intent", specification="schema_version: 999")
    call("awis_validate", "unsupported_format", format="shell", specification="echo hello")
    created = call("create", bundle="routed", intent_yaml=intent)
    assert created == call("create", bundle="repeat", intent_yaml=intent)
    assert created == call("validate", bundle="routed")
    for name, expected in planned.items():
        primary = (root / "routed" / name).read_bytes()
        assert primary == (root / "repeat" / name).read_bytes()
        assert hashlib.sha256(primary).hexdigest() == expected
    call("create", "already_exists", bundle="routed", intent_yaml=intent)
    inspected = call("awis_inspect", bundle="routed", artifact="workflow.yaml", **fixture)
    assert inspected["artifact"] == "routed/workflow.yaml"
    assert inspected["sha256"] == created["workflow_sha256"]
    assert "routed-fixture" in inspected["preview"]
    call("awis_inspect", "invalid_path", bundle="../escape", artifact="workflow.yaml", **fixture)
    call("awis_inspect", "unknown_artifact", bundle="routed", artifact="../workflow.yaml", **fixture)
    (root / "alias").symlink_to(root / "routed", target_is_directory=True)
    call("awis_inspect", "invalid_path", bundle="alias", artifact="workflow.yaml", **fixture)

    test_args = {"bundle": "routed", "workflow_sha256": created["workflow_sha256"], "fixture_json": suite}
    evidence = call("test", **test_args)
    assert evidence["status"] == "passed"
    assert evidence["workflow_sha256"] == created["workflow_sha256"]
    approval, rejection = evidence["cases"]
    assert approval["passed"] and approval["outputs"]["approve"]["outcome"] == "approved"
    assert rejection["passed"] and rejection["outputs"]["decline"]["outcome"] == "rejected"
    call("test", "invalid_arguments", **test_args, command="echo unauthorized")
    call("test", "evidence_mismatch", **(test_args | {"workflow_sha256": "0" * 64}))
    failed = call("test", "fixture_mismatch", **(test_args | {"fixture_json": suite.replace(
        '"outcome": "approved"', '"outcome": "rejected"', 1
    )}))
    assert failed["error"]["evidence"]["status"] == "failed"
    assert failed["error"]["evidence"]["cases"][0]["passed"] is False
    (root / "routed" / "workflow.yaml").write_text("stale")
    call("test", "invalid_package", **test_args)
    call("awis_inspect", "evidence_mismatch", bundle="routed", artifact="workflow.yaml", **fixture)

    requirements = (examples.parent / "generation/specs/checkout.json").read_text()
    go_spec = {"format": "go-requirements", "specification": requirements}
    call("awis_validate", "invalid_requirements", **(go_spec | {"specification": "{}"}))
    planned_go = call("awis_validate", **go_spec)["artifact_sha256"]
    first = call("awis_generate", bundle="checkout", specification=requirements)
    second = call("awis_generate", bundle="checkout-repeat", specification=requirements)
    assert len(planned_go) == 7
    for name, expected in planned_go.items():
        assert first["artifact_sha256"][f"checkout/{name}"] == expected
        assert second["artifact_sha256"][f"checkout-repeat/{name}"] == expected
        assert (root / "checkout" / name).read_bytes() == (root / "checkout-repeat" / name).read_bytes()
    contract = call("awis_inspect", bundle="checkout", artifact="contracts_gen.go", **go_spec)
    assert "type Adapter interface" in contract["preview"]
    guide = call("awis_inspect", bundle="checkout", artifact="README.md", **go_spec)
    assert guide["sha256"] == planned_go["README.md"] and not guide["truncated"]
    assert guide["preview"] == (root / "checkout" / "README.md").read_text()
    assert "`Adapter.Reserve`, `ReserveInput`, `ReserveOutput`" in guide["preview"]
    assert "`reserve` → `pay` on success" in guide["preview"]
    changed_effect = requirements.replace('"effect":"simulated"', '"effect":"extension"', 1)
    call("awis_inspect", "evidence_mismatch", bundle="checkout", artifact="README.md",
         **(go_spec | {"specification": changed_effect}))
    call("awis_generate", "invalid_requirements", bundle="invalid-go", specification="{}")
    assert not (root / "invalid-go").exists()
    call("awis_generate", "already_exists", bundle="checkout", specification=requirements)
    # A single inline Go submission supports later bounded retrieval.
    parcel = (examples.parent / "parcel/specs/dispatch.json").read_text()
    checked = call("awis_validate", format="go-requirements", specification=parcel)
    ref = checked["specification_ref"]
    assert checked["workflow"]["requirements_sha256"] == hashlib.sha256(parcel.encode()).hexdigest()
    assert checked["status"]["application_acceptance"] == "not_run"
    assert checked["status"]["host_readiness"] == "unchecked"
    created = call("awis_generate", bundle="parcel", specification=ref)
    assert created["specification_ref"] == ref
    short = {"bundle": "parcel", "specification": ref, "format": "go-requirements"}
    review = call("awis_inspect", artifact="step:review", **short)
    assert review["status"]["integrity"] == "verified"
    assert review["operations"][0]["signal"] == "review"
    assert len(review["operations"]) == 1
    call("awis_inspect", "invalid_arguments", artifact="step:review", command="go test", **short)
    call("awis_inspect", "unknown_artifact", artifact="providers.go", **short)
    call("awis_inspect", "reference_unavailable", artifact="README.md",
         **(short | {"specification": "ref:madeup"}))
    # Obtain all bytes of the largest artifact without widening a preview.
    artifact, content = "bindings_gen.go", b""
    while True:
        page = call("awis_inspect", artifact=artifact, **short)
        assert page["offset"] == len(content)
        block = page["preview"].encode()
        assert 0 < len(block) <= 8192
        content += block
        if not page["truncated"]:
            break
        artifact = page["next_artifact"]
    assert len(content) > 8192 and content == (root / "parcel/bindings_gen.go").read_bytes()
    assert hashlib.sha256(content).hexdigest() == created["artifact_sha256"]["parcel/bindings_gen.go"]
    (root / "parcel/contracts_gen.go").write_text("changed")
    call("awis_inspect", "evidence_mismatch", artifact="step:lookup", **short)
    return evidence


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="awis-mcp-development-") as temp:
        root = Path(temp)
        command = [str(binary), "mcp", "serve", "--development", "--stdio", "--workspace", temp]
        with subprocess.Popen(command, cwd=temp, env={}, stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE, text=True) as process:
            try:
                evidence = verify(MCPClient(process), root)
            finally:
                process.stdin.close()
                try:
                    assert process.wait(timeout=10) == 0
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
                    raise
    print(json.dumps(evidence, indent=2))


if __name__ == "__main__":
    main()
