#!/usr/bin/env python3
"""Stdio JSON-RPC client for the installed AWIS v1.0.0 managed MCP server.

Uses isolated campaign workspace and qualification directories so existing
remote-bundles / remote-jobs remain untouched.
"""

import hashlib
import json
import os
import subprocess
import time
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

AWIS_BIN = "/home/virus/.local/share/awis-mcp/releases/d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00/awis"
EXPECTED_REVISION = "d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00"
CAMPAIGN_ROOT = Path("/mnt/data/projects/AWIS/stage2-campaign")
BUNDLES_DIR = CAMPAIGN_ROOT / "bundles"
JOBS_DIR = CAMPAIGN_ROOT / "jobs"


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_str(text: str) -> str:
    return sha256_bytes(text.encode("utf-8"))


class AwisMCPClient:
    def __init__(self, bundles_dir: Path = BUNDLES_DIR, jobs_dir: Path = JOBS_DIR, binary: str = AWIS_BIN):
        self.bundles_dir = Path(bundles_dir)
        self.jobs_dir = Path(jobs_dir)
        self.binary = binary
        self.proc: Optional[subprocess.Popen] = None
        self._next_id = 1
        self.call_log: List[Dict[str, Any]] = []

    def __enter__(self) -> "AwisMCPClient":
        self.start()
        return self

    def __exit__(self, exc_type, exc, tb) -> None:
        self.close()

    def start(self) -> Dict[str, Any]:
        self.bundles_dir.mkdir(parents=True, exist_ok=True)
        self.jobs_dir.mkdir(parents=True, exist_ok=True)
        os.chmod(self.bundles_dir, 0o700)
        os.chmod(self.jobs_dir, 0o700)
        self.proc = subprocess.Popen(
            [
                self.binary,
                "mcp",
                "serve",
                "--stdio",
                "--development",
                "--workspace",
                str(self.bundles_dir),
                "--qualification-dir",
                str(self.jobs_dir),
            ],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            bufsize=1,
            env={"LANG": "C", "PATH": "/usr/bin:/bin"},
        )
        init_res = self._rpc(
            "initialize",
            {
                "protocolVersion": "2025-11-25",
                "capabilities": {},
                "clientInfo": {"name": "stage2-campaign-driver", "version": "1.0.0"},
            },
        )
        self._notify("notifications/initialized", {})
        return init_res

    def close(self) -> None:
        if self.proc is not None:
            try:
                if self.proc.stdin:
                    self.proc.stdin.close()
            except Exception:
                pass
            try:
                self.proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait(timeout=5)
            self.proc = None

    def _notify(self, method: str, params: Dict[str, Any]) -> None:
        assert self.proc is not None and self.proc.stdin is not None
        frame = json.dumps({"jsonrpc": "2.0", "method": method, "params": params}, separators=(",", ":"))
        self.proc.stdin.write(frame + "\n")
        self.proc.stdin.flush()

    def _rpc(self, method: str, params: Optional[Dict[str, Any]] = None) -> Dict[str, Any]:
        assert self.proc is not None and self.proc.stdin is not None and self.proc.stdout is not None
        req_id = self._next_id
        self._next_id += 1
        payload: Dict[str, Any] = {"jsonrpc": "2.0", "id": req_id, "method": method}
        if params is not None:
            payload["params"] = params
        req_line = json.dumps(payload, separators=(",", ":"))
        t0 = time.monotonic()
        self.proc.stdin.write(req_line + "\n")
        self.proc.stdin.flush()
        resp_line = self.proc.stdout.readline()
        elapsed_ms = (time.monotonic() - t0) * 1000.0
        if not resp_line:
            stderr = self.proc.stderr.read() if self.proc.stderr else ""
            raise RuntimeError(f"MCP server closed stdout on {method}. stderr={stderr!r}")
        resp = json.loads(resp_line)
        self.call_log.append({
            "method": method,
            "name": (params or {}).get("name"),
            "req_bytes": len(req_line.encode("utf-8")),
            "resp_bytes": len(resp_line.encode("utf-8")),
            "elapsed_ms": round(elapsed_ms, 3),
        })
        if "error" in resp and resp["error"] is not None:
            raise RuntimeError(f"JSON-RPC error on {method}: {resp['error']}")
        return resp["result"]

    def list_tools(self) -> List[Dict[str, Any]]:
        return self._rpc("tools/list", {})["tools"]

    def call_tool(self, name: str, arguments: Dict[str, Any]) -> Tuple[bool, Any, float, int, int]:
        """Returns (is_error, structured_or_text, elapsed_ms, req_bytes, resp_bytes)."""
        before = len(self.call_log)
        res = self._rpc("tools/call", {"name": name, "arguments": arguments})
        entry = self.call_log[before]
        is_err = bool(res.get("isError", False))
        sc = res.get("structuredContent")
        if sc is not None:
            data = sc
        else:
            txt = "".join(c.get("text", "") for c in res.get("content", []))
            try:
                data = json.loads(txt)
            except Exception:
                data = txt
        return is_err, data, entry["elapsed_ms"], entry["req_bytes"], entry["resp_bytes"]

    def wait_for_job(self, job_id: str, poll_interval_s: float = 0.25, timeout_s: float = 210.0) -> Tuple[Dict[str, Any], int]:
        deadline = time.monotonic() + timeout_s
        polls = 0
        while time.monotonic() < deadline:
            is_err, data, _, _, _ = self.call_tool("qualification_result", {"id": job_id})
            polls += 1
            if is_err:
                raise RuntimeError(f"qualification_result error for {job_id}: {data}")
            status = data.get("status")
            if status not in ("running", "cancelling"):
                return data, polls
            time.sleep(poll_interval_s)
        raise TimeoutError(f"Timed out waiting for qualification job {job_id}")


if __name__ == "__main__":
    with AwisMCPClient() as client:
        tools = client.list_tools()
        is_err, disc, disc_ms, _, _ = client.call_tool("discover", {})
        is_err_l, jobs, jobs_ms, _, _ = client.call_tool("qualification_list", {})
        out = {
            "tool_count": len(tools),
            "tool_names": [t["name"] for t in tools],
            "discover_error": is_err,
            "discover_ms": disc_ms,
            "discover": disc,
            "qualification_list_error": is_err_l,
            "qualification_list_ms": jobs_ms,
            "qualification_list": jobs,
        }
        out_path = CAMPAIGN_ROOT / "ledger" / "baseline_discover.json"
        out_path.write_text(json.dumps(out, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({
            "tool_count": len(tools),
            "tool_names": out["tool_names"],
            "revision": disc.get("revision"),
            "qualification_mode": disc.get("qualification", {}).get("mode"),
            "generated_configured": disc.get("qualification", {}).get("generated_configured"),
            "jobs_count": len(jobs.get("jobs", [])),
            "discover_ms": disc_ms,
        }, indent=2))
