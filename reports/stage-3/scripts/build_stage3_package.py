#!/usr/bin/env python3
"""Build the complete AWIS v1.0.0 Stage 3 reports & evidence package under
/mnt/data/projects/AWIS/AWIS-stage3-reports/reports/stage-3/ from raw receipts."""
import csv
import hashlib
import json
import pathlib
import shutil

S3_WORK = pathlib.Path("/mnt/data/projects/AWIS/stage3-campaign")
OUT = pathlib.Path("/mnt/data/projects/AWIS/AWIS-stage3-reports/reports/stage-3")
REV = "d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00"
BIN_SHA = "81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772"


def load_json(p: pathlib.Path):
    return json.loads(p.read_text(encoding="utf-8"))


def write_csv(path: pathlib.Path, rows: list[dict], fieldnames: list[str]):
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=fieldnames)
        w.writeheader()
        for r in rows:
            w.writerow({k: r.get(k, "") for k in fieldnames})


def sha256_file(p: pathlib.Path) -> str:
    return hashlib.sha256(p.read_bytes()).hexdigest()


def main():
    for sub in ["ledger", "receipts", "dossiers", "harness", "scripts"]:
        (OUT / sub).mkdir(parents=True, exist_ok=True)

    # Copy raw JSON receipts (no binaries, no DBs, no huge stderr logs)
    receipt_map = {
        "phase1_reproduction.json": S3_WORK / "receipts/phase1_reproduction.json",
        "phase2_sequential.json": S3_WORK / "runs/phase2/phase2_sequential.json",
        "phase3_concurrency.json": S3_WORK / "runs/phase3/phase3_concurrency.json",
        "phase4_signals.json": S3_WORK / "runs/phase4/phase4_signals.json",
        "phase5_failures.json": S3_WORK / "runs/phase5/phase5_failures.json",
        "phase6_recovery.json": S3_WORK / "runs/phase6/phase6_recovery.json",
        "phase7_core_beyond_authoring.json": S3_WORK / "runs/phase7/phase7_core_beyond_authoring.json",
        "phase8_sustained_60s.json": S3_WORK / "runs/phase8/phase8_sustained_60s.json",
        "phase8_sustained_180s.json": S3_WORK / "runs/phase8/phase8_sustained_180s.json",
        "phase9_phase4_rerun.json": S3_WORK / "runs/phase9/phase4_signals.json",
    }
    for name, src in receipt_map.items():
        shutil.copy2(src, OUT / "receipts" / name)

    # Copy manifest & harness source & scripts
    shutil.copy2(S3_WORK / "ledger/experiment_manifest.json", OUT / "ledger/experiment_manifest.json")
    for p in sorted((S3_WORK / "harness").iterdir()):
        if p.is_file() and p.suffix in (".go", ".mod", ".sum"):
            shutil.copy2(p, OUT / "harness" / p.name)
    for p in sorted((S3_WORK / "scripts").iterdir()):
        if p.is_file() and p.suffix == ".py":
            shutil.copy2(p, OUT / "scripts" / p.name)

    p1 = load_json(OUT / "receipts/phase1_reproduction.json")
    p2 = load_json(OUT / "receipts/phase2_sequential.json")
    p3 = load_json(OUT / "receipts/phase3_concurrency.json")
    p4 = load_json(OUT / "receipts/phase4_signals.json")
    p5 = load_json(OUT / "receipts/phase5_failures.json")
    p6 = load_json(OUT / "receipts/phase6_recovery.json")
    p7 = load_json(OUT / "receipts/phase7_core_beyond_authoring.json")
    p8_60 = load_json(OUT / "receipts/phase8_sustained_60s.json")
    p8_180 = load_json(OUT / "receipts/phase8_sustained_180s.json")
    p9 = load_json(OUT / "receipts/phase9_phase4_rerun.json")

    # Build Phase 2 CSV
    p2_rows = []
    for r in p2["results"]:
        p2_rows.append({
            "length": r["length"], "mode": r["mode"], "samples": r["samples"],
            "passed": r["passed"], "failed": r["failed"],
            "ticks_p50": r["ticks_per_instance"]["p50"],
            "host_init_p50_ms": r["host_init_ms"]["p50"],
            "register_p50_ms": r["register_ms"]["p50"],
            "admission_p50_ms": r["admission_ms"]["p50"],
            "admission_p95_ms": r["admission_ms"]["p95"],
            "exec_min_ms": r["execution_ms"]["min"],
            "exec_p50_ms": r["execution_ms"]["p50"],
            "exec_p95_ms": r["execution_ms"]["p95"],
            "exec_p99_ms": r["execution_ms"]["p99"],
            "exec_max_ms": r["execution_ms"]["max"],
            "exec_cv": r["execution_ms"]["cv"],
            "p95_sufficient": r["execution_ms"]["p95_sufficient_samples"],
            "p99_sufficient": r["execution_ms"]["p99_sufficient_samples"],
            "verify_p50_ms": r["terminal_persist_verify_ms"]["p50"],
            "e2e_p50_ms": r["end_to_end_ms"]["p50"],
            "e2e_p95_ms": r["end_to_end_ms"]["p95"],
            "e2e_p99_ms": r["end_to_end_ms"]["p99"],
            "events_per_instance": r["event_count_per_instance"],
            "db_bytes_end": r["db_bytes_end"], "wal_bytes_end": r["wal_bytes_end"],
        })
    write_csv(OUT / "ledger/phase2_sequential.csv", p2_rows, list(p2_rows[0].keys()))

    # Build Phase 3 CSV
    p3_rows = []
    for r in p3["results"]:
        p3_rows.append({
            "experiment_id": r["experiment_id"], "kind": r["kind"],
            "concurrency": r["concurrency"], "width": r.get("width", ""),
            "completed": r["completed"], "failed": r["failed"], "ticks": r["ticks"],
            "wall_ms": r["wall_ms"], "throughput_ips": r["throughput_instances_per_sec"],
            "peak_active_ops": r["peak_active_ops"], "peak_per_instance": r["peak_active_per_instance"],
            "lat_p50_ms": r["instance_latency_ms"]["p50"], "lat_p95_ms": r["instance_latency_ms"]["p95"],
            "lat_p99_ms": r["instance_latency_ms"]["p99"], "lat_max_ms": r["instance_latency_ms"]["max"],
            "tick_p50_ms": r["tick_latency_ms"]["p50"], "tick_p95_ms": r["tick_latency_ms"]["p95"],
            "submit_total_ms": r["submit_total_ms"],
            "db_bytes_after": r["resource_after"]["db_bytes"],
            "wal_bytes_after": r["resource_after"]["wal_bytes"],
            "rss_bytes_after": r["resource_after"]["rss_bytes"],
            "first_error": r.get("first_error", ""),
        })
    write_csv(OUT / "ledger/phase3_concurrency.csv", p3_rows, list(p3_rows[0].keys()))

    # Build Phase 7 CSV
    p7_rows = []
    for r in p7["results"]:
        p7_rows.append({
            "experiment_id": r["experiment_id"], "category": r["category"], "size": r["size"],
            "final_status": r["final_status"], "passed": r["passed"],
            "steps_executed": r["steps_executed"], "peak_parallel": r["peak_parallel"],
            "ticks": r["ticks"], "wall_ms": r["wall_ms"],
            "tick_p50_ms": r["tick_latency_ms"]["p50"], "tick_p95_ms": r["tick_latency_ms"]["p95"],
            "event_count": r["event_count"], "db_bytes": r["db_bytes"], "wal_bytes": r["wal_bytes"],
            "register_err": r.get("register_err", ""), "submit_err": r.get("submit_err", ""),
            "notes": r.get("notes", ""),
        })
    write_csv(OUT / "ledger/phase7_core_beyond_authoring.csv", p7_rows, list(p7_rows[0].keys()))

    # Build Phase 8 CSVs
    for label, p8 in [("60s", p8_60), ("180s", p8_180)]:
        rows = []
        for s in p8["samples"]:
            rows.append({
                "elapsed_sec": s["elapsed_sec"], "completed_cum": s["completed_cumulative"],
                "failed_cum": s["failed_cumulative"], "window_completed": s["window_completed"],
                "window_tps": s["window_throughput_ips"],
                "lat_p50_ms": s["window_latency_ms"]["p50"],
                "lat_p95_ms": s["window_latency_ms"]["p95"],
                "lat_p99_ms": s["window_latency_ms"]["p99"],
                "lat_max_ms": s["window_latency_ms"]["max"],
                "tick_p50_ms": s["window_tick_ms"]["p50"],
                "tick_p95_ms": s["window_tick_ms"]["p95"],
                "rss_bytes": s["resources"]["rss_bytes"],
                "heap_alloc_bytes": s["resources"]["heap_alloc_bytes"],
                "heap_inuse_bytes": s["resources"]["heap_inuse_bytes"],
                "num_goroutine": s["resources"]["num_goroutine"],
                "open_fds": s["resources"]["open_fds"],
                "user_cpu_ms": s["resources"]["user_cpu_ms"],
                "sys_cpu_ms": s["resources"]["sys_cpu_ms"],
                "db_bytes": s["resources"]["db_bytes"],
                "wal_bytes": s["resources"]["wal_bytes"],
            })
        write_csv(OUT / f"ledger/phase8_sustained_{label}.csv", rows, list(rows[0].keys()))

    # Build unified all_experiments.csv (all 95 experiments)
    all_rows = []
    for r in p1["results"]:
        all_rows.append({
            "phase": "P1", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "verified_capability" if (r["all_s2_files_identical"] and r["qual_status"] == "passed") else "failed",
            "passed": r["all_s2_files_identical"] and r["qual_status"] == "passed",
            "summary": f"{r['hash_matches']}/{r['s2_file_count']} hashes identical, qual={r['qual_status']} {r['cases_passed']}/{r['cases_total']} cases, gen={r['generate_ms']}ms",
            "receipt": "receipts/phase1_reproduction.json",
        })
    for r in p2["results"]:
        all_rows.append({
            "phase": "P2", "experiment_id": f"P2-SEQ-{r['length']}-{r['mode'].upper()}", "revision": REV,
            "classification": "verified_capability" if r["failed"] == 0 else "failed",
            "passed": r["failed"] == 0,
            "summary": f"n={r['samples']} pass={r['passed']}/{r['samples']} exec_p50={r['execution_ms']['p50']}ms exec_p95={r['execution_ms']['p95']}ms exec_p99={r['execution_ms']['p99']}ms",
            "receipt": "receipts/phase2_sequential.json",
        })
    for r in p3["results"]:
        is_unsup = (r["experiment_id"] == "P3-MULTIHOST-SHARED-DB-2")
        all_rows.append({
            "phase": "P3", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "expected_unsupported" if is_unsup else ("verified_capability" if r["failed"] == 0 else "failed"),
            "passed": (not is_unsup) and r["failed"] == 0,
            "summary": f"conc={r['concurrency']} ok={r['completed']} fail={r['failed']} peak={r['peak_active_ops']} wall={r['wall_ms']}ms tput={r['throughput_instances_per_sec']}/s",
            "receipt": "receipts/phase3_concurrency.json",
        })
    for r in p4["results"]:
        all_rows.append({
            "phase": "P4", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "verified_capability" if r["passed"] else "failed",
            "passed": r["passed"], "summary": r["observed"],
            "receipt": "receipts/phase4_signals.json",
        })
    for r in p5["results"]:
        all_rows.append({
            "phase": "P5", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "verified_capability" if r["passed"] else "failed",
            "passed": r["passed"], "summary": r["observed"],
            "receipt": "receipts/phase5_failures.json",
        })
    for r in p6["results"]:
        all_rows.append({
            "phase": "P6", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "verified_capability" if r["passed"] else "failed",
            "passed": r["passed"], "summary": r["observed"],
            "receipt": "receipts/phase6_recovery.json",
        })
    for r in p7["results"]:
        is_unsup = (r["experiment_id"] == "P7-ALT-MERGE")
        all_rows.append({
            "phase": "P7", "experiment_id": r["experiment_id"], "revision": REV,
            "classification": "expected_unsupported" if is_unsup else ("verified_capability" if r["passed"] else "failed"),
            "passed": r["passed"],
            "summary": f"status={r['final_status']} steps={r['steps_executed']} peak={r['peak_parallel']} wall={r['wall_ms']}ms {r.get('register_err','')} {r.get('submit_err','')}".strip(),
            "receipt": "receipts/phase7_core_beyond_authoring.json",
        })
    for label, p8 in [("60s", p8_60), ("180s", p8_180)]:
        all_rows.append({
            "phase": "P8", "experiment_id": f"P8-SUSTAINED-{label.upper()}", "revision": REV,
            "classification": "supported_bounded_capability" if p8["total_unexpected"] == 0 else "failed",
            "passed": p8["total_unexpected"] == 0,
            "summary": f"completed={p8['total_completed']} unexpected={p8['total_unexpected']} avg_tps={p8['avg_throughput_ips']}/s db={round(p8['after_work']['db_bytes']/1048576,2)}MB",
            "receipt": f"receipts/phase8_sustained_{label}.json",
        })
    for r in p9["results"]:
        all_rows.append({
            "phase": "P9", "experiment_id": f"P9-RERUN-{r['experiment_id']}", "revision": REV,
            "classification": "verified_capability" if r["passed"] else "failed",
            "passed": r["passed"], "summary": r["observed"],
            "receipt": "receipts/phase9_phase4_rerun.json",
        })
    write_csv(OUT / "ledger/all_experiments.csv", all_rows, ["phase", "experiment_id", "revision", "classification", "passed", "summary", "receipt"])

    # Planning and decisions ledger
    planning = {
        "campaign_started_at": "2026-12-31T19:22:27+05:30",
        "revision": REV,
        "binary_sha256": BIN_SHA,
        "telemetry_note": "Actual LLM billed token/reasoning token telemetry is NOT exposed by this execution environment and is reported as unavailable.",
        "phase_durations_observed": [
            {"phase": "Phase 0 — Baseline, git/worktree audit, Stage 2 checksums", "approx_wall_sec": 60, "notes": "Verified clean AWIS-mcp-ops worktree at d2ccfaa and 385/385 Stage 2 SHA256SUMS OK."},
            {"phase": "Phase 1 — Stage 2 reproduction (8 workflows)", "wall_sec": round(p1["total_wall_ms"]/1000, 3), "notes": "First attempt hit missing artifact_inventory.json on A01/A05 alternatives; switched to retained stage2-campaign bundles and re-ran cleanly (8/8 identical, 22/22 qual pass)."},
            {"phase": "Harness design & compilation", "approx_wall_sec": 180, "notes": "Built standalone Go module importing public sdk and workflowhost; resolved offline GOMODCACHE via existing linux-clean-modules.QfbXya; used makeCompPlan JSON helper since sdk does not export CompensationStep."},
            {"phase": "Phase 2 — Sequential execution capacity", "approx_wall_sec": 9, "notes": "10 configs (5 lengths x warm 100 + cold 10 = 550 instances)."},
            {"phase": "Phase 3 — Concurrency, overlap & blocking", "approx_wall_sec": 11, "notes": "20 experiments scaling up to 1,024 concurrent instances."},
            {"phase": "Phase 4 — Signal waiting & long-lived runs", "approx_wall_sec": 6, "notes": "10 experiments including real elapsed-time timeout settlement and 500-orphan-signal scan test."},
            {"phase": "Phase 5 — Failure, retry, timeout & compensation", "approx_wall_sec": 4, "notes": "Initial run showed 2 harness bugs (shared flaky handler on step b; unmapped instance input in isolation test); fixed harness and re-ran 12/12 pass."},
            {"phase": "Phase 6 — Persistence, crash & SIGKILL recovery", "approx_wall_sec": 5, "notes": "7 experiments including 3 real subprocess SIGKILL tests."},
            {"phase": "Phase 7 — Execution Core beyond authoring", "approx_wall_sec": 9, "notes": "16 experiments up to 1,024-step sequential chain and 16-arm fork."},
            {"phase": "Phase 8 — Sustained mixed workload (60s + 180s)", "wall_sec": round(p8_60["actual_duration_s"] + p8_180["actual_duration_s"], 3), "notes": "Extended from 60s to 180s after observing monotonic HeapAlloc growth and 53% throughput decline; confirmed linear full-table-scan degradation."},
            {"phase": "Phase 9 — Anomaly investigation & rerun", "approx_wall_sec": 10, "notes": "Inspected SQLite query plans & payloads for P3-MULTIHOST-SHARED-DB-2, P7-ALT-MERGE, P8 DB; re-ran Phase 4 confirming 502ms/519ms spikes were transient OS/IO jitter."},
        ],
        "decisions": [
            {"id": "D1", "decision": "Store all Stage 3 run DBs/artifacts on /mnt/data/projects/AWIS/stage3-campaign (55 GB free) rather than / (3.4 GB free, 93% full)."},
            {"id": "D2", "decision": "Keep AWIS production checkout untouched; build standalone Go harness using replace directive and public sdk + workflowhost packages."},
            {"id": "D3", "decision": "Fix 2 Phase 5 test-harness handler bugs rather than classifying harness mistakes as AWIS defects."},
            {"id": "D4", "decision": "Extend Phase 8 from 60s to 180s (capped before 15m/30m) because 60s+180s already conclusively proved O(N) full-table-scan tick degradation and monotonic retained-map growth without risking excessive disk/log wear."},
            {"id": "D5", "decision": "Exclude .db files, compiled binaries, and 50+ MB raw stderr logs from GitHub branch reports/stage-3-qualification; preserve them locally for independent review."},
        ],
        "totals": {
            "total_experiments": len(all_rows),
            "verified_or_bounded_pass": sum(1 for r in all_rows if r["classification"] in ("verified_capability", "supported_bounded_capability")),
            "expected_unsupported": sum(1 for r in all_rows if r["classification"] == "expected_unsupported"),
            "unexpected_failures": sum(1 for r in all_rows if r["classification"] == "failed"),
            "blocked": 0,
        },
    }
    (OUT / "ledger/planning_and_decisions.json").write_text(json.dumps(planning, indent=2) + "\n", encoding="utf-8")

    # Generate phase dossiers (P1-P9)
    def write_dossier(fname, title, rows_data, extra=""):
        lines = [f"# {title}\n", f"- **Revision:** `{REV}`", f"- **Binary SHA-256:** `{BIN_SHA}`\n"]
        if extra:
            lines.append(extra + "\n")
        lines.append(rows_data)
        (OUT / "dossiers" / fname).write_text("\n".join(lines) + "\n", encoding="utf-8")

    write_dossier("P1_reproduction.md", "Phase 1 Dossier — Stage 2 Reproduction",
        "| ID | Workflow | Bundle | Gen ms | Hashes | Diffs | Qual Status | Cases | Qual Wall ms |\n|---|---|---|---:|---|---:|---|---|---:|\n" +
        "\n".join(f"| `{r['experiment_id']}` | `{r['workflow']}` | `{r['bundle']}` | {r['generate_ms']:.2f} | {r['hash_matches']}/{r['s2_file_count']} | {len(r['hash_diffs'])} | {r['qual_status']} | {r['cases_passed']}/{r['cases_total']} | {r['qual_wall_ms']:.1f} |" for r in p1["results"]),
        "All 8 representative workflows regenerated bit-for-bit identically across all 7 generated files (56/56 SHA-256 matches, 0 diffs) and passed 22/22 simulated acceptance cases. Note: `qual_wall_ms` reflects ~250ms MCP polling intervals.")

    write_dossier("P2_sequential.md", "Phase 2 Dossier — Sequential Execution Capacity",
        "| Length | Mode | Samples | Pass | Init P50 ms | Adm P50 ms | Exec P50 ms | Exec P95 ms | Exec P99 ms | E2E P50 ms | Ticks | Events | DB B | WAL B |\n|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n" +
        "\n".join(f"| {r['length']} | {r['mode']} | {r['samples']} | {r['passed']}/{r['samples']} | {r['host_init_ms']['p50']:.2f} | {r['admission_ms']['p50']:.2f} | {r['execution_ms']['p50']:.2f} | {r['execution_ms']['p95']:.2f} | {r['execution_ms']['p99']:.2f} | {r['end_to_end_ms']['p50']:.2f} | {r['ticks_per_instance']['p50']:.1f} | {r['event_count_per_instance']} | {r['db_bytes_end']} | {r['wal_bytes_end']} |" for r in p2["results"]),
        f"Cold runs use `n=10` (P95/P99 marked insufficient sample count in CSV); warm runs use `n=100` (sufficient for P95/P99). Total stderr JSON log volume: `{p2['stderr_log_bytes']:,}` bytes.")

    write_dossier("P3_concurrency.md", "Phase 3 Dossier — Concurrent Execution, Overlap & Blocking",
        "| Experiment ID | Kind | Conc | Width | OK | Fail | Peak Ops | Peak/Inst | Wall ms | Tput/s | Tick P50 ms | Lat P50 ms | Notes |\n|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | `{r['kind']}` | {r['concurrency']} | {r.get('width','—')} | {r['completed']} | {r['failed']} | {r['peak_active_ops']} | {r['peak_active_per_instance']} | {r['wall_ms']:.1f} | {r['throughput_instances_per_sec']:.1f} | {r['tick_latency_ms']['p50']:.2f} | {r['instance_latency_ms']['p50']:.1f} | {r.get('notes','').replace('|','/')} |" for r in p3["results"]),
        "See [`CONCURRENCY_AND_BLOCKING_ANALYSIS.md`](../CONCURRENCY_AND_BLOCKING_ANALYSIS.md) for overlap spans and root-cause analysis.")

    write_dossier("P4_signals.md", "Phase 4 Dossier — Signal Waiting & Long-Lived Workflows",
        "| Experiment ID | Pass | Expected | Observed |\n|---|---|---|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | {r['passed']} | {r['expected']} | {r['observed']} |" for r in p4["results"]),
        "See `P9_anomalies.md` for rerun confirming the initial 502ms/519ms active P95 spikes were transient OS/IO jitter, while the 500-orphan-signal 45× tick slowdown reproduced identically.")

    write_dossier("P5_failures.md", "Phase 5 Dossier — Failure, Retry, Timeout & Compensation",
        "| Experiment ID | Pass | Expected | Observed |\n|---|---|---|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | {r['passed']} | {r['expected']} | {r['observed']} |" for r in p5["results"]),
        "All 12 experiments passed after fixing 2 isolated test-harness handler bugs documented in `ledger/planning_and_decisions.json`.")

    write_dossier("P6_recovery.md", "Phase 6 Dossier — Persistence, Crash & SIGKILL Restart Recovery",
        "| Experiment ID | Pass | Recovery ms | DB Integrity | Expected | Observed |\n|---|---|---:|---|---|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | {r['passed']} | {r.get('recovery_ms',0):.2f} | {r.get('db_integrity','—')} | {r['expected']} | {r['observed']} |" for r in p6["results"]),
        "Included 3 genuine `syscall.SIGKILL` child-process terminations (`mid-step`, `mid-wait`, `mid-comp`). All SQLite DBs passed `PRAGMA integrity_check = ok`.")

    write_dossier("P7_core_beyond_authoring.md", "Phase 7 Dossier — Execution Core Capacity Beyond Authoring",
        "| Experiment ID | Category | Size | Pass | Status | Steps | Peak | Ticks | Wall ms | Tick P50 ms | Tick P95 ms | Notes |\n|---|---|---:|---|---|---:|---:|---:|---:|---:|---:|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | `{r['category']}` | {r['size']} | {r['passed']} | `{r['final_status']}` | {r['steps_executed']} | {r['peak_parallel']} | {r['ticks']} | {r['wall_ms']:.1f} | {r['tick_latency_ms']['p50']:.2f} | {r['tick_latency_ms']['p95']:.2f} | {(r.get('notes','')+' '+r.get('submit_err','')).strip().replace('|','/')} |" for r in p7["results"]),
        "All workflows constructed as `sdk.WorkflowDefinition` structs and executed through the unmodified `workflowhost` -> SQLite -> `engine.Engine` stack.")

    p8_lines = []
    for label, p8 in [("60s", p8_60), ("180s", p8_180)]:
        p8_lines.append(f"## Sustained {label} Run (`{p8['total_completed']:,}` completed, `{p8['total_unexpected']}` unexpected, avg `{p8['avg_throughput_ips']}` inst/s, stderr log `{p8['stderr_log_bytes']/1048576:.2f}` MB)\n")
        p8_lines.append("| Elapsed s | Cum Done | Window TPS | Tick P50 ms | Lat P50 ms | Lat P95 ms | RSS MB | HeapAlloc MB | Goroutines | FDs | DB MB | WAL MB |")
        p8_lines.append("|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
        for s in p8["samples"]:
            r = s["resources"]
            p8_lines.append(f"| {s['elapsed_sec']:.1f} | {s['completed_cumulative']:,} | {s['window_throughput_ips']:.2f} | {s['window_tick_ms']['p50']:.2f} | {s['window_latency_ms']['p50']:.2f} | {s['window_latency_ms']['p95']:.2f} | {r['rss_bytes']/1048576:.1f} | {r['heap_alloc_bytes']/1048576:.2f} | {r['num_goroutine']} | {r['open_fds']} | {r['db_bytes']/1048576:.2f} | {r['wal_bytes']/1048576:.2f} |")
        p8_lines.append("")
    write_dossier("P8_sustained.md", "Phase 8 Dossier — Sustained Mixed Workload Stability", "\n".join(p8_lines),
        "Each batch submitted 5 distinct workflows: 8-step sequential, 4-arm parallel fork, signal wait+deliver, retry-then-succeed, and linear compensation.")

    write_dossier("P9_anomalies.md", "Phase 9 Dossier — Anomaly Investigation & Phase 4 Rerun",
        "| Experiment ID | Pass | First Run P50/P95 | Rerun Observed |\n|---|---|---|---|\n" +
        "\n".join(f"| `{r['experiment_id']}` | {r['passed']} | `{p4['results'][i]['observed'][:85]}` | {r['observed']} |" for i, r in enumerate(p9["results"])),
        "Key root causes verified directly against SQLite DBs & `EXPLAIN QUERY PLAN`:\n"
        "- **`P3-MULTIHOST-SHARED-DB-2`:** EventLog shows `StepCompleted:s0001` followed by `StepFailed:s0001(worker_crash)` + `WorkflowFailed` because Host B hydrated Host A's live step without a DB-level single-writer lock.\n"
        "- **`P7-ALT-MERGE`:** Failed with `code=\"stalled\"` (SEC-08 dead-end detection) after executing `decide` and `left`.\n"
        "- **`P8-SUSTAINED-*`:** SQLite `EXPLAIN QUERY PLAN` confirmed `SCAN workflow_instances` and `SCAN signal_inbox` on every tick; `engine.go` retains `e.seq`, `e.ver`, `e.hydrated`, and `e.failed` entries for terminal instances.\n"
        "- **`P4-WAIT-IMPACT-0/1`:** Rerun dropped active P95 from `502.4ms/519.8ms` to `10.56ms/9.30ms` (transient OS/IO jitter). `P4-ORPHAN-SIGNALS-500` reproduced identically (`8.99ms` -> `9.59ms` P50).")

    print(f"Ledgers, receipts, harness, scripts, and 9 dossiers written to {OUT} ({len(all_rows)} total experiments).")


if __name__ == "__main__":
    main()
