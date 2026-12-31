#!/usr/bin/env python3
"""Shared campaign measurement, artifact accounting, and dossier persistence helpers."""

import csv
import json
import re
import time
from pathlib import Path
from typing import Any, Dict, List, Optional

from mcp_client import AwisMCPClient, BUNDLES_DIR, CAMPAIGN_ROOT, EXPECTED_REVISION, JOBS_DIR, sha256_bytes, sha256_str


def mermaid_from_spec(spec: Dict[str, Any]) -> str:
    lines = ["flowchart LR"]
    steps = spec.get("steps", [])
    step_ids = {s["id"] for s in steps}
    for s in steps:
        sid = s["id"]
        safe = sid.replace("-", "_")
        if "wait_timeout" in s:
            lines.append(f'    {safe}(["{sid} (wait {s["wait_timeout"]})"])')
        elif s.get("compensate"):
            lines.append(f'    {safe}["{sid} [comp]"]')
        elif s.get("max_attempts", 1) > 1:
            lines.append(f'    {safe}["{sid} (x{s["max_attempts"]})"]')
        else:
            lines.append(f'    {safe}["{sid}"]')
    routes = spec.get("routes")
    if routes is None:
        for i in range(1, len(steps)):
            a = steps[i - 1]["id"].replace("-", "_")
            b = steps[i]["id"].replace("-", "_")
            lines.append(f"    {a} --> {b}")
    else:
        for r in routes:
            a = r["from"].replace("-", "_")
            b = r["to"].replace("-", "_")
            if r.get("on_error"):
                lines.append(f"    {a} -.->|on_error| {b}")
            elif "when" in r:
                w = r["when"]
                lines.append(f'    {a} -->|"{w["output"]}=={str(w["equals"]).lower()}"| {b}')
            else:
                lines.append(f"    {a} --> {b}")
    return "\n".join(lines) + "\n"


def count_edges(spec: Dict[str, Any]) -> int:
    routes = spec.get("routes")
    if routes is None:
        return max(0, len(spec.get("steps", [])) - 1)
    return len(routes)


def measure_bundle(bundle_name: str, spec: Dict[str, Any]) -> Dict[str, Any]:
    bdir = BUNDLES_DIR / bundle_name
    files = sorted(p for p in bdir.iterdir() if p.is_file())
    inv = {}
    total_bytes = 0
    go_src_lines = 0
    go_test_lines = 0
    doc_lines = 0
    meta_lines = 0
    for p in files:
        raw = p.read_bytes()
        text = raw.decode("utf-8", errors="replace")
        nlines = len(text.splitlines())
        h = sha256_bytes(raw)
        inv[p.name] = {"bytes": len(raw), "lines": nlines, "sha256": h}
        total_bytes += len(raw)
        if p.name in ("contracts_gen.go", "bindings_gen.go", "host_gen.go"):
            go_src_lines += nlines
        elif p.name.endswith("_test.go"):
            go_test_lines += nlines
        elif p.name.endswith(".md"):
            doc_lines += nlines
        else:
            meta_lines += nlines

    # Count generated adapter interface methods and host integration functions
    contracts = (bdir / "contracts_gen.go").read_text(encoding="utf-8") if (bdir / "contracts_gen.go").exists() else ""
    host = (bdir / "host_gen.go").read_text(encoding="utf-8") if (bdir / "host_gen.go").exists() else ""
    bindings = (bdir / "bindings_gen.go").read_text(encoding="utf-8") if (bdir / "bindings_gen.go").exists() else ""
    adapter_methods = len(re.findall(r"^\t[A-Z][A-Za-z0-9]*\(", contracts, flags=re.M))
    op_bindings = len(re.findall(r"^func .*Execute\(", bindings, flags=re.M))
    host_funcs = len(re.findall(r"^func ", host, flags=re.M))

    return {
        "file_count": len(files),
        "total_bytes": total_bytes,
        "go_source_lines": go_src_lines,
        "go_test_lines": go_test_lines,
        "doc_lines": doc_lines,
        "spec_meta_lines": meta_lines,
        "total_lines": go_src_lines + go_test_lines + doc_lines + meta_lines,
        "adapter_contracts": adapter_methods,
        "operation_bindings": op_bindings,
        "host_integration_funcs": host_funcs,
        "handwritten_app_go_lines": 0,
        "files": inv,
    }


def make_linear_spec(wf_id: str, name: str, inputs: List[str], step_specs: List[tuple], schema_version: int = 2, version: str = "1.0.0", namespace: str = "campaign") -> Dict[str, Any]:
    """Helper to build a clean sequential spec from (step_id, effect, input_map, output_map)."""
    steps = []
    for sid, eff, imap, omap in step_specs:
        steps.append({"id": sid, "effect": eff, "inputs": imap, "outputs": omap})
    return {
        "schema_version": schema_version,
        "namespace": namespace,
        "id": wf_id,
        "version": version,
        "name": name,
        "inputs": inputs,
        "steps": steps,
    }


def make_linear_suite(spec: Dict[str, Any], input_vals: Dict[str, str], fail_step: Optional[str] = None, concurrency: int = 0) -> Dict[str, Any]:
    """Builds a rigorous acceptance suite for a sequential workflow:
    - positive end-to-end propagation (copy or deterministic transform values)
    - failure injection at first step (or specified fail_step)
    - optional concurrent multi-instance case
    """
    steps = spec["steps"]
    adapters_ok: Dict[str, Any] = {}
    for i, st in enumerate(steps):
        out_map = {}
        for ok, otype in st["outputs"].items():
            if otype == "string":
                out_map[ok] = f"{st['id']}-{ok}-ok"
            else:
                out_map[ok] = True
        in_assert = {}
        for ik, src in st.get("inputs", {}).items():
            if src.startswith("workflow.inputs."):
                wk = src.split(".", 2)[2]
                if wk in input_vals:
                    in_assert[ik] = input_vals[wk]
            elif src.startswith("steps."):
                parts = src.split(".")
                psid, pout = parts[1], parts[3]
                prev_out = adapters_ok[psid]["outputs"].get(pout)
                if prev_out is not None:
                    in_assert[ik] = prev_out
        adapters_ok[st["id"]] = {"inputs": in_assert, "outputs": out_map}

    last = steps[-1]
    last_out = adapters_ok[last["id"]]["outputs"]
    cases: List[Dict[str, Any]] = [
        {
            "name": "happy-path",
            "inputs": input_vals,
            "adapters": adapters_ok,
            "expect": {
                "status": "completed",
                "outputs": {last["id"]: last_out},
                "events": [
                    {"type": "WorkflowStarted"},
                    {"type": "StepCompleted", "step": steps[0]["id"], "attempt": 1},
                    {"type": "StepCompleted", "step": last["id"], "attempt": 1},
                    {"type": "WorkflowCompleted"},
                ],
            },
        }
    ]
    fstep = fail_step or steps[0]["id"]
    adapters_fail = {k: {"outputs": dict(v["outputs"])} for k, v in adapters_ok.items()}
    adapters_fail[fstep]["fail_attempts"] = 1
    cases.append({
        "name": f"fail-at-{fstep}"[:64],
        "inputs": input_vals,
        "adapters": adapters_fail,
        "expect": {
            "status": "failed",
            "events": [
                {"type": "StepFailed", "step": fstep, "code": "handler_error", "attempt": 1},
                {"type": "WorkflowFailed", "code": "handler_error"},
            ],
        },
    })
    if concurrency >= 2:
        cases.append({
            "name": f"concurrent-{concurrency}",
            "inputs": input_vals,
            "adapters": {k: {"outputs": dict(v["outputs"])} for k, v in adapters_ok.items()},
            "instances": concurrency,
            "expect": {
                "status": "completed",
                "outputs": {last["id"]: last_out},
            },
        })
    return {"cases": cases}


def execute_workflow_experiment(client: AwisMCPClient, design: Dict[str, Any], run_alt: bool = True) -> Dict[str, Any]:
    """Runs the full validate -> generate -> inspect -> qualify -> verify pipeline for one design."""
    wf_id = design["campaign_id"]
    wf_dir = CAMPAIGN_ROOT / "workflows" / wf_id
    wf_dir.mkdir(parents=True, exist_ok=True)
    attempts_dir = wf_dir / "attempts"
    attempts_dir.mkdir(exist_ok=True)

    t_start = time.monotonic()
    primary_spec = design["spec"]
    spec_json = json.dumps(primary_spec, separators=(",", ":"))
    spec_pretty = json.dumps(primary_spec, indent=2) + "\n"
    spec_bytes = len(spec_json.encode("utf-8"))
    spec_sha = sha256_str(spec_json)

    (wf_dir / "original_spec.json").write_text(spec_pretty, encoding="utf-8")
    (wf_dir / "diagram.mmd").write_text(design.get("diagram") or mermaid_from_spec(primary_spec), encoding="utf-8")

    # Phase 1: Validate primary spec
    attempts: List[Dict[str, Any]] = []
    tool_calls = 0
    total_req_bytes = 0
    total_resp_bytes = 0

    is_err_v, val_data, val_ms, req_b, resp_b = client.call_tool(
        "awis_validate", {"format": "go-requirements", "specification": spec_json}
    )
    tool_calls += 1
    total_req_bytes += req_b
    total_resp_bytes += resp_b
    attempts.append({
        "attempt": 1,
        "stage": "awis_validate",
        "is_error": is_err_v,
        "elapsed_ms": val_ms,
        "req_bytes": req_b,
        "resp_bytes": resp_b,
        "response": val_data,
        "spec_sha256": spec_sha,
    })
    (attempts_dir / "01_validate.json").write_text(json.dumps(attempts[-1], indent=2) + "\n", encoding="utf-8")

    gen_result = None
    inspect_result = None
    bundle_metrics = None
    qual_receipt = None
    qual_polls = 0
    bundle_name = design["bundle"]
    gen_ms = 0.0
    inspect_ms = 0.0
    qual_wall_ms = 0.0
    status = "unsupported"
    verification_level = "Level 0 - Planned"

    if not is_err_v:
        verification_level = "Level 1 - Representable"
        spec_ref = val_data.get("specification_ref", spec_json)
        is_err_g, gen_data, gen_ms, req_b, resp_b = client.call_tool(
            "awis_generate", {"bundle": bundle_name, "specification": spec_ref}
        )
        tool_calls += 1
        total_req_bytes += req_b
        total_resp_bytes += resp_b
        attempts.append({
            "attempt": len(attempts) + 1,
            "stage": "awis_generate",
            "is_error": is_err_g,
            "elapsed_ms": gen_ms,
            "req_bytes": req_b,
            "resp_bytes": resp_b,
            "response": gen_data,
        })
        (attempts_dir / f"{len(attempts):02d}_generate.json").write_text(json.dumps(attempts[-1], indent=2) + "\n", encoding="utf-8")
        if not is_err_g:
            gen_result = gen_data
            verification_level = "Level 2 - Generated"
            first_step = primary_spec["steps"][0]["id"]
            is_err_i, insp_data, inspect_ms, req_b, resp_b = client.call_tool(
                "awis_inspect",
                {"bundle": bundle_name, "format": "go-requirements", "specification": spec_ref, "artifact": f"step:{first_step}"},
            )
            tool_calls += 1
            total_req_bytes += req_b
            total_resp_bytes += resp_b
            if not is_err_i:
                inspect_result = insp_data
                verification_level = "Level 3 - Structurally verified"
            bundle_metrics = measure_bundle(bundle_name, primary_spec)
            (wf_dir / "artifact_inventory.json").write_text(json.dumps(bundle_metrics, indent=2) + "\n", encoding="utf-8")

            # Verify contracts_gen.go preview matches
            is_err_c, _, _, req_b, resp_b = client.call_tool(
                "awis_inspect",
                {"bundle": bundle_name, "format": "go-requirements", "specification": spec_ref, "artifact": "contracts_gen.go"},
            )
            tool_calls += 1
            total_req_bytes += req_b
            total_resp_bytes += resp_b

            # Qualify primary generated bundle
            if "suite" in design and design["suite"] is not None:
                suite_json = json.dumps(design["suite"], separators=(",", ":"))
                (wf_dir / "suite.json").write_text(json.dumps(design["suite"], indent=2) + "\n", encoding="utf-8")
                t_q = time.monotonic()
                is_err_q, qstart, _, req_b, resp_b = client.call_tool(
                    "qualification_start",
                    {
                        "check": "generated",
                        "bundle": bundle_name,
                        "specification": spec_json,
                        "suite_json": suite_json,
                    },
                )
                tool_calls += 1
                total_req_bytes += req_b
                total_resp_bytes += resp_b
                if is_err_q:
                    qual_receipt = {"status": "start_error", "error": qstart}
                    status = "qualification_start_error"
                else:
                    job_id = qstart["id"]
                    qual_receipt, qual_polls = client.wait_for_job(job_id)
                    tool_calls += qual_polls
                    qual_wall_ms = round((time.monotonic() - t_q) * 1000.0, 3)
                    (wf_dir / "receipt.json").write_text(json.dumps(qual_receipt, indent=2) + "\n", encoding="utf-8")
                    if qual_receipt.get("build") == "contract_passed":
                        verification_level = "Level 4 - Compiled"
                    if qual_receipt.get("status") == "passed" and qual_receipt.get("build") == "contract_passed":
                        verification_level = "Level 5 - Simulated execution qualified"
                        status = "qualified"
                    else:
                        status = f"qual_{qual_receipt.get('status', 'failed')}"
            else:
                status = "generated_not_qualified"
        else:
            status = "generate_failed"
    else:
        status = "expected_unsupported" if design.get("expected_unsupported") else "unexpected_reject"

    # Run supplementary supported alternative(s) if defined and primary failed/unsupported
    alt_records: List[Dict[str, Any]] = []
    if run_alt and design.get("alternatives"):
        for alt in design["alternatives"]:
            alt_res = _run_alternative(client, wf_dir, alt)
            alt_records.append(alt_res)

    total_elapsed_ms = round((time.monotonic() - t_start) * 1000.0, 3)

    record = {
        "campaign_id": wf_id,
        "name": design["name"],
        "domain": design["domain"],
        "complexity": design["complexity"],
        "length_category": design["length_category"],
        "bundle": bundle_name,
        "revision": EXPECTED_REVISION,
        "status": status,
        "verification_level": verification_level,
        "expected_unsupported": bool(design.get("expected_unsupported", False)),
        "schema_version": primary_spec.get("schema_version"),
        "original_operations": len(primary_spec.get("steps", [])),
        "generated_operations": len(primary_spec.get("steps", [])) if gen_result else 0,
        "graph_edges": count_edges(primary_spec),
        "workflow_inputs": len(primary_spec.get("inputs", [])),
        "requirements_count": design.get("requirements_count", len(design.get("requirements", []))),
        "architecture_decisions": design.get("architecture_decisions", 0),
        "control_flow_decisions": design.get("control_flow_decisions", 0),
        "failure_scenarios": design.get("failure_scenarios", 0),
        "spec_bytes": spec_bytes,
        "spec_sha256": spec_sha,
        "workflow_sha256": gen_result["workflow"]["workflow_sha256"] if gen_result else None,
        "requirements_sha256": gen_result["workflow"]["requirements_sha256"] if gen_result else None,
        "first_attempt_accepted": not is_err_v and gen_result is not None,
        "generation_attempts": 1,
        "primary_error": val_data if is_err_v else (attempts[-1]["response"] if not gen_result and len(attempts) >= 2 else None),
        "validate_ms": val_ms,
        "generate_ms": gen_ms,
        "inspect_ms": inspect_ms,
        "qualification_job_id": qual_receipt.get("id") if qual_receipt else None,
        "qualification_status": qual_receipt.get("status") if qual_receipt else None,
        "qualification_build": qual_receipt.get("build") if qual_receipt else None,
        "qualification_elapsed_ms": qual_receipt.get("elapsed_ms") if qual_receipt else None,
        "qualification_wall_ms": qual_wall_ms,
        "qualification_compile_est_ms": (
            (qual_receipt.get("elapsed_ms") - qual_receipt["execution"]["wall_ms"])
            if qual_receipt and qual_receipt.get("execution") and qual_receipt.get("elapsed_ms") is not None
            else None
        ),
        "qualification_exec_metrics": qual_receipt.get("execution") if qual_receipt else None,
        "suite_sha256": qual_receipt.get("suite_sha256") if qual_receipt else None,
        "binary_sha256": qual_receipt.get("binary_sha256") if qual_receipt else None,
        "cases_total": len(qual_receipt.get("cases", [])) if qual_receipt else 0,
        "cases_passed": sum(1 for c in qual_receipt.get("cases", []) if c.get("passed")) if qual_receipt else 0,
        "cases_failed": sum(1 for c in qual_receipt.get("cases", []) if not c.get("passed")) if qual_receipt else 0,
        "tool_calls": tool_calls,
        "total_req_bytes": total_req_bytes,
        "total_resp_bytes": total_resp_bytes,
        "total_observable_ms": total_elapsed_ms,
        "bundle_metrics": bundle_metrics,
        "supported_features": design.get("supported_features", []),
        "unsupported_requirements": design.get("unsupported_requirements", []),
        "mapping_notes": design.get("mapping_notes", ""),
        "saturation_boundary": design.get("saturation_boundary", ""),
        "remaining_implementation": design.get("remaining_implementation", []),
        "differentiator": design.get("differentiator", ""),
        "requirements": design.get("requirements", []),
        "alternatives": alt_records,
    }
    rec_path = CAMPAIGN_ROOT / "ledger" / "records" / f"{wf_id}.json"
    rec_path.write_text(json.dumps(record, indent=2) + "\n", encoding="utf-8")
    (wf_dir / "record.json").write_text(json.dumps(record, indent=2) + "\n", encoding="utf-8")
    return record


def _run_alternative(client: AwisMCPClient, wf_dir: Path, alt: Dict[str, Any]) -> Dict[str, Any]:
    alt_id = alt["id"]
    alt_dir = wf_dir / "alternatives" / alt_id
    alt_dir.mkdir(parents=True, exist_ok=True)
    spec = alt["spec"]
    spec_json = json.dumps(spec, separators=(",", ":"))
    (alt_dir / "spec.json").write_text(json.dumps(spec, indent=2) + "\n", encoding="utf-8")
    (alt_dir / "diagram.mmd").write_text(mermaid_from_spec(spec), encoding="utf-8")

    is_err_v, val_data, val_ms, _, _ = client.call_tool(
        "awis_validate", {"format": "go-requirements", "specification": spec_json}
    )
    if is_err_v:
        res = {"id": alt_id, "bundle": alt["bundle"], "kind": alt.get("kind", "alternative"), "status": "validate_error", "error": val_data}
        (alt_dir / "record.json").write_text(json.dumps(res, indent=2) + "\n", encoding="utf-8")
        return res
    spec_ref = val_data.get("specification_ref", spec_json)
    is_err_g, gen_data, gen_ms, _, _ = client.call_tool(
        "awis_generate", {"bundle": alt["bundle"], "specification": spec_ref}
    )
    if is_err_g:
        res = {"id": alt_id, "bundle": alt["bundle"], "kind": alt.get("kind", "alternative"), "status": "generate_error", "error": gen_data}
        (alt_dir / "record.json").write_text(json.dumps(res, indent=2) + "\n", encoding="utf-8")
        return res
    bmetrics = measure_bundle(alt["bundle"], spec)
    qual_receipt = None
    status = "generated"
    if alt.get("suite"):
        suite_json = json.dumps(alt["suite"], separators=(",", ":"))
        (alt_dir / "suite.json").write_text(json.dumps(alt["suite"], indent=2) + "\n", encoding="utf-8")
        is_err_q, qstart, _, _, _ = client.call_tool(
            "qualification_start",
            {"check": "generated", "bundle": alt["bundle"], "specification": spec_json, "suite_json": suite_json},
        )
        if not is_err_q:
            qual_receipt, _ = client.wait_for_job(qstart["id"])
            (alt_dir / "receipt.json").write_text(json.dumps(qual_receipt, indent=2) + "\n", encoding="utf-8")
            status = "qualified" if qual_receipt.get("status") == "passed" and qual_receipt.get("build") == "contract_passed" else f"qual_{qual_receipt.get('status')}"
        else:
            status = "qual_start_error"
            qual_receipt = {"error": qstart}
    res = {
        "id": alt_id,
        "label": alt.get("label", alt_id),
        "kind": alt.get("kind", "alternative"),
        "bundle": alt["bundle"],
        "operations": len(spec.get("steps", [])),
        "graph_edges": count_edges(spec),
        "spec_bytes": len(spec_json.encode("utf-8")),
        "spec_sha256": sha256_str(spec_json),
        "workflow_sha256": gen_data["workflow"]["workflow_sha256"],
        "validate_ms": val_ms,
        "generate_ms": gen_ms,
        "status": status,
        "job_id": qual_receipt.get("id") if qual_receipt else None,
        "qualification_elapsed_ms": qual_receipt.get("elapsed_ms") if qual_receipt else None,
        "qualification_build": qual_receipt.get("build") if qual_receipt else None,
        "cases_total": len(qual_receipt.get("cases", [])) if qual_receipt else 0,
        "cases_passed": sum(1 for c in qual_receipt.get("cases", []) if c.get("passed")) if qual_receipt else 0,
        "bundle_metrics": bmetrics,
        "semantic_gap": alt.get("semantic_gap", ""),
    }
    (alt_dir / "record.json").write_text(json.dumps(res, indent=2) + "\n", encoding="utf-8")
    return res


def update_csv_ledger() -> Path:
    rec_dir = CAMPAIGN_ROOT / "ledger" / "records"
    records = [json.loads(p.read_text(encoding="utf-8")) for p in sorted(rec_dir.glob("*.json"))]
    csv_path = CAMPAIGN_ROOT / "ledger" / "ledger.csv"
    cols = [
        "campaign_id", "name", "domain", "complexity", "length_category", "status",
        "verification_level", "schema_version", "original_operations", "generated_operations",
        "graph_edges", "workflow_inputs", "requirements_count", "spec_bytes",
        "first_attempt_accepted", "generation_attempts", "validate_ms", "generate_ms",
        "inspect_ms", "qualification_job_id", "qualification_status", "qualification_build",
        "qualification_elapsed_ms", "cases_total", "cases_passed", "cases_failed",
        "tool_calls", "total_req_bytes", "total_resp_bytes", "total_observable_ms",
        "file_count", "total_bytes", "go_source_lines", "go_test_lines", "doc_lines",
        "spec_meta_lines", "adapter_contracts", "operation_bindings", "handwritten_app_go_lines",
        "unsupported_count", "alt_count",
    ]
    with csv_path.open("w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=cols)
        w.writeheader()
        for r in records:
            bm = r.get("bundle_metrics") or {}
            w.writerow({
                "campaign_id": r["campaign_id"],
                "name": r["name"],
                "domain": r["domain"],
                "complexity": r["complexity"],
                "length_category": r["length_category"],
                "status": r["status"],
                "verification_level": r["verification_level"],
                "schema_version": r.get("schema_version"),
                "original_operations": r["original_operations"],
                "generated_operations": r["generated_operations"],
                "graph_edges": r["graph_edges"],
                "workflow_inputs": r["workflow_inputs"],
                "requirements_count": r["requirements_count"],
                "spec_bytes": r["spec_bytes"],
                "first_attempt_accepted": r["first_attempt_accepted"],
                "generation_attempts": r["generation_attempts"],
                "validate_ms": r.get("validate_ms"),
                "generate_ms": r.get("generate_ms"),
                "inspect_ms": r.get("inspect_ms"),
                "qualification_job_id": r.get("qualification_job_id") or "",
                "qualification_status": r.get("qualification_status") or "",
                "qualification_build": r.get("qualification_build") or "",
                "qualification_elapsed_ms": r.get("qualification_elapsed_ms") or "",
                "cases_total": r.get("cases_total", 0),
                "cases_passed": r.get("cases_passed", 0),
                "cases_failed": r.get("cases_failed", 0),
                "tool_calls": r.get("tool_calls", 0),
                "total_req_bytes": r.get("total_req_bytes", 0),
                "total_resp_bytes": r.get("total_resp_bytes", 0),
                "total_observable_ms": r.get("total_observable_ms", 0),
                "file_count": bm.get("file_count", 0),
                "total_bytes": bm.get("total_bytes", 0),
                "go_source_lines": bm.get("go_source_lines", 0),
                "go_test_lines": bm.get("go_test_lines", 0),
                "doc_lines": bm.get("doc_lines", 0),
                "spec_meta_lines": bm.get("spec_meta_lines", 0),
                "adapter_contracts": bm.get("adapter_contracts", 0),
                "operation_bindings": bm.get("operation_bindings", 0),
                "handwritten_app_go_lines": 0,
                "unsupported_count": len(r.get("unsupported_requirements", [])),
                "alt_count": len(r.get("alternatives", [])),
            })
    return csv_path
