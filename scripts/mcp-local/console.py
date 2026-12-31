"""Run the existing tunnel with bounded readiness checks, or serve local controls."""
from datetime import datetime
import html
import http.client
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
import re
from pathlib import Path
import socket
import subprocess
import sys
import time

RELEASE = Path(__file__).resolve().parent
DATA = RELEASE.parent.parent
CONFIG = Path.home() / ".config/awis-mcp"
RUNTIME = Path(os.environ.get("XDG_RUNTIME_DIR", f"/run/user/{os.getuid()}")) / "awis-mcp"
STATUS = RUNTIME / "status.json"
TUNNEL = "awis-mcp-tunnel.service"
ADDRESS = "127.0.0.1:8794"
ORIGIN = f"http://{ADDRESS}"


class HealthConnection(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(self.timeout)
        self.sock.connect(str(RUNTIME / "health.sock"))


def probe():
    connection = HealthConnection("localhost", timeout=2)
    try:
        connection.request("GET", "/health?details=true")
        health = json.loads(connection.getresponse().read(65536))
        control = health["components"]["control-plane"]["details"]
        mcp = health["components"]["mcp"]["details"]
        # The client's ready flag can remain true during control-plane backoff.
        # Use recent poll evidence as a separate signal, including after wake.
        last_success = control.get("last_success")
        recent = bool(last_success) and (
            time.time() - datetime.fromisoformat(last_success).timestamp() < 90
        )
        return {
            "healthz": health["live"] is True, "readyz": health["ready"] is True,
            "polling": recent and control.get("consecutive_failures", 0) == 0,
            "server_running": mcp.get("child_state") == "running",
            "discovery_observed": mcp.get("tools_list", {}).get("ok") is True,
        }
    except (OSError, http.client.HTTPException, ValueError, TypeError, KeyError):
        return dict.fromkeys(
            ("healthz", "readyz", "polling", "server_running", "discovery_observed"), False,
        )
    finally:
        connection.close()

def tunnel():
    (RUNTIME / "health.sock").unlink(missing_ok=True)
    key = Path(os.environ["CREDENTIALS_DIRECTORY"]) / "runtime-key"
    client = (CONFIG / "client").read_text().strip()
    # The client validates secret references while loading the profile, before
    # applying command-line overrides. Resolve the legacy reference without
    # placing the credential value in either the profile or the environment.
    profile = RUNTIME / "profile.yaml"
    source = (CONFIG / "profile.yaml").read_text()
    profile.write_text(re.sub(
        r'(?m)^(\s*api_key:\s*["\']?)env:CONTROL_PLANE_API_KEY(?=["\' \t\r\n]|$)',
        lambda match: match[1] + f"file:{key}",
        source,
    ))
    command = (
        f"/usr/bin/env -i {RELEASE}/awis mcp serve --stdio --development "
        f"--workspace {DATA}/remote-bundles --qualification-dir {DATA}/remote-jobs"
    )
    args = [
        client, "run", "--profile-file", str(profile),
        "--control-plane.api-key", f"file:{key}",
        "--mcp.command", command, "--mcp.stdio-failure-policy=exit",
        "--health.unix-socket", str(RUNTIME / "health.sock"),
        "--admin-ui.enabled=false", "--open-web-ui=false",
        "--log.file=stdout", "--log.http-raw-unsafe=false",
        "--harpoon.capture-payloads=false", "--tracing.enabled=false",
    ]
    # Keep upstream payloads and credential-bearing diagnostics out of the journal.
    # Journal messages below contain only transitions and numeric exit status.
    child = subprocess.Popen(
        args, env={"PATH": "/usr/bin:/bin", "HOME": str(Path.home())},
        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    previous = None
    unready_since = time.monotonic()
    try:
        while child.poll() is None:
            state = probe()
            if state != previous:
                print("Tunnel " + " ".join(f"{name}={value}" for name, value in state.items()), flush=True)
                previous = state
            tmp = STATUS.with_suffix(".new")
            tmp.write_text(json.dumps({
                **state, "revision": RELEASE.name, "checked": time.time(),
            }))
            tmp.replace(STATUS)
            now = time.monotonic()
            if state["readyz"] and state["polling"] and state["server_running"]:
                unready_since = now
            elif now - unready_since >= 120:
                print("Tunnel remained unhealthy or disconnected for 120 seconds. Restarting.", flush=True)
                return 1
            try:
                child.wait(timeout=5)
            except subprocess.TimeoutExpired:
                pass
        print(f"Tunnel client exited with status {child.returncode}", flush=True)
        return 1
    finally:
        if child.poll() is None:
            child.terminate()
            try:
                child.wait(timeout=3)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()
        STATUS.unlink(missing_ok=True)


def call(args):
    try:
        return subprocess.run(args, capture_output=True, text=True, timeout=8, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return subprocess.CompletedProcess(args, 1, "")


class Dashboard(BaseHTTPRequestHandler):
    timeout = 3

    def valid_host(self):
        return self.headers.get_all("Host") == [ADDRESS]

    def do_GET(self):
        if not self.valid_host():
            self.send_error(403)
            return
        if self.path not in ("/", "/?failed=1"):
            self.send_error(404)
            return
        service = call(["/usr/bin/systemctl", "--user", "is-active", TUNNEL]).stdout.strip()
        try:
            status = json.loads(STATUS.read_text())
            if service != "active" or time.time() - status["checked"] > 20:
                status = {}
        except (OSError, ValueError, KeyError):
            status = {}
        journal = call([
            "/usr/bin/journalctl", "--user", "-u", TUNNEL, "-n", "20", "--no-pager", "-o", "cat",
        ]).stdout
        page = (RELEASE / "dashboard.html").read_text().format(
            service=html.escape(service or "unavailable"),
            running=html.escape(status.get("revision", "Unavailable")),
            installed=html.escape((DATA / "current").resolve().name),
            health="Healthy" if status.get("healthz") else "Unavailable",
            ready="Ready" if status.get("readyz") else "Unavailable",
            polling="Recent successful poll" if status.get("polling") else "No recent successful poll",
            child="Running" if status.get("server_running") else "Unavailable",
            discovery="Observed" if status.get("discovery_observed") else "Awaiting discovery",
            logs=html.escape(journal or "No connection events recorded."),
            feedback='<p role="alert">Service action failed. Check the connection log.</p>'
                     if self.path == "/?failed=1" else "",
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(page)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
        self.end_headers()
        self.wfile.write(page)

    def do_POST(self):
        if not self.valid_host() or self.headers.get_all("Origin") != [ORIGIN]:
            self.send_error(403)
            return
        actions = {
            "/start": ["enable", "--now"],
            "/stop": ["disable", "--now"],
            "/restart": ["restart"],
        }
        action = actions.get(self.path)
        if action is None:
            self.send_error(404)
            return
        if self.path != "/stop" and not all((CONFIG / name).is_file() for name in ("profile.yaml", "runtime-key", "client")):
            failed = True
        else:
            failed = call(["/usr/bin/systemctl", "--user", *action, TUNNEL]).returncode != 0
        self.send_response(303)
        self.send_header("Location", "/?failed=1" if failed else "/")
        self.end_headers()

    def log_message(self, _format, *_args):
        pass


if __name__ == "__main__":
    if sys.argv[1:] == ["tunnel"]:
        try:
            sys.exit(tunnel())
        except (OSError, KeyError, ValueError):
            sys.exit("Could not launch the tunnel. Check the local profile, client path and runtime credential.")
    if sys.argv[1:] == ["dashboard"]:
        with HTTPServer(("127.0.0.1", 8794), Dashboard) as server:
            server.serve_forever()
    else:
        sys.exit("Expected tunnel or dashboard")
