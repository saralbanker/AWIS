"""Local verifier-owned subject and narrowly scoped evidence controls."""

from copy import deepcopy
import hashlib
import json
from pathlib import Path
import shutil

from integrity import sha, write_json

BASELINE_GRAPH = "11774dde2d4824482c7edf5fb76d346742e08e01ace06d72123eb8c98305669e"
PROOF_ID = "invoice.w2-generated.v1.normal"
MARKER = "AWIS_SAFETY_RESULT "


def digest(obj):
    return hashlib.sha256(json.dumps(obj, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def files(path, select=None):
    return {str(p.relative_to(path)): sha(p) for p in sorted(path.rglob("*"))
            if p.is_file() and (select is None or select(p))}


def verify(subject, receipt, proof):
    # The test runner controls all three inputs. This is a local comparison of
    # evidence references for one declared verification obligation.
    if receipt is None:
        return ["missing-receipt"]
    if receipt.get("status") != "executed-pass":
        return ["no-successful-execution"]
    expected = receipt.get("subject", {})
    differences = sorted(key for key in subject.keys() | expected.keys() if subject.get(key) != expected.get(key))
    if differences:
        return differences
    if not proof.is_file():
        return ["missing-proof"]
    if receipt.get("proof_sha256") != sha(proof):
        return ["proof-content"]
    if receipt.get("case") != PROOF_ID:
        return ["scope"]
    lines = proof.read_text().splitlines()
    observations = [json.loads(line[len(MARKER):]) for line in lines if line.startswith(MARKER)]
    if len(observations) != 1 or observations[0].get("id") != PROOF_ID or observations[0].get("actual") != "pass":
        return ["missing-acceptance-observation"]
    if "PASS" not in lines or not any(line.startswith("--- PASS: TestLinuxSafetyInvoice") for line in lines):
        return ["missing-pass-status"]
    return []


def run_freshness(runner, workspace, _module):
    work = runner.scratch / "freshness"
    work.mkdir()
    evidence = runner.output / "freshness"
    evidence.mkdir()
    source = workspace / "specs/invoice-v1.json"
    raw = source.read_text()
    target = '"effect": "pure"'
    if target not in raw:
        raise ValueError("The pinned invoice spec has no declared pure effect to change")
    (work / "base.json").write_text(raw)
    (work / "drift.json").write_text(raw.replace(target, '"effect": "extension"', 1))
    for variant in ("base", "drift"):
        if not runner.command(f"freshness-generate-{variant}", [runner.generator, "-spec",
                              variant + ".json", "-out", variant], work):
            return False
    base, drift = [json.loads((work / variant / "qualification.json").read_text()) for variant in ("base", "drift")]
    base_inventory, drift_inventory = [files(work / variant) for variant in ("base", "drift")]
    changed_files = sorted(key for key in base_inventory.keys() | drift_inventory.keys()
                           if base_inventory.get(key) != drift_inventory.get(key))
    expected_drift = deepcopy(base["steps"])
    expected_drift[0]["effect"] = "extension"
    if (base["workflow_sha256"] != BASELINE_GRAPH or drift["workflow_sha256"] != BASELINE_GRAPH
            or base["steps"][0]["effect"] != "pure" or expected_drift != drift["steps"]
            or changed_files != ["README.md", "qualification.json"]
            or base_inventory != files(workspace / "invoice/generated_v1")):
        raise ValueError("The effect-only historical regeneration signature changed")
    for variant in ("base", "drift"):
        for artifact in ("qualification.json", "README.md"):
            shutil.copyfile(work / variant / artifact, evidence / f"{variant}-{artifact}")
        shutil.copyfile(work / f"{variant}.json", evidence / f"{variant}-spec.json")
    proof_log = "freshness-normal-proof"
    binary = runner.invoice_binary
    proof_ok = runner.command(proof_log, [binary, "-test.v", "-test.count=1",
        r"-test.run=^TestLinuxSafetyInvoice$/^invoice\.w2-generated\.v1\.normal$"], workspace,
        {"AWIS_SAFETY_ARM": "w2-generated"})
    if not proof_ok:
        return False
    proof = runner.logs / f"{proof_log}.log"
    application = workspace / "invoice"
    app_revision = files(application, lambda p: p.parent == application and p.suffix == ".go"
                         and not p.name.endswith("_test.go"))
    provider = "adapter_v1.go"
    changed_provider = work / provider
    changed_provider.write_bytes((application / provider).read_bytes() + b"\n// Provider revision control.\n")
    drift_application = app_revision | {provider: sha(changed_provider)}
    changed_suite = work / "suite.go"
    suite = application / "safety_invoice_test.go"
    changed_suite.write_bytes(suite.read_bytes() + b"\n// Suite revision control.\n")
    alternate = work / "changed.test"
    if not runner.command("freshness-build-drift", ["go", "test", "-mod=readonly", "-race", "-trimpath",
            "-ldflags=-buildid=awis-safety-build-drift", "-c", "-o", alternate, "./invoice"], workspace):
        return False
    subject = {
        "source": runner.source if hasattr(runner, "source") else
                  runner.repo.joinpath(".git/HEAD").read_text().strip(),
        "generator": sha(runner.generator), "workflow": BASELINE_GRAPH, "render": digest(base_inventory),
        "app_provider": digest(app_revision), "build": sha(binary), "suite": sha(suite),
        "verifier_code": sha(Path(__file__)),
        "fixture_spec": sha(source), "dependency_lock": sha(workspace / "go.sum"),
    }
    receipt = {"subject": subject, "status": "executed-pass", "case": PROOF_ID, "proof_sha256": sha(proof)}
    controls = {
        "unchanged": (subject.copy(), receipt, proof, []),
        "effects": (subject | {"render": digest(drift_inventory), "fixture_spec": sha(work / "drift.json")},
                    receipt, proof, ["fixture_spec", "render"]),
        "application-provider": (subject | {"app_provider": digest(drift_application)}, receipt, proof, ["app_provider"]),
        "build": (subject | {"build": sha(alternate)}, receipt, proof, ["build"]),
        "suite": (subject | {"suite": sha(changed_suite)}, receipt, proof, ["suite"]),
        "skipped": (subject, receipt | {"status": "skipped"}, proof, ["no-successful-execution"]),
        "missing": (subject, None, proof, ["missing-receipt"]),
        "missing-proof": (subject, receipt, work / "absent.log", ["missing-proof"]),
    }
    write_json(evidence / "receipt.json", receipt)
    write_json(evidence / "comparison.json", {"base_inventory": base_inventory, "drift_inventory": drift_inventory,
               "changed_files": changed_files, "base_app_files": app_revision, "drift_app_files": drift_application,
               "base_graph": base["workflow_sha256"], "drift_graph": drift["workflow_sha256"]})
    matched = True
    evidence_rows = {}
    for name, (current, reported, proof_file, wanted) in controls.items():
        reasons = verify(current, reported, proof_file)
        actual = "fail" if reasons else "pass"
        if reasons != wanted:
            actual = "error"
            matched = False
        row = {"id": f"freshness.{name}", "actual": actual, "reasons": reasons,
               "expected_reasons": wanted, "subject": current,
               "receipt_status": reported.get("status") if reported else None,
               "proof": str(proof_file), "evidence": "freshness/controls.json"}
        evidence_rows[name] = row
        runner.add_result(row)
    write_json(evidence / "controls.json", evidence_rows)
    return matched
