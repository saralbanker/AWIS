#!/usr/bin/env python3
"""Exercise managed qualification against a temporary workspace and job store."""
import argparse
import copy
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
import time

ROOT = Path(__file__).resolve().parents[2]


def spec(path, label):
    data = json.loads((ROOT / path).read_text())
    data.update(id=label, namespace="qualification-probe", name=label)
    return json.dumps(data)


class Server:
    def __init__(self, binary, workspace, jobs):
        self.process = subprocess.Popen(
            [binary, "mcp", "serve", "--stdio", "--development",
             "--workspace", workspace, "--qualification-dir", jobs],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env={},
        )
        self.next_id = 0
        self.request("initialize", {"protocolVersion": "2025-11-25",
                     "capabilities": {}, "clientInfo": {"name": "probe", "version": "1"}})
        self.request("notifications/initialized", {}, notify=True)

    def request(self, method, params, notify=False):
        self.next_id += 1
        request = {"jsonrpc": "2.0", "method": method, "params": params}
        if not notify:
            request["id"] = self.next_id
        self.process.stdin.write(json.dumps(request) + "\n")
        self.process.stdin.flush()
        if not notify:
            return json.loads(self.process.stdout.readline())["result"]

    def call(self, name, expected_error=None, **arguments):
        result = self.request("tools/call", {"name": name, "arguments": arguments})
        data = result["structuredContent"]
        assert result.get("isError", False) == (expected_error is not None), data
        if expected_error:
            assert data["error"]["code"] == expected_error, data
        return data

    def submit(self, name, raw, cases):
        result = self.call("qualification_start", check="generated", bundle=name,
                           specification=raw, suite_json=json.dumps({"cases": cases}))
        return result["id"]

    def poll(self, job):
        deadline = time.monotonic() + 210
        while time.monotonic() < deadline:
            result = self.call("qualification_result", id=job)
            if result["status"] != "running":
                return result
            time.sleep(.15)
        raise RuntimeError(f"job did not finish: {job}")

    def publish(self, bundle, raw):
        checked = self.call("awis_validate", format="go-requirements", specification=raw)
        self.call("awis_generate", bundle=bundle, specification=checked["specification_ref"])
        self.call("awis_inspect", bundle=bundle, format="go-requirements",
                  specification=checked["specification_ref"], artifact="contracts_gen.go")

    def close(self):
        self.process.stdin.close()
        self.process.wait(timeout=10)


def assert_passed(result, count):
    assert result["status"] == "passed", result
    assert result["build"] == "contract_passed", result
    assert len(result["cases"]) == count
    assert result["execution"]["peak_rss_bytes"] > 0
    assert result["execution"]["wall_ms"] > 0


def verify(binary, workspace, jobs):
    server = Server(binary, workspace, jobs)
    try:
        names = {t["name"] for t in server.request("tools/list", {})["tools"]}
        assert names == {"discover", "inspect", "create", "validate", "test", "awis_validate",
                         "awis_generate", "awis_inspect", "qualification_start", "qualification_result",
                         "qualification_cancel", "qualification_list"}, names
        discovery = server.call("discover")
        assert len(discovery["revision"]) == 40 and discovery["qualification"]["generated_configured"], discovery
        yield {"revision": discovery["revision"], "tools": sorted(names)}

        bad_spec = copy.deepcopy(discovery["qualification"]["requirements_example"])
        bad_spec["steps"][0]["outputs"]["value"] = "number"
        error = server.call("awis_validate", "invalid_requirements", format="go-requirements",
                            specification=json.dumps(bad_spec))
        assert "string or boolean" in error["error"]["message"], error

        legacy = copy.deepcopy(discovery["qualification"]["requirements_example"])
        legacy.update(schema_version=1, id="probe-v1", namespace="qualification-probe")
        legacy = json.dumps(legacy)
        server.publish("probe-v1", legacy)
        legacy_result = server.poll(server.submit("probe-v1", legacy,
                                    discovery["qualification"]["suite_example"]["cases"]))
        assert_passed(legacy_result, 2)
        yield legacy_result

        bundle = "probe-dispatch"
        raw = spec("examples/parcel/specs/dispatch.json", bundle)
        server.publish(bundle, raw)
        good = {
            "name": "fork-route", "inputs": {"reference": "draft", "grams": "1", "express": False},
            "adapters": {
                "lookup": {"outputs": {"zone": "city"}},
                "rate": {"delay_ms": 35, "outputs": {"cents": "200"}},
                "screen": {"delay_ms": 35, "inputs": {"zone": "city"},
                           "outputs": {"permitted": True, "remote": False}},
                "combine": {"copy": {"total": "cents", "allowed": "permitted"}},
                "decide": {"outputs": {"review": False}},
                "automatic": {"outputs": {"label": "accepted"}},
            },
            "expect": {"status": "completed", "outputs": {"automatic": {"label": "accepted"}},
                       "min_parallel": 2},
        }
        concurrent = copy.deepcopy(good)
        concurrent.update(name="concurrent", instances=4)
        retry = copy.deepcopy(good)
        retry.update(name="retry")
        retry["adapters"]["lookup"]["fail_attempts"] = 1
        retry["expect"]["events"] = [
            {"type": "StepFailed", "step": "lookup", "attempt": 1, "code": "handler_error"},
            {"type": "StepCompleted", "step": "lookup", "attempt": 2},
        ]
        fallback = {
            "name": "failure-route", "inputs": good["inputs"],
            "adapters": {"lookup": {"fail_attempts": 2},
                         "unavailable": {"outputs": {"reason": "unavailable"}}},
            "expect": {"status": "completed", "outputs": {"unavailable": {"reason": "unavailable"}},
                       "events": [{"type": "StepFailed", "step": "lookup", "attempt": 2}]},
        }
        native_timeout = copy.deepcopy(fallback)
        native_timeout.update(name="native-timeout-route")
        native_timeout["adapters"]["lookup"] = {"delay_ms": 320, "outputs": {"zone": "city"}}
        native_timeout["expect"]["events"] = [{"type": "StepFailed", "step": "lookup", "code": "timeout"}]
        server.call("qualification_start", "invalid_arguments", check="generated",
                    bundle=bundle, specification=raw, suite_json="{}", code="package main")
        server.call("qualification_start", "invalid_suite", check="generated",
                    bundle=bundle, specification=raw, suite_json=json.dumps({"cases": [dict(good, instances=17)]}))
        dispatch = server.poll(server.submit(bundle, raw, [good, concurrent, retry, fallback, native_timeout]))
        assert_passed(dispatch, 5)
        assert dispatch["cases"][1]["statuses"] == {"completed": 4}
        assert dispatch["cases"][0]["max_parallel_steps_per_instance"] >= 2
        yield dispatch

        bundle = "probe-reservation"
        raw = spec("examples/reservation/requirements.json", bundle)
        config = json.loads(raw)
        config["steps"][2]["wait_timeout"] = "1s"
        raw = json.dumps(config)
        server.publish(bundle, raw)
        hold = {
            "name": "recover-at-wait", "inputs": {"guest": "Lia", "voucher": "test"},
            "adapters": {
                "hold-seat": {"outputs": {"seat": "A1", "held": True}},
                "lock-voucher": {"outputs": {"receipt": "R1"}},
                "confirm": {"inputs": {"approved": True}, "outputs": {"ticket": "T1"}},
            },
            "signals": {"consent": {"approved": True}}, "restart_at_wait": "consent",
            "expect": {"status": "completed", "outputs": {"confirm": {"ticket": "T1"}},
                       "events": [{"type": "SignalReceived"}]},
        }
        timeout = copy.deepcopy(hold)
        timeout.update(name="timeout-compensates", signals={}, restart_at_wait="",
                       expect={"status": "compensated", "undo": ["lock-voucher", "hold-seat"],
                               "events": [{"type": "WorkflowCompensated"}]})
        timeout["adapters"].update({"undo-lock-voucher": {"inputs": {"receipt": "R1"}},
                                    "undo-hold-seat": {"inputs": {"seat": "A1", "held": True}}})
        reverse = server.poll(server.submit(bundle, raw, [hold, timeout]))
        assert_passed(reverse, 2)
        assert reverse["cases"][0]["reopened_at_wait"]
        yield reverse

        wrong = copy.deepcopy(hold)
        wrong["expect"]["outputs"]["confirm"]["ticket"] = "wrong"
        failed = server.poll(server.submit(bundle, raw, [wrong]))
        assert failed["status"] == "failed" and failed["build"] == "contract_passed", failed
        assert "output assertion" in failed["cases"][0]["diagnostic"], failed
        yield failed

        job = server.submit(bundle, raw, [timeout])
        server.call("qualification_cancel", id=job)
        assert server.poll(job)["status"] == "cancelled"
        yield {"cancelled": job}
        fixed = server.call("qualification_start", check="recovery")["id"]
        assert server.poll(fixed)["status"] == "passed"

        server.close()
        server = Server(binary, workspace, jobs)
        assert server.call("qualification_result", id=reverse["id"]) == reverse
        assert reverse["id"] in {job["id"] for job in server.call("qualification_list")["jobs"]}
        yield {"restart_retained": reverse["id"], "approved_recovery": fixed}
    finally:
        server.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path, help="path to managed AWIS binary")
    args = parser.parse_args()
    with TemporaryDirectory() as workspace, TemporaryDirectory() as jobs:
        for receipt in verify(args.binary.resolve(), workspace, jobs):
            print(json.dumps(receipt), flush=True)
