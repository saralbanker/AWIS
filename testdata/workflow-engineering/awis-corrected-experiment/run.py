#!/usr/bin/env python3
"""Run the pinned invoice controls against the corrected experiment on Linux."""

import argparse
import concurrent.futures
import json
from pathlib import Path
import platform
import shutil
import sys
import tempfile

HERE = Path(__file__).resolve().parent
HISTORICAL = HERE.parent / "awis-linux-safety"
sys.path.insert(0, str(HISTORICAL))

from run import Runner, SOURCE
from freshness import files, run_freshness
from integrity import sha, write_json
from recovery import run_case, worker_file

ARMS = ("w2-handwritten", "w2-generated")


class Experiment(Runner):
    source = SOURCE

    def recovery_source(self, template, arm, module):
        return worker_file(template, arm, "invoice", module)

    def __init__(self, root, output, scratch, modules):
        super().__init__(root, output, scratch, modules)
        self.trial = scratch / "trial"
        (self.trial / "workspaces").mkdir(parents=True)
        shutil.copytree(root / "AWIS-productivity-trial/trial/verification", self.trial / "verification")
        for arm in ARMS:
            shutil.copytree(HERE / "comparators" / arm, self.trial / "workspaces" / arm)
        shutil.copytree(root / "AWIS-productivity-trial/trial/workspaces/w1-generated",
                        self.trial / "workspaces/w1-generated")

    def invoice(self, arm, path, module):
        target = path / "invoice"
        original = HISTORICAL / "fixtures/invoice_test.go"
        suite = original.read_text()
        # Reuse every case, oracle and store/step comparison. Replace only the
        # historical defect-signature expectation at the end of the driver.
        anchor = '\tif strings.HasSuffix(id, ".large-eur") {'
        assert suite.count(anchor) == 1
        suite = suite.split(anchor)[0] + '''	if actual != "pass" {
		t.Errorf("corrected invoice diverged from the frozen assertion: %v", failures)
	}
}
'''
        (target / "safety_invoice_test.go").write_text(suite)
        shutil.copyfile(HERE / "fixtures/invoice_policy_test.go", target / "experimental_policy_test.go")
        if arm == "w2-generated":
            completeness = (HISTORICAL / "fixtures/completeness_test.go").read_text()
            completeness = completeness.replace('"example.com/trial/w2-generated/', f'"{module}/')
            (target / "safety_completeness_test.go").write_text(completeness)
        template = (HISTORICAL / "fixtures/recovery_worker.go.in").read_text()
        worker = target / "safety_recovery_test.go"
        worker.write_text(self.recovery_source(template, arm, module))
        if not self.command(arm + "-format-worker", ["gofmt", "-w", worker], path):
            return False
        binary = self.scratch / f"{arm}.test"
        if not self.command(arm + "-build", ["go", "test", "-mod=readonly", "-race", "-trimpath",
                                           "-c", "-o", binary, "./invoice"], path):
            return False
        self.command(arm + "-build-metadata", ["go", "version", "-m", binary], path)
        log = arm + "-matrix"
        tested = self.command(log, [binary, "-test.v", "-test.count=1",
                              "-test.run=^(TestLinuxSafety(Invoice|Completeness)|TestExperimentalInvoicePolicy)$"],
                              path, {"AWIS_SAFETY_ARM": arm})
        self.go_results(log)
        self.zero_discount(arm)
        if arm == "w2-generated":
            self.invoice_binary = binary
        for version in ("1.0.0", "2.0.0"):
            self.add_result(run_case(self, arm, binary, version))
        write_json(self.output / f"{arm}-receipt.json", {
            "source": self.source,
            "delivered_comparator": files(HERE / "comparators" / arm),
            "scratch_comparator_and_suites": files(path),
            "frozen_invoice_fixture_sha256": sha(original),
            "frozen_matrix_sha256": sha(HISTORICAL / "matrix-parts/invoice.json"),
            "runner_sha256": sha(Path(__file__)),
            "binary_sha256": sha(binary),
            "matrix_log": f"logs/{log}.log",
            "matrix_log_sha256": sha(self.logs / f"{log}.log"),
            "matrix_process_passed": tested,
        })
        return tested

    def startup(self, path):
        package = path / "triage"
        shutil.copyfile(HISTORICAL / "fixtures/startup_test.go", package / "safety_startup_test.go")
        shutil.copyfile(HERE / "fixtures/startup_boundaries_test.go", package / "startup_boundaries_test.go")
        log = "startup-boundaries"
        ok = self.command(log, ["go", "test", "-mod=readonly", "-race", "-count=1", "-v",
                                "-run=^TestExperimentalStartupBoundaries$", "./triage"], path)
        self.go_results(log)
        return ok

    def corrected_matrix(self):
        expected = json.loads((HISTORICAL / "matrix-parts/invoice.json").read_text())
        rows = []
        for historic in expected:
            case_id = historic["id"]
            actual = self.case_results.get(case_id, {}).get("actual", "missing")
            rows.append(historic | {"historical_expected": historic["expected"],
                                    "expected": "pass", "actual": actual})
        write_json(self.output / "invoice-matrix.json", {"cases": rows})
        write_json(self.output / "case-results.json", self.case_results)
        invoice_ids = {key for key in self.case_results if key.startswith("invoice.")}
        if invoice_ids != {row["id"] for row in rows}:
            return False
        policy = [row for key, row in self.case_results.items() if key.startswith("policy.")]
        recovery = [row for key, row in self.case_results.items() if key.startswith("recovery.")]
        write_json(self.output / "invoice-policy-matrix.json", policy)
        write_json(self.output / "recovery-matrix.json", recovery)
        return (all(row["actual"] == "pass" for row in rows) and len(policy) == 46 and len(recovery) == 4
                and all(row["actual"] == "pass" for row in policy + recovery))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--workspace", type=Path, default=HERE.parent)
    parser.add_argument("--modules", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if platform.system() != "Linux":
        parser.error("Linux is required")
    root, output = args.workspace.resolve(), args.output.resolve()
    protected = (*root.glob("AWIS*"), root / "awis-linux-safety", root / "awis-unified-architecture")
    if any(output.is_relative_to(path.resolve()) for path in protected):
        parser.error("Use a new output directory outside the historical inputs")
    output.mkdir(parents=True)
    with tempfile.TemporaryDirectory(prefix="awis-corrected-") as scratch:
        experiment = Experiment(root, output, Path(scratch), args.modules.resolve())
        experiment.setup()
        all_arms = (*ARMS, "w1-generated")
        workspaces = {arm: experiment.workspace(arm) for arm in all_arms}
        profiles = {}
        with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
            jobs = {arm: pool.submit(experiment.arm_baseline, arm, *workspaces[arm]) for arm in ARMS}
            startup = pool.submit(experiment.startup, workspaces["w1-generated"][0])
            for arm in ARMS:
                profiles.update(jobs[arm].result())
            profiles["startup-boundary-probes"] = startup.result()
        for arm in ARMS:
            profiles[arm + "-functional-and-effects"] = experiment.invoice(arm, *workspaces[arm])
        profiles["generated-byte-regeneration"] = experiment.regenerate(workspaces)
        profiles["corrected-freshness"] = hasattr(experiment, "invoice_binary") and run_freshness(
            experiment, *workspaces["w2-generated"])
        profiles["corrected-matrices"] = experiment.corrected_matrix()
        experiment.command("source-clean-after", ["git", "status", "--porcelain=v1", "--untracked-files=all"],
                           experiment.repo)
        profiles["scratch-source-clean"] = not experiment.logtext("source-clean-after")
    write_json(output / "run-summary.json", profiles)
    return 0 if all(profiles.values()) else 1


if __name__ == "__main__":
    sys.exit(main())
