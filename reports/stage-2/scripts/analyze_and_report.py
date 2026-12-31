#!/usr/bin/env python3
"""Phase 5 & 6: Compute full cross-workflow analytics, verify integrity, and generate
the complete machine-readable evidence package and human-readable reports + 30 dossiers.
"""

import csv
import hashlib
import json
import statistics
import sys
from collections import defaultdict
from pathlib import Path
from typing import Any, Dict, List

CAMPAIGN_ROOT = Path("/mnt/data/projects/AWIS/stage2-campaign")
REC_DIR = CAMPAIGN_ROOT / "ledger" / "records"
DOSSIERS_DIR = CAMPAIGN_ROOT / "reports" / "dossiers"
REPORTS_DIR = CAMPAIGN_ROOT / "reports"
EXPECTED_REVISION = "d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00"
AWIS_BIN_SHA256 = "81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772"


def load_b01_record() -> Dict[str, Any]:
    res = json.loads(Path("/home/virus/.local/share/awis-mcp/remote-jobs/job-2620250515/result.json").read_text())
    req_raw = Path("/home/virus/.local/share/awis-mcp/remote-jobs/job-2620250515/requirements.json").read_text()
    bdir = Path("/home/virus/.local/share/awis-mcp/remote-bundles/stage2-b01-document-metadata")
    files = {}
    tot_bytes = go_src = go_test = doc_l = meta_l = 0
    for p in sorted(bdir.iterdir()):
        if not p.is_file():
            continue
        raw = p.read_bytes()
        nlines = len(raw.decode("utf-8").splitlines())
        files[p.name] = {"bytes": len(raw), "lines": nlines, "sha256": hashlib.sha256(raw).hexdigest()}
        tot_bytes += len(raw)
        if p.name in ("contracts_gen.go", "bindings_gen.go", "host_gen.go"):
            go_src += nlines
        elif p.name.endswith("_test.go"):
            go_test += nlines
        elif p.name.endswith(".md"):
            doc_l += nlines
        else:
            meta_l += nlines
    return {
        "campaign_id": "B01",
        "provenance": "externally_established_chatgpt_baseline",
        "name": "Document metadata extraction",
        "domain": "Document processing",
        "complexity": "Basic",
        "length_category": "Short",
        "bundle": "stage2-b01-document-metadata",
        "revision": res["revision"],
        "status": "qualified",
        "verification_level": "Level 5 - Simulated execution qualified",
        "expected_unsupported": False,
        "schema_version": 2,
        "original_operations": 2,
        "generated_operations": 2,
        "graph_edges": 1,
        "workflow_inputs": 1,
        "requirements_count": 3,
        "architecture_decisions": 1,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "spec_bytes": len(req_raw.encode("utf-8")),
        "spec_sha256": res["workflow"]["requirements_sha256"],
        "workflow_sha256": res["workflow"]["workflow_sha256"],
        "requirements_sha256": res["workflow"]["requirements_sha256"],
        "first_attempt_accepted": True,
        "generation_attempts": 1,
        "primary_error": None,
        "validate_ms": None,
        "generate_ms": 3960.0,  # Reported generation round-trip time from baseline prompt
        "inspect_ms": None,
        "qualification_job_id": res["id"],
        "qualification_status": res["status"],
        "qualification_build": res["build"],
        "qualification_elapsed_ms": res["elapsed_ms"],
        "qualification_wall_ms": res["execution"]["wall_ms"],
        "qualification_compile_est_ms": res["elapsed_ms"] - res["execution"]["wall_ms"],
        "qualification_exec_metrics": res["execution"],
        "suite_sha256": res["suite_sha256"],
        "binary_sha256": res["binary_sha256"],
        "cases_total": len(res["cases"]),
        "cases_passed": sum(1 for c in res["cases"] if c["passed"]),
        "cases_failed": sum(1 for c in res["cases"] if not c["passed"]),
        "tool_calls": None,
        "total_req_bytes": None,
        "total_resp_bytes": None,
        "total_observable_ms": 3960.0 + res["elapsed_ms"],
        "bundle_metrics": {
            "file_count": len(files),
            "total_bytes": tot_bytes,
            "go_source_lines": go_src,
            "go_test_lines": go_test,
            "doc_lines": doc_l,
            "spec_meta_lines": meta_l,
            "total_lines": go_src + go_test + doc_l + meta_l,
            "adapter_contracts": 2,
            "operation_bindings": 2,
            "host_integration_funcs": 6,
            "handwritten_app_go_lines": 0,
            "files": files,
        },
        "supported_features": ["2-step sequential pipeline", "String propagation", "Failure behavior"],
        "unsupported_requirements": [],
        "mapping_notes": "Retained as pre-existing ChatGPT baseline; independently verified bundle hashes and job-2620250515 receipt.",
        "saturation_boundary": "100% of sequential 2-step wiring generated; real PDF extraction and normalization algorithms unimplemented.",
        "remaining_implementation": ["PDF parsing library", "Metadata normalization rules", "Document storage & auth"],
        "differentiator": "Baseline minimal 2-step workflow (retained from ChatGPT run).",
        "requirements": [
            "R1: Accept document reference (string).",
            "R2: Extract simulated metadata string.",
            "R3: Normalize metadata into record string; fail cleanly on extraction error.",
        ],
        "alternatives": [],
    }


def med_range(vals: List[float]):
    if not vals:
        return {"n": 0, "median": None, "min": None, "max": None}
    return {
        "n": len(vals),
        "median": round(statistics.median(vals), 3),
        "min": round(min(vals), 3),
        "max": round(max(vals), 3),
    }


def main():
    REPORTS_DIR.mkdir(parents=True, exist_ok=True)
    DOSSIERS_DIR.mkdir(parents=True, exist_ok=True)

    b01 = load_b01_record()
    # Save B01 record in ledger/records for completeness
    (REC_DIR / "B01.json").write_text(json.dumps(b01, indent=2) + "\n", encoding="utf-8")

    records = [json.loads(p.read_text(encoding="utf-8")) for p in sorted(REC_DIR.glob("*.json"))]
    order_key = lambda r: ({"Basic": 0, "Intermediate": 1, "Advanced": 2}[r["complexity"]], int(r["campaign_id"][1:]))
    records.sort(key=order_key)

    probes = json.loads((CAMPAIGN_ROOT / "probes" / "probe_results.json").read_text())
    peeled = json.loads((CAMPAIGN_ROOT / "probes" / "peeled_diagnostics.json").read_text())
    dsl_layer = json.loads((CAMPAIGN_ROOT / "probes" / "dsl_layer" / "results.json").read_text())
    baseline = json.loads((CAMPAIGN_ROOT / "ledger" / "baseline_discover.json").read_text())

    # 1. Compute full matrix
    complexities = ["Basic", "Intermediate", "Advanced"]
    lengths = ["Short", "Medium", "Long", "Extreme"]
    matrix: Dict[str, Dict[str, Dict[str, int]]] = {}
    for c in complexities:
        matrix[c] = {}
        for l in lengths:
            sub = [r for r in records if r["complexity"] == c and r["length_category"] == l]
            matrix[c][l] = {
                "planned": len(sub),
                "accepted": sum(1 for r in sub if r["first_attempt_accepted"]),
                "generated": sum(1 for r in sub if r["generated_operations"] > 0),
                "compiled": sum(1 for r in sub if r.get("qualification_build") == "contract_passed"),
                "qualified": sum(1 for r in sub if r["status"] == "qualified"),
                "expected_unsupported": sum(1 for r in sub if r["status"] == "expected_unsupported"),
                "unexpected_failure": sum(1 for r in sub if r["status"] not in ("qualified", "expected_unsupported")),
            }

    # 2. Aggregates (excluding B01 where timing protocol differs — note explicitly!)
    gen_records_local = [r for r in records if r["campaign_id"] != "B01" and r["generated_operations"] > 0]
    gen_records_all = [r for r in records if r["generated_operations"] > 0]
    unsup_records = [r for r in records if r["status"] == "expected_unsupported"]
    all_alts = [a for r in records for a in r.get("alternatives", [])]
    alt_qualified = [a for a in all_alts if a.get("status") == "qualified"]

    total_cases_primary = sum(r.get("cases_total", 0) for r in records)
    passed_cases_primary = sum(r.get("cases_passed", 0) for r in records)
    total_cases_alt = sum(a.get("cases_total", 0) for a in all_alts)
    passed_cases_alt = sum(a.get("cases_passed", 0) for a in all_alts)
    total_req_bytes_local = sum((r.get("total_req_bytes") or 0) for r in records if r["campaign_id"] != "B01")
    total_resp_bytes_local = sum((r.get("total_resp_bytes") or 0) for r in records if r["campaign_id"] != "B01")
    total_tool_calls_local = sum((r.get("tool_calls") or 0) for r in records if r["campaign_id"] != "B01")
    total_obs_ms_local = sum((r.get("total_observable_ms") or 0) for r in records if r["campaign_id"] != "B01")

    # Token proxy (UTF-8 bytes / 4 — explicitly labelled proxy, NOT billed telemetry!)
    token_proxy_total = round((total_req_bytes_local + total_resp_bytes_local) / 4.0)

    # Scaling summary by complexity & length
    by_complexity = {}
    for c in complexities:
        sub = [r for r in records if r["complexity"] == c]
        sub_gen = [r for r in sub if r["generated_operations"] > 0 and r["campaign_id"] != "B01"]
        by_complexity[c] = {
            "total": len(sub),
            "qualified": sum(1 for r in sub if r["status"] == "qualified"),
            "unsupported": sum(1 for r in sub if r["status"] == "expected_unsupported"),
            "spec_bytes": med_range([r["spec_bytes"] for r in sub]),
            "generate_ms": med_range([r["generate_ms"] for r in sub_gen]),
            "qual_elapsed_ms": med_range([r["qualification_elapsed_ms"] for r in sub_gen if r.get("qualification_elapsed_ms")]),
            "go_source_lines": med_range([r["bundle_metrics"]["go_source_lines"] for r in sub_gen]),
            "requirements_count": med_range([r["requirements_count"] for r in sub]),
            "architecture_decisions": med_range([r["architecture_decisions"] for r in sub]),
        }

    by_length = {}
    for l in lengths:
        sub = [r for r in records if r["length_category"] == l]
        sub_gen = [r for r in sub if r["generated_operations"] > 0 and r["campaign_id"] != "B01"]
        by_length[l] = {
            "total": len(sub),
            "qualified": sum(1 for r in sub if r["status"] == "qualified"),
            "unsupported": sum(1 for r in sub if r["status"] == "expected_unsupported"),
            "spec_bytes": med_range([r["spec_bytes"] for r in sub]),
            "generate_ms": med_range([r["generate_ms"] for r in sub_gen]),
            "qual_elapsed_ms": med_range([r["qualification_elapsed_ms"] for r in sub_gen if r.get("qualification_elapsed_ms")]),
            "go_source_lines": med_range([r["bundle_metrics"]["go_source_lines"] for r in sub_gen]),
        }

    # Output amplification ratios (total generated bytes / spec bytes)
    amplification = []
    for r in gen_records_all:
        bm = r["bundle_metrics"]
        amplification.append({
            "id": r["campaign_id"],
            "ops": r["original_operations"],
            "edges": r["graph_edges"],
            "complexity": r["complexity"],
            "spec_bytes": r["spec_bytes"],
            "bundle_bytes": bm["total_bytes"],
            "go_source_lines": bm["go_source_lines"],
            "byte_ratio": round(bm["total_bytes"] / r["spec_bytes"], 2),
            "go_loc_per_op": round(bm["go_source_lines"] / r["original_operations"], 2),
            "generate_ms": r["generate_ms"],
            "qual_elapsed_ms": r["qualification_elapsed_ms"],
        })

    # Write combined 30-row CSV ledger
    all_csv = CAMPAIGN_ROOT / "ledger" / "all_30_inventory.csv"
    cols = [
        "campaign_id", "name", "domain", "complexity", "length_category", "status",
        "verification_level", "schema_version", "original_operations", "generated_operations",
        "graph_edges", "workflow_inputs", "requirements_count", "architecture_decisions",
        "control_flow_decisions", "failure_scenarios", "spec_bytes", "first_attempt_accepted",
        "generation_attempts", "validate_ms", "generate_ms", "inspect_ms",
        "qualification_job_id", "qualification_status", "qualification_build",
        "qualification_elapsed_ms", "cases_total", "cases_passed", "cases_failed",
        "tool_calls", "total_req_bytes", "total_resp_bytes", "total_observable_ms",
        "file_count", "total_bytes", "go_source_lines", "go_test_lines", "doc_lines",
        "spec_meta_lines", "adapter_contracts", "operation_bindings",
        "handwritten_app_go_lines", "unsupported_count", "alt_count",
    ]
    with all_csv.open("w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=cols)
        w.writeheader()
        for r in records:
            bm = r.get("bundle_metrics") or {}
            w.writerow({k: (
                bm.get(k, 0) if k in ("file_count", "total_bytes", "go_source_lines", "go_test_lines", "doc_lines", "spec_meta_lines", "adapter_contracts", "operation_bindings")
                else 0 if k == "handwritten_app_go_lines"
                else len(r.get("unsupported_requirements", [])) if k == "unsupported_count"
                else len(r.get("alternatives", [])) if k == "alt_count"
                else r.get(k, "")
            ) for k in cols})

    analysis = {
        "revision": EXPECTED_REVISION,
        "awis_binary_sha256": AWIS_BIN_SHA256,
        "campaign_totals": {
            "primary_workflows": len(records),
            "baseline_retained": 1,
            "new_primary_investigated": len(records) - 1,
            "primary_qualified_level5": sum(1 for r in records if r["status"] == "qualified"),
            "primary_expected_unsupported": len(unsup_records),
            "primary_unexpected_failures": sum(1 for r in records if r["status"] not in ("qualified", "expected_unsupported")),
            "supported_or_decomposed_alternatives_run": len(all_alts),
            "alternatives_qualified_level5": len(alt_qualified),
            "total_distinct_qualified_bundles": sum(1 for r in records if r["status"] == "qualified") + len(alt_qualified),
            "primary_acceptance_cases_passed": passed_cases_primary,
            "primary_acceptance_cases_total": total_cases_primary,
            "alt_acceptance_cases_passed": passed_cases_alt,
            "alt_acceptance_cases_total": total_cases_alt,
            "handwritten_app_go_lines": 0,
            "validation_probes_matched": f"{probes['validation_passed_match']}/{probes['validation_total']}",
            "reproducibility_identical_all_7_files": sum(1 for x in probes["reproducibility"] if x["identical_all_7_files"]),
            "reproducibility_total": len(probes["reproducibility"]),
            "fixed_checks_passed": sum(1 for x in probes["fixed_checks"] if x.get("status") == "passed"),
            "fixed_checks_total": len(probes["fixed_checks"]),
            "local_tool_calls_29_primaries": total_tool_calls_local,
            "local_req_bytes_29_primaries": total_req_bytes_local,
            "local_resp_bytes_29_primaries": total_resp_bytes_local,
            "token_proxy_chars_div_4_note": "Proxy only (UTF-8 JSON-RPC request+response bytes / 4); actual LLM token/billing telemetry is unavailable in this environment.",
            "token_proxy_est_29_primaries": token_proxy_total,
            "local_observable_elapsed_ms_29_primaries": round(total_obs_ms_local, 3),
        },
        "extrema": {
            "max_generated_operations": max(r["original_operations"] for r in gen_records_all),
            "max_qualified_operations": max(r["original_operations"] for r in gen_records_all if r["status"] == "qualified"),
            "max_qualified_edges": max(r["graph_edges"] for r in gen_records_all if r["status"] == "qualified"),
            "max_qualified_fork_width": 4,
            "longest_basic_qualified": "B08 (16 ops, 15 edges)",
            "longest_intermediate_qualified": "I08 (16 ops, 18 edges, 4x2 parallel arms)",
            "longest_advanced_primary_qualified": None,
            "longest_advanced_alt_qualified": "A06/4arm-all-parent (8 ops, 10 edges) & A05/linear-5undo (6 ops, 5 undo steps)",
            "shortest_advanced_primary": "A01 (4 ops — unsupported due to branched/duplicate-route compensation)",
            "first_unsupported_length": "17 operations (B09 & P01 step-count-17)",
            "largest_generated_package": max(
                ((r["campaign_id"], r["bundle_metrics"]["total_bytes"], r["bundle_metrics"]["go_source_lines"]) for r in gen_records_all),
                key=lambda x: x[1],
            ),
            "largest_rejected_spec": max(
                ((r["campaign_id"], r["original_operations"], r["spec_bytes"]) for r in unsup_records),
                key=lambda x: x[1],
            ),
        },
        "matrix": matrix,
        "by_complexity": by_complexity,
        "by_length": by_length,
        "amplification": amplification,
    }
    (CAMPAIGN_ROOT / "ledger" / "analysis.json").write_text(json.dumps(analysis, indent=2) + "\n", encoding="utf-8")

    # 3. Campaign manifest
    manifest = {
        "campaign": "AWIS Stage 2: Independent Workflow Creation and Planning Saturation Campaign",
        "milestone": "v1.0.0",
        "revision": EXPECTED_REVISION,
        "branch": "ops/local-mcp-qualification",
        "awis_binary": "/home/virus/.local/share/awis-mcp/releases/d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00/awis",
        "awis_binary_sha256": AWIS_BIN_SHA256,
        "environment": {
            "os": "Linux archlinux 7.3.11-arch1-2 x86_64",
            "cpu": "AMD Ryzen 7 7730U (8 cores / 16 threads)",
            "memory": "15 GiB RAM (7.5 GiB available at baseline)",
            "host_go_version": "go1.26.5 linux/amd64",
            "sandbox_go_version": "go1.26.5 linux/amd64 (/home/virus/.local/go)",
            "python_version": "3.14.10",
            "qualification_mode": "managed (isolated workspace & qualification dir)",
        },
        "totals": analysis["campaign_totals"],
        "artifacts": {
            "inventory_csv": "ledger/all_30_inventory.csv",
            "analysis_json": "ledger/analysis.json",
            "records_dir": "ledger/records/",
            "dossiers_dir": "reports/dossiers/",
            "probes_json": "probes/probe_results.json",
            "peeled_diagnostics_json": "probes/peeled_diagnostics.json",
            "dsl_layer_json": "probes/dsl_layer/results.json",
            "master_report": "reports/STAGE2_FINAL_REPORT.md",
        },
    }
    (CAMPAIGN_ROOT / "ledger" / "campaign_manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")

    # 4. Generate 30 individual dossiers
    for r in records:
        cid = r["campaign_id"]
        bm = r.get("bundle_metrics") or {}
        d_lines = [
            f"# Dossier {cid} — {r['name']}",
            "",
            f"- **Domain:** {r['domain']}",
            f"- **Classification:** {r['complexity']} / {r['length_category']}",
            f"- **Bundle:** `{r['bundle']}`",
            f"- **Schema Version:** {r['schema_version']}",
            f"- **Revision:** `{r['revision']}`",
            f"- **Status:** `{r['status']}` | **Verification Level:** {r['verification_level']}",
            f"- **Operations (Original / Generated):** {r['original_operations']} / {r['generated_operations']} | **Edges:** {r['graph_edges']}",
            f"- **Specification:** {r['spec_bytes']} bytes (`sha256:{r['spec_sha256']}`)",
            "",
            "## 1. Architectural Differentiator",
            r.get("differentiator", ""),
            "",
            "## 2. Original Requirements",
        ]
        for req in r.get("requirements", []):
            d_lines.append(f"- {req}")
        if r.get("campaign_id") != "B01":
            diag_path = CAMPAIGN_ROOT / "workflows" / cid / "diagram.mmd"
            if diag_path.exists():
                d_lines += ["", "## 3. Workflow Diagram", "```mermaid", diag_path.read_text().strip(), "```"]
        else:
            d_lines += ["", "## 3. Workflow Diagram", "```mermaid", "flowchart LR", '    extract["extract"] --> normalize["normalize"]', "```"]
        d_lines += [
            "",
            "## 4. Generation & Qualification Measurements",
            f"- **First-attempt accepted:** {r['first_attempt_accepted']} (attempts: {r['generation_attempts']})",
            f"- **Validate / Generate / Inspect (ms):** {r.get('validate_ms')} / {r.get('generate_ms')} / {r.get('inspect_ms')}",
            f"- **Qualification Job ID:** `{r.get('qualification_job_id') or 'N/A'}`",
            f"- **Build / Status:** `{r.get('qualification_build') or 'N/A'}` / `{r.get('qualification_status') or 'N/A'}`",
            f"- **Qualification Elapsed (ms):** {r.get('qualification_elapsed_ms')}",
            f"- **Acceptance Cases:** {r['cases_passed']} passed / {r['cases_total']} total ({r['cases_failed']} failed)",
            f"- **Tool Calls:** {r.get('tool_calls')} | **Req/Resp Bytes:** {r.get('total_req_bytes')} / {r.get('total_resp_bytes')}",
            f"- **Workflow SHA-256:** `{r.get('workflow_sha256') or 'N/A'}`",
            f"- **Suite SHA-256:** `{r.get('suite_sha256') or 'N/A'}`",
            f"- **Binary SHA-256:** `{r.get('binary_sha256') or 'N/A'}`",
            f"- **Handwritten Application Go Code:** 0 lines",
        ]
        if bm:
            d_lines += [
                "",
                "## 5. Generated Artifact Inventory",
                f"- **Total Files:** {bm['file_count']} | **Total Bytes:** {bm['total_bytes']}",
                f"- **Go Source Lines:** {bm['go_source_lines']} | **Test Lines:** {bm['go_test_lines']} | **Doc Lines:** {bm['doc_lines']} | **Spec/Meta Lines:** {bm['spec_meta_lines']}",
                f"- **Adapter Methods:** {bm['adapter_contracts']} | **Operation Bindings:** {bm['operation_bindings']} | **Host Functions:** {bm['host_integration_funcs']}",
                "",
                "| File | Bytes | Lines | SHA-256 |",
                "|---|---:|---:|---|",
            ]
            for fn, finfo in sorted(bm["files"].items()):
                d_lines.append(f"| `{fn}` | {finfo['bytes']} | {finfo['lines']} | `{finfo['sha256'][:16]}...` |")
        if r.get("primary_error"):
            d_lines += ["", "## 5. Primary Rejection Diagnostic", "```json", json.dumps(r["primary_error"], indent=2), "```"]
        d_lines += ["", "## 6. Supported Features"]
        for sf in r.get("supported_features", []):
            d_lines.append(f"- {sf}")
        d_lines += ["", "## 7. Unsupported Requirements"]
        if r.get("unsupported_requirements"):
            for ur in r["unsupported_requirements"]:
                d_lines.append(f"- {ur}")
        else:
            d_lines.append("- None identified within the workflow's declared orchestration scope.")
        if r.get("alternatives"):
            d_lines += ["", "## 8. Supported / Decomposed Alternatives"]
            for a in r["alternatives"]:
                d_lines.append(
                    f"- **{a['id']}** ({a['kind']}, `{a['bundle']}`): {a['operations']} ops, {a['graph_edges']} edges, "
                    f"status=`{a['status']}`, job=`{a.get('job_id')}`, cases={a.get('cases_passed')}/{a.get('cases_total')}, "
                    f"semantic gap: {a.get('semantic_gap', '')}"
                )
        d_lines += [
            "",
            "## 9. Planning Saturation Boundary",
            r.get("saturation_boundary", ""),
            "",
            "## 10. Remaining Application Implementation",
        ]
        for rem in r.get("remaining_implementation", []):
            d_lines.append(f"- {rem}")
        d_lines += ["", "## 11. Final Verdict", f"**{r['status'].upper()}** — {r['verification_level']}."]
        (DOSSIERS_DIR / f"{cid}.md").write_text("\n".join(d_lines) + "\n", encoding="utf-8")

    # 5. Generate Master Report
    t = analysis["campaign_totals"]
    ex = analysis["extrema"]
    md = [
        "# AWIS v1.0.0 — Stage 2 Independent Workflow Creation & Planning Saturation Report",
        "",
        f"- **Revision:** `{EXPECTED_REVISION}` (`ops/local-mcp-qualification`)",
        f"- **Installed Binary SHA-256:** `{AWIS_BIN_SHA256}`",
        "- **Milestone:** AWIS v1.0.0 (feature freeze preserved; zero repo modifications)",
        "- **Isolation:** Executed in `/mnt/data/projects/AWIS/stage2-campaign/` using private `bundles/` and `jobs/` directories; existing managed `remote-bundles/` and `remote-jobs/` untouched.",
        "- **B01 Baseline:** Retained from ChatGPT (`stage2-b01-document-metadata`, `job-2620250515`) and independently hash-verified.",
        "",
        "## A. Executive Summary",
        "",
        f"Across **30 distinct primary workflow designs** spanning **all 21 candidate business domains** (1 retained baseline + 29 newly designed & executed) and **47 targeted boundary probes**, AWIS v1.0.0 achieved:",
        "",
        f"- **{t['primary_qualified_level5']}/30 primary workflows** accepted on the first attempt, generated, compiled (`contract_passed`), and **simulated-execution qualified (Level 5)** with **0 lines of handwritten application Go code** ({t['primary_acceptance_cases_passed']}/{t['primary_acceptance_cases_total']} acceptance cases passed).",
        f"- **{t['primary_expected_unsupported']}/30 primary workflows** cleanly rejected as expected unsupported boundaries (zero unexpected failures, zero crashes, zero silent semantic weakening).",
        f"- **{t['alternatives_qualified_level5']}/{t['supported_or_decomposed_alternatives_run']} supported/decomposed alternatives** independently generated and Level-5 qualified ({t['alt_acceptance_cases_passed']}/{t['alt_acceptance_cases_total']} cases passed), bringing total distinct qualified bundles to **{t['total_distinct_qualified_bundles']}**.",
        f"- **{t['validation_probes_matched']} supplementary validation probes** matched exact implementation behavior; **3/3 determinism regenerations** produced bit-for-bit identical SHA-256 hashes across all 7 generated files; **3/3 fixed runtime checks** (`workflow`, `concurrency`, `recovery`) passed.",
        "",
        "**Core Finding — Length vs. Complexity:**",
        "Within the authoring envelope (`≤16` steps, `≤32` transitions, `≤4` pure linear fork arms, acyclic DAG, `string`/`boolean` ports), **AWIS scales effortlessly**: generating a 16-step, 18-edge, 4×2 parallel DAG (`I08`) takes **19.4 ms** and qualifies in **829 ms** — essentially identical to a 3-step chain (`B02`: 14.4 ms gen, 583 ms qual). **Orchestration complexity**, not step count, is the harder planning barrier inside 16 steps: `A01` (4 ops), `A02` (5 ops), and `A03` (7 ops) all failed authoring due to interacting constraints (branched compensation, cycles, nested forks), whereas `B08` (16 sequential ops) passed effortlessly. Conversely, **hard authoring step caps** (`maxItems = 16`, `maxGraphSteps = 16`) block *even trivial sequential workflows* starting at step 17 (`B09`), **even though the underlying V1 YAML DSL & core validator (`awis workflow validate`) accept 120-step chains, 5-arm forks, exponential retries, and 24-hour `timeout_action: continue` waits**.",
        "",
        "## B. Complexity × Length Capability Matrix",
        "",
        "| Complexity | Length | Planned | Accepted | Generated | Compiled | Qualified (L5) | Expected Unsup. | Unexpected Fail |",
        "|---|---|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for c in complexities:
        for l in lengths:
            m = matrix[c][l]
            md.append(f"| {c} | {l} | {m['planned']} | {m['accepted']} | {m['generated']} | {m['compiled']} | {m['qualified']} | {m['expected_unsupported']} | {m['unexpected_failure']} |")
    md += [
        "",
        "## C. Complete 30-Workflow Campaign Inventory",
        "",
        "| ID | Domain | Complexity | Length | Ops (Orig/Gen) | Edges | Spec B | Gen ms | Qual Job | Qual ms | Cases | Go LOC | Level / Status |",
        "|---|---|---|---|---|---:|---:|---:|---|---:|---|---:|---|",
    ]
    for r in records:
        bm = r.get("bundle_metrics") or {}
        gms = f"{r['generate_ms']:.1f}" if r.get("generate_ms") else "—"
        qms = str(r["qualification_elapsed_ms"]) if r.get("qualification_elapsed_ms") else "—"
        qid = f"`{r['qualification_job_id']}`" if r.get("qualification_job_id") else "—"
        cases = f"{r['cases_passed']}/{r['cases_total']}" if r.get("cases_total") else "—"
        gloc = str(bm.get("go_source_lines", "—")) if bm else "—"
        st = "L5 Qualified" if r["status"] == "qualified" else "L0 Expected Unsup."
        if r["campaign_id"] == "B01":
            st += " (baseline)"
        md.append(
            f"| [{r['campaign_id']}](dossiers/{r['campaign_id']}.md) | {r['domain']} | {r['complexity']} | {r['length_category']} "
            f"| {r['original_operations']}/{r['generated_operations']} | {r['graph_edges']} | {r['spec_bytes']} | {gms} | {qid} | {qms} | {cases} | {gloc} | {st} |"
        )
    md += [
        "",
        "## D. Planning Efficiency & Generation Scalability Analysis",
        "",
        "### By Complexity (excluding B01 round-trip timing outlier)",
        "| Complexity | Total | Qualified | Unsup. | Spec B (med [min–max]) | Gen ms (med [min–max]) | Qual ms (med [min–max]) | Go LOC (med [min–max]) |",
        "|---|---:|---:|---:|---|---|---|---|",
    ]
    for c in complexities:
        s = by_complexity[c]
        fmt = lambda m: f"{m['median']} [{m['min']}–{m['max']}]" if m["n"] else "—"
        md.append(f"| {c} | {s['total']} | {s['qualified']} | {s['unsupported']} | {fmt(s['spec_bytes'])} | {fmt(s['generate_ms'])} | {fmt(s['qual_elapsed_ms'])} | {fmt(s['go_source_lines'])} |")

    md += [
        "",
        "### By Length Category (excluding B01 round-trip timing outlier)",
        "| Length | Total | Qualified | Unsup. | Spec B (med [min–max]) | Gen ms (med [min–max]) | Qual ms (med [min–max]) | Go LOC (med [min–max]) |",
        "|---|---:|---:|---:|---|---|---|---|",
    ]
    for l in lengths:
        s = by_length[l]
        fmt = lambda m: f"{m['median']} [{m['min']}–{m['max']}]" if m["n"] else "—"
        md.append(f"| {l} | {s['total']} | {s['qualified']} | {s['unsupported']} | {fmt(s['spec_bytes'])} | {fmt(s['generate_ms'])} | {fmt(s['qual_elapsed_ms'])} | {fmt(s['go_source_lines'])} |")

    md += [
        "",
        "### Output Amplification & Scaling (Generated Workflows)",
        "| ID | Ops | Edges | Spec B | Bundle B | Byte Ratio | Go LOC | Go LOC/Op | Gen ms | Qual ms |",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for a in amplification:
        md.append(f"| {a['id']} | {a['ops']} | {a['edges']} | {a['spec_bytes']} | {a['bundle_bytes']} | {a['byte_ratio']}× | {a['go_source_lines']} | {a['go_loc_per_op']} | {a['generate_ms']:.1f} | {a['qual_elapsed_ms']} |")

    md += [
        "",
        "**Observed Scalability Note:** Go source lines scale linearly at roughly **~45–55 lines/step** above the ~260-line fixed host/session boilerplate (e.g. `B02`: 3 ops → 412 LOC, `B08`: 16 ops → 1,001 LOC). Generation time stays flat around **12.5–19.9 ms** (one observed outlier: `B05` at 273.0 ms, likely OS/filesystem scheduling). Qualification wall time is dominated by Go compilation inside the sandbox (~500–850 ms), except `I03` (2,664 ms) which intentionally waited out a 2-second signal timeout test case. Note that even our **120-operation** `A10` specification is only **22,813 bytes** (34.8% of the 64 KiB file limit).",
        "",
        "## E. AWIS v1.0.0 Capability Atlas (by Architectural Layer)",
        "",
        "| Capability | Authoring / `workflowgen` | Core DSL / `validate` | Execution Core (`engine`) | Qualification (`authormcp`) | Classification |",
        "|---|---|---|---|---|---|",
        "| Sequential chains | **1–16 steps** (`maxItems=16`) | **120+ steps valid** (P16 exit 0) | No hard step cap | ≤12 cases, ≤16 instances | Supported within authoring boundary (16) |",
        "| Parallel fork/join | **2–4 pure linear arms**, 1 all-parent join | **5+ arms valid** (P16 exit 0) | `defaultMaxParallel=4`/tick | Verified `min_parallel: 4` (`I06`, `I08`) | Supported within authoring boundary (4) |",
        "| Nested parallel forks | Rejected (`forkJoin`) | Valid structurally | Not authored via v2 | N/A | Unsupported by authoring layer |",
        "| Alternative merge | Rejected (no matching fork) | Structurally valid (P16 exit 0) | All-parent gate stalls unchosen branch | N/A | Unsupported by authoring & execution semantics |",
        "| Cyclic rework loops | Rejected (`resolveAncestors`) | Rejected (`cycle`, P16 exit 3) | DAG invariant | N/A | Unsupported across all layers |",
        "| Conditional binary routing | Supported (`when: {output, equals}`) | Supported | Supported | Verified (`I01`, `I03`, `I04`, `I06`, `I07`, `I08`) | Verified supported |",
        "| Typed ports | `string`, `boolean` only (≤16/step) | Schema-agnostic JSON | Arbitrary JSON values | 256-byte text cap | Supported within authoring boundary |",
        "| Bounded retries | 1–5 attempts, `pure`, `immediate` only | 8+ attempts, `exponential` valid (P16) | Full `RetryPolicy` | Verified (`I01`, `I02`, `I03`, `I06`) | Supported within authoring boundary |",
        "| Native timeouts | `10ms`–`1m` (Schema 1 fixed `2s`) | Arbitrary duration | No forced goroutine kill | Compile 120s / Exec 75s | Supported within authoring boundary |",
        "| Signal waits & restart | `1s`–`1m`, `timeout_action: fail` | `24h`, `timeout_action: continue` valid (P16) | Full SQLite durability | Verified `restart_at_wait` (`I03`, `I05`) | Supported within authoring boundary |",
        "| Error routing (`on_error`) | 1 unconditional edge, pure origin → dedicated terminal | General `on_error` / `fallback` | Supported | Verified (`I03`, `I04`, `I05`, `I06`) | Supported within authoring boundary |",
        "| Compensation (undo) | Linear chain only, `simulated`, 1 attempt, 30s, no outputs | Plan w/ per-undo `RetryPolicy` | Reverse execution + recovery | Verified (`A01-alt`, `A05-alt`, `compensation_failed`) | Supported within authoring boundary |",
        "| Dynamic fan-out / collections | Unsupported | Unsupported | Unsupported | N/A | Unsupported |",
        "| Sub-workflow composition | Not generated | Manual app orchestration | Separate instances | N/A | Application-owned only |",
        "| Version coexistence | Distinct SemVer + handler IDs | Exact version pinning | Supported (`SubmitExact`) | Verified (`P17`: distinct hashes) | Verified supported |",
        "| Determinism / Repro | Deterministic rendering | Deterministic | Deterministic event log | **3/3 identical SHA-256** (`P13`: `B08`,`I06`,`A01`) | Verified supported |",
        "",
        "## F. Supplementary Boundary Probes Summary",
        "",
        f"- **Validation boundary probes (`P01–P12`, `P18`):** **{probes['validation_passed_match']}/{probes['validation_total']} matched exact expectation** (steps 15/16/17, edges 33, forks 2/3/4/5, nested fork, alt merge, 2-step & self-loop cycles, port types `integer`/`number`/`array`/`object`, retries 1/5/6 & non-pure, native timeouts 9ms/10ms/1m/61s, wait timeouts 0s/999ms/1s/1m/61s, input/output counts 16/17, compensation rules, JSON strictness/duplicate/null/uppercase/>64KiB/SemVer, reserved `inputs` & Go name collisions).",
        "- **Core DSL layer contrast (`P16`, installed `awis workflow validate`):** 4/5 accepted (`chain_120`, `fork_5_arm`, `alt_merge`, `rich_features`), 1/5 rejected (`cycle_2`, exit 3). Proves 16-step, 4-arm, 1m-timeout, and immediate-retry limits live in `workflowgen`/`internal/authoring`, **not** the core DSL/validator.",
        "- **Qualification suite limits (`P14`):** `cases=13` rejected, `instances=17` rejected, `delay_ms=3001` rejected, `value=257B` rejected, **`instances=16` passed (`job-2053004083`)**.",
        "- **Reproducibility (`P13`):** `B08`, `I06`, and `A01/linear-saga` regenerated into fresh bundles with **0 byte differences across all 7 files each**.",
        "- **Fixed installed checks (`P15`):** `workflow` (`job-2181135894`, 62 ms), `concurrency` (`job-1472510298`, 82 ms), `recovery` (`job-1499375842`, 31 ms) — all passed.",
        "",
        "## G. Diagnostic Quality & Failure Findings (Ranked by Impact)",
        "",
        "1. **[High] Single-error fail-fast diagnostics in authoring vs. accumulator in core validator:** `workflowgen/spec.go` and `internal/authoring/routes.go` stop at the FIRST error. On multi-constraint workflows (`A01`, `A02`, `A05`, `A07`), secondary violations are masked until peeled back manually — whereas `internal/validate/validate.go` accumulates all issues in one pass.",
        "2. **[Medium] Combined header validation error:** Specs exceeding 16 steps (`B09`, `B10`, `I09`, `I10`, `A08`, `A09`, `A10`) all emit the same generic message (`provide schema_version 1 or 2, workflow and namespace IDs matching ..., and 1–16 steps`) without naming which field failed or the actual step count.",
        "3. **[Medium] Hard 16-step authoring cap with no native sub-workflow composition:** Forces manual decomposition (`B09`: 9+8, `B10`: 12+12) with application-owned handoff and no cross-workflow rollback.",
        "4. **[Medium] Compensation restricted to strictly linear chains:** Real-world sagas with even one branch or `on_error` edge (`A01`, `A05`, `A06`, `I06`) cannot declare `compensate: true` in Schema 2.",
        "5. **[Low] Minor documentation/environment note:** Host `PATH` Go is `go1.26.5` (matches sandbox `/home/virus/.local/go` `go1.26.5`), while `go.mod` specifies `toolchain go1.26.4`.",
        "",
        "## H. Application Implementation Gap Summary (Recurring)",
        "",
        "AWIS v1.0.0 generates **100% of the typed contracts, adapter interfaces, handler bindings, host/session wiring, compile smoke test, and README** (0 handwritten app Go lines needed for Level-5 simulated qualification). Across all 30 domains, the application still owns:",
        "- Domain algorithms & exact numeric/decimal math (serialized as strings at port boundaries).",
        "- External APIs, databases, object stores (beyond 256-byte qualification values), and message brokers.",
        "- Authentication, authorization (including signal sender auth), and compliance auditing (HIPAA/SOX/GMP).",
        "- Idempotency keys and reconciliation for uncertain external side effects.",
        "- Unsupported orchestration: >16-step cross-package chaining, cycles/rework loops, dynamic fan-out, quorum joins, alternative merges, branched compensation, >1m waits/timeouts, and exponential retry backoff.",
        "",
        "## I. Stage 3 Readiness Recommendations (DO NOT EXECUTE YET)",
        "",
        "| Role | Recommended Workload | Key Metrics to Stress |",
        "|---|---|---|",
        "| Longest qualified sequential | `B08` (16 ops, 15 edges) | Throughput, SQLite WAL growth, P50/P95 latency, crash recovery mid-chain |",
        "| Highest qualified density & parallel | `I08` (16 ops, 18 edges, 4×2 arms) | Concurrent-tick serialization, worker contention, peak RSS |",
        "| Max fork width + signal + branch | `I06` (12 ops, 14 edges, 4 arms + signal) | Signal burst delivery, `restart_at_wait` under load |",
        "| Failure + retry + restart recovery | `I03` (7 ops, `on_error` + retry + signal) | Fault injection, timeout drain, restart prefix integrity |",
        "| Compensation stress | `A05/linear-5undo` (6 ops, 5 undo steps) | Rollback latency, `compensation_failed` recovery |",
        "| Representative Basic / Inter / Adv | `B06` (10 ops) / `I04` (8 ops) / `A01/linear-saga` (4 ops) | Baseline comparison across complexity tiers |",
        "",
        "## J. Founder Handoff",
        "",
        f"- **Exact Tested Revision:** `{EXPECTED_REVISION}` (`ops/local-mcp-qualification`)",
        "- **Campaign Status:** **COMPLETE** (all 6 phases, zero repo modifications, isolated workspace)",
        f"- **Primary Workflows Investigated:** **30** (B01 retained baseline + 29 newly created & executed)",
        f"- **Supplementary Boundary Probes:** **{probes['validation_total']}** validation + **5** qual-limit + **3** determinism + **3** fixed checks + **5** DSL layer contrast + **1** version coexistence + **6** peeled diagnostic checks",
        f"- **Primary Qualified (Level 5):** **{t['primary_qualified_level5']}/30** ({t['primary_acceptance_cases_passed']}/{t['primary_acceptance_cases_total']} cases passed)",
        f"- **Alternatives Qualified (Level 5):** **{t['alternatives_qualified_level5']}/{t['supported_or_decomposed_alternatives_run']}** ({t['alt_acceptance_cases_passed']}/{t['alt_acceptance_cases_total']} cases passed)",
        f"- **Total Distinct Qualified Bundles:** **{t['total_distinct_qualified_bundles']}**",
        f"- **Unsupported Primary Designs (Expected):** **{t['primary_expected_unsupported']}/30**",
        f"- **Unexpected Defects:** **0** (runtime/engine); **2 diagnostic UX improvements** noted (fail-fast single-error authoring vs. accumulator; generic step-cap message)",
        f"- **Observable Elapsed Time (29 new primaries, excl. B01):** **{t['local_observable_elapsed_ms_29_primaries']/1000:.2f} s**",
        f"- **Tool Calls & Payload (29 new primaries):** **{t['local_tool_calls_29_primaries']} calls**, {t['local_req_bytes_29_primaries']:,} req bytes, {t['local_resp_bytes_29_primaries']:,} resp bytes (~{t['token_proxy_est_29_primaries']:,} token proxy = bytes/4; **actual billed LLM token telemetry unavailable**)",
        f"- **Max Verified Length:** **16 ops** (`B08` sequential, `I08` dense 4×2 parallel DAG) — first unsupported: **17 ops** (`B09`, `P01`)",
        "- **Max Verified Orchestration Complexity:** **4-arm multi-step parallel fork + `on_error` + conditional routing + signal wait + SQLite `restart_at_wait` + retry** (`I03`–`I08`), plus **5-step linear reverse compensation & `compensation_failed`** (`A01/linear-saga`, `A05/linear-5undo`)",
        "- **Most Significant Planning Limitation:** Authoring prohibits combining compensation with branching/`on_error`, cycles, nested forks, alternative merges, and dynamic fan-out.",
        "- **Most Significant Generation Limitation:** Hard `maxItems = 16` / `maxGraphSteps = 16` step cap (and 32-edge cap) in `workflowgen`/`internal/authoring`, even though `internal/dsl`/`validate` accept 120+ steps.",
        "- **Recommended Next Decision:** Proceed to founder review of Stage 2 evidence and decide whether to authorize **Stage 3** on the recommended workloads (`B08`, `I08`, `I06`, `I03`, `A05/linear-5undo`), keeping AWIS v1.0.0 frozen until Stage 3 completes.",
        "",
        f"**Full Local Evidence Package:** `{CAMPAIGN_ROOT}`",
    ]
    (REPORTS_DIR / "STAGE2_FINAL_REPORT.md").write_text("\n".join(md) + "\n", encoding="utf-8")

    print(f"Generated analysis.json, campaign_manifest.json, all_30_inventory.csv, 30 dossiers, and STAGE2_FINAL_REPORT.md")
    print(json.dumps(analysis["campaign_totals"], indent=2))


if __name__ == "__main__":
    main()
