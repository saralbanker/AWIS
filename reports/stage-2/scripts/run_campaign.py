#!/usr/bin/env python3
"""Runs Stage 2 campaign phases through the isolated AWIS managed MCP server."""

import json
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

from campaign_lib import execute_workflow_experiment, update_csv_ledger
from mcp_client import AwisMCPClient, CAMPAIGN_ROOT
from specs_advanced import get_advanced_designs
from specs_basic import get_basic_designs
from specs_intermediate import get_intermediate_designs


def run_phase(phase_name: str, designs: list):
    print(f"=== Running Phase: {phase_name} ({len(designs)} designs) ===", flush=True)
    t0 = time.monotonic()
    results = []
    with AwisMCPClient() as client:
        for d in designs:
            cid = d["campaign_id"]
            rec = execute_workflow_experiment(client, d, run_alt=True)
            results.append(rec)
            bm = rec.get("bundle_metrics") or {}
            alt_summary = ", ".join(f"{a['id']}:{a['status']}({a.get('job_id','')})" for a in rec["alternatives"])
            print(
                f"  [{cid}] {rec['complexity']}/{rec['length_category']} "
                f"ops={rec['original_operations']} edges={rec['graph_edges']} "
                f"spec={rec['spec_bytes']}B status={rec['status']} "
                f"level={rec['verification_level']} "
                f"gen={rec['generate_ms']:.1f}ms qual={rec['qualification_elapsed_ms']}ms "
                f"cases={rec['cases_passed']}/{rec['cases_total']} "
                f"files={bm.get('file_count',0)} go_loc={bm.get('go_source_lines',0)}"
                + (f" alts=[{alt_summary}]" if alt_summary else ""),
                flush=True,
            )
    csv_path = update_csv_ledger()
    elapsed = time.monotonic() - t0
    print(f"=== Phase {phase_name} done in {elapsed:.2f}s | Ledger updated: {csv_path} ===\n", flush=True)
    return results


if __name__ == "__main__":
    phase = sys.argv[1] if len(sys.argv) > 1 else "all"
    if phase in ("basic", "all"):
        run_phase("basic", get_basic_designs())
    if phase in ("intermediate", "all"):
        run_phase("intermediate", get_intermediate_designs())
    if phase in ("advanced", "all"):
        run_phase("advanced", get_advanced_designs())
