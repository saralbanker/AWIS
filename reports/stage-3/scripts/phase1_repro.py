#!/usr/bin/env python3
"""Phase 1: Reproduce 8 representative Stage 2 workflows in a completely isolated
workspace and compare every generated file SHA-256 against Stage 2 evidence."""
import hashlib
import json
import pathlib
import shutil
import sys
import time

sys.path.insert(0, "/mnt/data/projects/AWIS/AWIS-stage2-reports/reports/stage-2/scripts")
from mcp_client import AwisMCPClient  # noqa: E402

STAGE2_REPORTS = pathlib.Path("/mnt/data/projects/AWIS/AWIS-stage2-reports/reports/stage-2")
STAGE3_ROOT = pathlib.Path("/mnt/data/projects/AWIS/stage3-campaign")
P1_ROOT = STAGE3_ROOT / "runs" / "phase1"
BUNDLES_DIR = P1_ROOT / "bundles"
JOBS_DIR = P1_ROOT / "jobs"

TARGETS = [
    ("B06", STAGE2_REPORTS / "workflows/B06", "stage3-p1-b06-stock-audit", None),
    ("B08", STAGE2_REPORTS / "workflows/B08", "stage3-p1-b08-batch-traveler", None),
    ("I03", STAGE2_REPORTS / "workflows/I03", "stage3-p1-i03-claim-adjudication", None),
    ("I04", STAGE2_REPORTS / "workflows/I04", "stage3-p1-i04-release-gate", None),
    ("I06", STAGE2_REPORTS / "workflows/I06", "stage3-p1-i06-telecom-provision", None),
    ("I08", STAGE2_REPORTS / "workflows/I08", "stage3-p1-i08-bridge-inspection", None),
    ("A01/linear-saga", STAGE2_REPORTS / "workflows/A01/alternatives/linear-saga", "stage3-p1-a01-linear-saga", pathlib.Path("/mnt/data/projects/AWIS/stage2-campaign/bundles/stage2-a01-alt-linear")),
    ("A05/linear-5undo", STAGE2_REPORTS / "workflows/A05/alternatives/linear-5undo", "stage3-p1-a05-linear-5undo", pathlib.Path("/mnt/data/projects/AWIS/stage2-campaign/bundles/stage2-a05-alt-linear")),
]


def sha256_file(p: pathlib.Path) -> str:
    return hashlib.sha256(p.read_bytes()).hexdigest()


def main():
    if P1_ROOT.exists():
        shutil.rmtree(P1_ROOT)
    BUNDLES_DIR.mkdir(parents=True, exist_ok=True)
    JOBS_DIR.mkdir(parents=True, exist_ok=True)

    t_start = time.monotonic()
    results = []
    with AwisMCPClient(bundles_dir=BUNDLES_DIR, jobs_dir=JOBS_DIR) as client:
        for label, s2_dir, bundle_name, s2_bundle_dir in TARGETS:
            spec_path = s2_dir / ("original_spec.json" if (s2_dir / "original_spec.json").exists() else "spec.json")
            suite_path = s2_dir / "suite.json"
            inv_path = s2_dir / "artifact_inventory.json"

            spec_obj = json.loads(spec_path.read_text(encoding="utf-8"))
            spec_json = json.dumps(spec_obj, separators=(",", ":"))
            suite_obj = json.loads(suite_path.read_text(encoding="utf-8"))
            suite_json = json.dumps(suite_obj, separators=(",", ":"))
            if inv_path.exists():
                s2_inv = json.loads(inv_path.read_text(encoding="utf-8"))
                s2_files = {k: v["sha256"] for k, v in s2_inv["files"].items()}
            elif s2_bundle_dir is not None and s2_bundle_dir.exists():
                s2_files = {p.relative_to(s2_bundle_dir).as_posix(): sha256_file(p) for p in sorted(s2_bundle_dir.rglob("*")) if p.is_file()}
            else:
                s2_files = {}

            is_err_v, val_data, val_ms, _, _ = client.call_tool(
                "awis_validate", {"format": "go-requirements", "specification": spec_json}
            )
            gen_err = True
            gen_ms = 0.0
            gen_data = None
            bundle_files = {}
            matched = []
            diffs = []
            qual_receipt = None
            qual_wall_ms = 0.0
            qual_polls = 0
            qual_status = None
            cases_passed = 0
            cases_total = 0
            job_id = None
            qs_err = True
            qs_ms = 0.0

            if not is_err_v:
                spec_ref = val_data.get("specification_ref", spec_json)
                gen_err, gen_data, gen_ms, _, _ = client.call_tool(
                    "awis_generate", {"bundle": bundle_name, "specification": spec_ref}
                )
                if not gen_err:
                    bdir = BUNDLES_DIR / bundle_name
                    for p in sorted(bdir.rglob("*")):
                        if p.is_file():
                            bundle_files[p.relative_to(bdir).as_posix()] = sha256_file(p)
                    for fname, fhash in sorted(bundle_files.items()):
                        if fname in s2_files:
                            if s2_files[fname] == fhash:
                                matched.append(fname)
                            else:
                                diffs.append({"file": fname, "s2": s2_files[fname], "s3": fhash})

                    t_q = time.monotonic()
                    qs_err, qstart, qs_ms, _, _ = client.call_tool(
                        "qualification_start",
                        {
                            "check": "generated",
                            "bundle": bundle_name,
                            "specification": spec_json,
                            "suite_json": suite_json,
                        },
                    )
                    if not qs_err:
                        job_id = qstart["id"]
                        qual_receipt, qual_polls = client.wait_for_job(job_id)
                        qual_wall_ms = (time.monotonic() - t_q) * 1000.0
                        qual_status = qual_receipt.get("state") or qual_receipt.get("status")
                        cases = qual_receipt.get("result", {}).get("cases", [])
                        if not cases and isinstance(qual_receipt.get("cases"), list):
                            cases = qual_receipt["cases"]
                        cases_total = len(cases)
                        cases_passed = sum(1 for c in cases if c.get("passed"))

            all_ident = (len(diffs) == 0 and len(matched) == len(s2_files) and len(bundle_files) == len(s2_files))
            rec = {
                "experiment_id": f"P1-{label.replace('/', '_')}",
                "workflow": label,
                "bundle": bundle_name,
                "spec_sha256": hashlib.sha256(spec_json.encode("utf-8")).hexdigest(),
                "validate_error": is_err_v,
                "validate_ms": round(val_ms, 3),
                "generate_error": gen_err,
                "generate_ms": round(gen_ms, 3),
                "gen_file_count": len(bundle_files),
                "s2_file_count": len(s2_files),
                "hash_matches": len(matched),
                "hash_diffs": diffs,
                "all_s2_files_identical": all_ident,
                "bundle_files": bundle_files,
                "qual_start_error": qs_err,
                "qual_start_ms": round(qs_ms, 3),
                "qual_job_id": job_id,
                "qual_status": qual_status,
                "qual_wall_ms": round(qual_wall_ms, 3),
                "qual_polls": qual_polls,
                "cases_passed": cases_passed,
                "cases_total": cases_total,
                "qual_duration_ms": qual_receipt.get("duration_ms") if isinstance(qual_receipt, dict) else None,
                "qual_receipt": qual_receipt,
            }
            results.append(rec)
            print(f"{label:16s} val={not is_err_v} gen_ms={gen_ms:6.2f} hashes={len(matched)}/{len(s2_files)} diffs={len(diffs)} qual={qual_status} cases={cases_passed}/{cases_total} q_wall={qual_wall_ms:7.1f}ms")

    total_ms = (time.monotonic() - t_start) * 1000.0
    out = {
        "phase": "Phase 1 - Stage 2 Reproduction",
        "revision": "d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00",
        "binary_sha256": "81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772",
        "total_wall_ms": round(total_ms, 3),
        "workflows_tested": len(results),
        "all_hashes_identical": sum(1 for r in results if r["all_s2_files_identical"]),
        "all_qual_passed": sum(1 for r in results if r["qual_status"] == "passed"),
        "results": results,
    }
    out_path = STAGE3_ROOT / "receipts" / "phase1_reproduction.json"
    out_path.write_text(json.dumps(out, indent=2) + "\n", encoding="utf-8")
    print(f"\nPhase 1 complete in {total_ms:.1f} ms | hashes_identical={out['all_hashes_identical']}/{len(results)} | qual_passed={out['all_qual_passed']}/{len(results)}")


if __name__ == "__main__":
    main()
