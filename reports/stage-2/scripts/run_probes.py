#!/usr/bin/env python3
"""Phase 4 supplementary boundary probes (outside the 29 primary designs)."""

import json
import sys
import time
from pathlib import Path
from typing import Any, Dict, List

sys.path.insert(0, str(Path(__file__).resolve().parent))
from mcp_client import AwisMCPClient, BUNDLES_DIR, CAMPAIGN_ROOT, sha256_bytes


def chain(n: int, wf_id: str = "probe-chain") -> Dict[str, Any]:
    steps = []
    for i in range(n):
        im = {"x": "workflow.inputs.x"} if i == 0 else {"x": f"steps.s-{i-1}.outputs.x"}
        steps.append({"id": f"s-{i}", "effect": "pure", "inputs": im, "outputs": {"x": "string"}})
    return {"schema_version": 2, "namespace": "probe", "id": wf_id, "version": "1.0.0", "name": f"Chain {n}", "inputs": ["x"], "steps": steps}


def fork(k: int, wf_id: str = "probe-fork") -> Dict[str, Any]:
    steps = [{"id": "root", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"x": "string"}}]
    routes = []
    join_in = {}
    for i in range(k):
        sid = f"arm-{i}"
        steps.append({"id": sid, "effect": "pure", "inputs": {"x": "steps.root.outputs.x"}, "outputs": {"y": "string"}})
        routes.append({"from": "root", "to": sid})
        routes.append({"from": sid, "to": "join"})
        join_in[f"p{i}"] = f"steps.{sid}.outputs.y"
    steps.append({"id": "join", "effect": "pure", "inputs": join_in, "outputs": {"z": "string"}})
    return {"schema_version": 2, "namespace": "probe", "id": wf_id, "version": "1.0.0", "name": f"Fork {k}", "inputs": ["x"], "steps": steps, "routes": routes}


def probe_validate(client: AwisMCPClient, probe_id: str, label: str, spec_raw: str, expect_ok: bool) -> Dict[str, Any]:
    is_err, data, ms, _, _ = client.call_tool("awis_validate", {"format": "go-requirements", "specification": spec_raw})
    actual_ok = not is_err
    return {
        "probe_id": probe_id,
        "label": label,
        "expected_ok": expect_ok,
        "actual_ok": actual_ok,
        "matched": actual_ok == expect_ok,
        "elapsed_ms": ms,
        "diagnostic": None if actual_ok else data,
    }


def main():
    results: List[Dict[str, Any]] = []
    with AwisMCPClient() as client:
        # P01: Step count boundary (15, 16, 17)
        for n, exp in [(15, True), (16, True), (17, False)]:
            results.append(probe_validate(client, "P01", f"step-count-{n}", json.dumps(chain(n)), exp))

        # P02: Edge count (valid 16-step max vs synthetic 33 transitions)
        p02_spec = fork(4, "probe-edges-33")
        p02_extra_routes = list(p02_spec["routes"])
        for i in range(25):
            p02_extra_routes.append({"from": "root", "to": f"join"})
        p02_spec["routes"] = p02_extra_routes
        results.append(probe_validate(client, "P02", "transitions-33-over-cap", json.dumps(p02_spec), False))

        # P03: Fork width (2, 3, 4, 5)
        for k, exp in [(2, True), (3, True), (4, True), (5, False)]:
            results.append(probe_validate(client, "P03", f"fork-width-{k}", json.dumps(fork(k)), exp))

        # P04: Nested fork
        p04 = {
            "schema_version": 2, "namespace": "probe", "id": "nested-fork", "version": "1.0.0", "name": "Nested", "inputs": ["x"],
            "steps": [
                {"id": "r", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"x": "string"}},
                {"id": "a", "effect": "pure", "inputs": {"x": "steps.r.outputs.x"}, "outputs": {"x": "string"}},
                {"id": "b", "effect": "pure", "inputs": {"x": "steps.r.outputs.x"}, "outputs": {"x": "string"}},
                {"id": "a1", "effect": "pure", "inputs": {"x": "steps.a.outputs.x"}, "outputs": {"x": "string"}},
                {"id": "a2", "effect": "pure", "inputs": {"x": "steps.a.outputs.x"}, "outputs": {"x": "string"}},
                {"id": "j", "effect": "pure", "inputs": {"b": "steps.b.outputs.x", "a1": "steps.a1.outputs.x", "a2": "steps.a2.outputs.x"}, "outputs": {"z": "string"}},
            ],
            "routes": [
                {"from": "r", "to": "a"}, {"from": "r", "to": "b"},
                {"from": "a", "to": "a1"}, {"from": "a", "to": "a2"},
                {"from": "a1", "to": "j"}, {"from": "a2", "to": "j"}, {"from": "b", "to": "j"},
            ],
        }
        results.append(probe_validate(client, "P04", "nested-fork", json.dumps(p04), False))

        # P05: Alternative merge
        p05 = {
            "schema_version": 2, "namespace": "probe", "id": "alt-merge", "version": "1.0.0", "name": "Alt merge", "inputs": ["x"],
            "steps": [
                {"id": "d", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"ok": "boolean"}},
                {"id": "t", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                {"id": "f", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                {"id": "m", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"z": "string"}},
            ],
            "routes": [
                {"from": "d", "to": "t", "when": {"output": "ok", "equals": True}},
                {"from": "d", "to": "f", "when": {"output": "ok", "equals": False}},
                {"from": "t", "to": "m"}, {"from": "f", "to": "m"},
            ],
        }
        results.append(probe_validate(client, "P05", "alternative-merge", json.dumps(p05), False))

        # P06: Cycles (2-step cycle + self-loop)
        p06a = {
            "schema_version": 2, "namespace": "probe", "id": "cycle-2", "version": "1.0.0", "name": "Cycle", "inputs": ["x"],
            "steps": [
                {"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                {"id": "b", "effect": "pure", "inputs": {"y": "steps.a.outputs.y"}, "outputs": {"z": "string"}},
            ],
            "routes": [{"from": "a", "to": "b"}, {"from": "b", "to": "a"}],
        }
        p06b = {
            "schema_version": 2, "namespace": "probe", "id": "self-loop", "version": "1.0.0", "name": "Self", "inputs": ["x"],
            "steps": [{"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}],
            "routes": [{"from": "a", "to": "a"}],
        }
        results.append(probe_validate(client, "P06", "cycle-2-step", json.dumps(p06a), False))
        results.append(probe_validate(client, "P06", "cycle-self-loop", json.dumps(p06b), False))

        # P07: Unsupported port types
        for ptype in ["integer", "number", "array", "object"]:
            sp = {"schema_version": 2, "namespace": "probe", "id": "port-type", "version": "1.0.0", "name": "T", "inputs": ["x"],
                  "steps": [{"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": ptype}}]}
            results.append(probe_validate(client, "P07", f"output-type-{ptype}", json.dumps(sp), False))

        # P08: Retry bounds
        for label, eff, ma, exp in [
            ("retry-pure-1", "pure", 1, True),
            ("retry-pure-5", "pure", 5, True),
            ("retry-pure-6", "pure", 6, False),
            ("retry-simulated-2", "simulated", 2, False),
            ("retry-extension-2", "extension", 2, False),
        ]:
            sp = {"schema_version": 2, "namespace": "probe", "id": "retry-b", "version": "1.0.0", "name": "R", "inputs": ["x"],
                  "steps": [{"id": "a", "effect": eff, "max_attempts": ma, "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}]}
            results.append(probe_validate(client, "P08", label, json.dumps(sp), exp))

        # P09: Timeout bounds (native + wait)
        for label, to, exp in [("native-9ms", "9ms", False), ("native-10ms", "10ms", True), ("native-1m", "1m", True), ("native-61s", "61s", False)]:
            sp = {"schema_version": 2, "namespace": "probe", "id": "to-b", "version": "1.0.0", "name": "T", "inputs": ["x"],
                  "steps": [{"id": "a", "effect": "pure", "timeout": to, "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}]}
            results.append(probe_validate(client, "P09", label, json.dumps(sp), exp))
        for label, wt, exp in [("wait-0s", "0s", False), ("wait-999ms", "999ms", False), ("wait-1s", "1s", True), ("wait-1m", "1m", True), ("wait-61s", "61s", False)]:
            sp = {"schema_version": 2, "namespace": "probe", "id": "wt-b", "version": "1.0.0", "name": "W", "inputs": ["x"],
                  "steps": [
                      {"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                      {"id": "w", "wait_timeout": wt, "outputs": {"ack": "string"}},
                  ]}
            results.append(probe_validate(client, "P09", label, json.dumps(sp), exp))

        # P10: Input/output port counts (16 vs 17)
        for n, exp in [(16, True), (17, False)]:
            ins = [f"i_{k}" for k in range(n)]
            sp = {"schema_version": 2, "namespace": "probe", "id": "in-cnt", "version": "1.0.0", "name": "I", "inputs": ins,
                  "steps": [{"id": "a", "effect": "pure", "inputs": {k: f"workflow.inputs.{k}" for k in ins}, "outputs": {"y": "string"}}]}
            results.append(probe_validate(client, "P10", f"workflow-inputs-{n}", json.dumps(sp), exp))
            outs = {f"o_{k}": "string" for k in range(n)}
            sp2 = {"schema_version": 2, "namespace": "probe", "id": "out-cnt", "version": "1.0.0", "name": "O", "inputs": ["x"],
                   "steps": [{"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": outs}]}
            results.append(probe_validate(client, "P10", f"step-outputs-{n}", json.dumps(sp2), exp))

        # P11: Compensation constraints
        for label, st_extra, extra_routes, exp in [
            ("comp-pure", {"effect": "pure", "compensate": True}, None, False),
            ("comp-false", {"effect": "simulated", "compensate": False}, None, False),
            ("comp-valid-sim", {"effect": "simulated", "compensate": True}, None, True),
            ("comp-with-on-error", {"effect": "simulated", "compensate": True}, [{"from": "a", "to": "b"}], True),
        ]:
            sp = {"schema_version": 2, "namespace": "probe", "id": "comp-b", "version": "1.0.0", "name": "C", "inputs": ["x"],
                  "steps": [
                      {"id": "a", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}, **st_extra},
                      {"id": "b", "effect": "pure", "inputs": {"y": "steps.a.outputs.y"}, "outputs": {"z": "string"}},
                  ]}
            if extra_routes:
                sp["routes"] = extra_routes
            results.append(probe_validate(client, "P11", label, json.dumps(sp), exp))

        p11_err = {
            "schema_version": 2, "namespace": "probe", "id": "comp-err", "version": "1.0.0", "name": "CE", "inputs": ["x"],
            "steps": [
                {"id": "a", "effect": "simulated", "compensate": True, "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                {"id": "b", "effect": "pure", "inputs": {"y": "steps.a.outputs.y"}, "outputs": {"z": "string"}},
                {"id": "e", "effect": "simulated", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"err": "string"}},
            ],
            "routes": [{"from": "a", "to": "b"}, {"from": "b", "to": "e", "on_error": True}],
        }
        results.append(probe_validate(client, "P11", "comp-with-on-error-branch", json.dumps(p11_err), False))

        # P12: JSON strictness & size limits
        results.append(probe_validate(client, "P12", "duplicate-key", '{"schema_version":2,"namespace":"probe","id":"d","id":"d","version":"1.0.0","name":"D","inputs":["x"],"steps":[{"id":"a","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}]}', False))
        results.append(probe_validate(client, "P12", "null-field", '{"schema_version":2,"namespace":"probe","id":"n","version":"1.0.0","name":"N","inputs":["x"],"routes":null,"steps":[{"id":"a","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}]}', False))
        results.append(probe_validate(client, "P12", "uppercase-key", '{"schema_version":2,"Namespace":"probe","id":"u","version":"1.0.0","name":"U","inputs":["x"],"steps":[{"id":"a","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}]}', False))
        results.append(probe_validate(client, "P12", "over-64kib", json.dumps({"schema_version": 2, "namespace": "probe", "id": "big", "version": "1.0.0", "name": "B" * 66000, "inputs": ["x"], "steps": [{"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}]}), False))
        results.append(probe_validate(client, "P12", "bad-semver", json.dumps({"schema_version": 2, "namespace": "probe", "id": "sv", "version": "1.0", "name": "SV", "inputs": ["x"], "steps": [{"id": "a", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}]}), False))

        # P18: Reserved names & Go name collisions
        p18a = {"schema_version": 2, "namespace": "probe", "id": "res-in", "version": "1.0.0", "name": "RI", "inputs": ["x"],
                "steps": [{"id": "inputs", "effect": "pure", "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}}]}
        p18b = {"schema_version": 2, "namespace": "probe", "id": "col-undo", "version": "1.0.0", "name": "CU", "inputs": ["x"],
                "steps": [
                    {"id": "pay", "effect": "simulated", "compensate": True, "inputs": {"x": "workflow.inputs.x"}, "outputs": {"y": "string"}},
                    {"id": "undo-pay", "effect": "pure", "inputs": {"y": "steps.pay.outputs.y"}, "outputs": {"z": "string"}},
                ]}
        p18c = {"schema_version": 2, "namespace": "probe", "id": "col-go", "version": "1.0.0", "name": "CG", "inputs": ["a_b", "a__b"],
                "steps": [{"id": "s", "effect": "pure", "inputs": {"x": "workflow.inputs.a_b"}, "outputs": {"y": "string"}}]}
        results.append(probe_validate(client, "P18", "reserved-step-id-inputs", json.dumps(p18a), False))
        results.append(probe_validate(client, "P18", "undo-method-collision", json.dumps(p18b), False))
        results.append(probe_validate(client, "P18", "go-name-collision", json.dumps(p18c), False))

        # P13: Determinism / Reproducibility check on 3 representative workflows
        repro_results = []
        for orig_wf, orig_bundle, alt_sub in [
            ("B08", "stage2-b08-batch-traveler", None),
            ("I06", "stage2-i06-telecom-provision", None),
            ("A01", "stage2-a01-alt-linear", "alternatives/linear-saga/spec.json"),
        ]:
            if alt_sub:
                spec_path = CAMPAIGN_ROOT / "workflows" / orig_wf / alt_sub
            else:
                spec_path = CAMPAIGN_ROOT / "workflows" / orig_wf / "original_spec.json"
            raw = json.dumps(json.loads(spec_path.read_text(encoding="utf-8")), separators=(",", ":"))
            repro_bundle = f"stage2-repro-{orig_wf.lower()}"
            is_err, gdata, gms, _, _ = client.call_tool("awis_generate", {"bundle": repro_bundle, "specification": raw})
            diffs = []
            if not is_err:
                orig_dir = BUNDLES_DIR / orig_bundle
                new_dir = BUNDLES_DIR / repro_bundle
                for f in sorted(orig_dir.iterdir()):
                    h1 = sha256_bytes(f.read_bytes())
                    h2 = sha256_bytes((new_dir / f.name).read_bytes())
                    if h1 != h2:
                        diffs.append({"file": f.name, "orig": h1, "new": h2})
            repro_results.append({
                "workflow": orig_wf,
                "orig_bundle": orig_bundle,
                "repro_bundle": repro_bundle,
                "generate_error": is_err,
                "generate_ms": gms,
                "identical_all_7_files": (not is_err and len(diffs) == 0),
                "diffs": diffs,
            })

        # P14: Qualification suite boundary checks (against B02)
        b02_spec = json.dumps(json.loads((CAMPAIGN_ROOT / "workflows/B02/original_spec.json").read_text()), separators=(",", ":"))
        def b02_case(name, inst=1, val="STU-1", delay=0):
            return {
                "name": name,
                "inputs": {"student_id": val, "course_code": "CS", "prerequisite_waived": True},
                "adapters": {
                    "verify-standing": {"delay_ms": delay, "outputs": {"standing": "ok", "eligible": True}},
                    "check-seat-availability": {"outputs": {"seat_token": "S", "available": True}},
                    "confirm-roster-entry": {"outputs": {"confirmation": "OK"}},
                },
                "instances": inst,
                "expect": {"status": "completed"},
            }
        qual_limits = []
        for label, suite_obj, expect_ok in [
            ("cases-13-over-12", {"cases": [b02_case(f"c{i}") for i in range(13)]}, False),
            ("instances-17-over-16", {"cases": [b02_case("c1", inst=17)]}, False),
            ("delay-3001ms-over-3000", {"cases": [b02_case("c1", delay=3001)]}, False),
            ("value-257b-over-256", {"cases": [b02_case("c1", val="A" * 257)]}, False),
            ("instances-16-at-max", {"cases": [b02_case("c16", inst=16)]}, True),
        ]:
            is_err, qdata, qms, _, _ = client.call_tool(
                "qualification_start",
                {"check": "generated", "bundle": "stage2-b02-course-enrollment", "specification": b02_spec, "suite_json": json.dumps(suite_obj)},
            )
            if not is_err:
                rec, _ = client.wait_for_job(qdata["id"])
                qual_limits.append({"label": label, "expected_ok": expect_ok, "actual_ok": rec["status"] == "passed", "job_id": qdata["id"], "status": rec["status"], "elapsed_ms": rec["elapsed_ms"]})
            else:
                qual_limits.append({"label": label, "expected_ok": expect_ok, "actual_ok": False, "error": qdata})

        # P15: Fixed checks (workflow, concurrency, recovery)
        fixed_results = []
        for chk in ["workflow", "concurrency", "recovery"]:
            is_err, qstart, _, _, _ = client.call_tool("qualification_start", {"check": chk})
            if not is_err:
                rec, _ = client.wait_for_job(qstart["id"])
                fixed_results.append({"check": chk, "job_id": qstart["id"], "status": rec["status"], "elapsed_ms": rec["elapsed_ms"], "truncated": rec.get("truncated", False)})
            else:
                fixed_results.append({"check": chk, "error": qstart})

        # P17: Version coexistence (v1.0.0 vs v2.0.0 of same workflow ID)
        v1 = chain(2, "versioned-sample")
        v2 = chain(3, "versioned-sample")
        v2["version"] = "2.0.0"
        _, g1, _, _, _ = client.call_tool("awis_generate", {"bundle": "stage2-p17-v1", "specification": json.dumps(v1)})
        _, g2, _, _, _ = client.call_tool("awis_generate", {"bundle": "stage2-p17-v2", "specification": json.dumps(v2)})
        v1_h = g1["workflow"]["workflow_sha256"]
        v2_h = g2["workflow"]["workflow_sha256"]
        coexist = {"v1_sha": v1_h, "v2_sha": v2_h, "distinct_hashes": v1_h != v2_h}

    out = {
        "validation_probes": results,
        "validation_passed_match": sum(1 for r in results if r["matched"]),
        "validation_total": len(results),
        "reproducibility": repro_results,
        "qualification_limits": qual_limits,
        "fixed_checks": fixed_results,
        "version_coexistence": coexist,
    }
    out_path = CAMPAIGN_ROOT / "probes" / "probe_results.json"
    out_path.write_text(json.dumps(out, indent=2) + "\n", encoding="utf-8")
    print(f"Validation probes: {out['validation_passed_match']}/{out['validation_total']} matched expectation")
    for r in results:
        if not r["matched"]:
            print(f"  MISMATCH {r['probe_id']} {r['label']}: expected={r['expected_ok']} actual={r['actual_ok']} diag={r['diagnostic']}")
    print("Reproducibility:", [(x["workflow"], x["identical_all_7_files"]) for x in repro_results])
    print("Qualification limits:", [(x["label"], x["actual_ok"], x.get("job_id")) for x in qual_limits])
    print("Fixed checks:", [(x["check"], x.get("status"), x.get("elapsed_ms"), x.get("job_id")) for x in fixed_results])
    print("Version coexistence:", coexist)


if __name__ == "__main__":
    main()
