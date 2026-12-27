#!/usr/bin/env python3
"""Qualify the private Managed Host Lifecycle with both invoice comparators."""

import argparse
import importlib.util
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("corrected_baseline", HERE / "run.py")
baseline = importlib.util.module_from_spec(spec)
spec.loader.exec_module(baseline)
from freshness import files
from integrity import sha, write_json


class ManagedExperiment(baseline.Experiment):
    def __init__(self, repo, output, scratch, modules, cache):
        baseline.Runner.__init__(self, repo, output, scratch, modules)
        self.repo = repo
        self.source = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=repo, text=True).strip()
        self.trial = scratch / "trial"
        shutil.copytree(HERE.parent / "verification", self.trial / "verification")
        shutil.copytree(HERE / "comparators", self.trial / "workspaces")
        self.env.update(GOMODCACHE=str(modules), GOCACHE=str(cache))
        self.approved = {}

    def command(self, name, argv, cwd=None, env=None, **options):
        executable = Path(argv[0])
        if executable in self.approved:
            env = (env or {}) | {"AWIS_INVOICE_FIXTURE_EXECUTABLE": self.approved[executable]}
        passed = super().command(name, argv, cwd, env, **options)
        if passed and name in {f"{arm}-build" for arm in baseline.ARMS}:
            binary = self.scratch / f"{name.removesuffix('-build')}.test"
            self.approved[binary] = sha(binary)
            self.env["AWIS_INVOICE_FIXTURE_EXECUTABLE"] = self.approved[binary]
        return passed

    def recovery_source(self, template, arm, module):
        source = super().recovery_source(template, arm, module)
        source = source.replace('"encoding/json"', '"encoding/json"\n"errors"')
        source = source.replace('"github.com/awis/awis/workflowhost"',
                                '"github.com/awis/awis/internal/managedinvoicefixture"\n'
                                '"github.com/awis/awis/internal/managedhost"')
        source = source.replace(
            'host, err := workflowhost.Open(os.Getenv("AWIS_SAFETY_RECOVERY_DB"), handlers...)',
            'host, err := managedinvoicefixture.Open(ctx, os.Getenv("AWIS_SAFETY_RECOVERY_DB"), '
            f'"{arm.removeprefix("w2-")}", observedBindings(defs, handlers), phase == "cut")')
        begin = source.index("\t\tfor _, def := range defs")
        end = source.index("\t\tvar input", begin)
        source = source[:begin] + source[end:]
        source = source.replace('case "resume":\n', '''case "resume":
        // v1 remains executable for existing work and closed to new admissions.
        if _, err := profile.StartVersion(ctx, "1.0.0", nil); !errors.Is(err, managedhost.ErrNotAdmitted) {
            t.Fatalf("closed version admission returned %v", err)
        }
''')
        return source + '''
func observedBindings(defs []*sdk.WorkflowDefinition, handlers []sdk.StepHandler) []managedinvoicefixture.Binding {
    var versions []managedinvoicefixture.Binding
    for _, def := range defs {
        required := make(map[string]bool)
        for _, step := range def.Steps {
            required[string(step.Handler)] = true
            if step.Compensation != nil {
                required[string(step.Compensation.Handler)] = true
            }
        }
        binding := managedinvoicefixture.Binding{Definition: def}
        for _, handler := range handlers {
            if required[handler.ID()] {
                binding.Handlers = append(binding.Handlers, handler)
            }
        }
        versions = append(versions, binding)
    }
    return versions
}
'''

    def suites(self, arm, path, module):
        runner = path / "runner"
        runner.mkdir()
        suite = (self.trial / "verification/w2_acceptance_test.go").read_text()
        (runner / "w2_acceptance_test.go").write_text(suite.replace('"example.com/trial/target/', f'"{module}/'))
        binary = self.scratch / f"{arm}-shared.test"
        built = self.command(f"{arm}-shared-build", [
            "go", "test", "-mod=readonly", "-race", "-c", "-o", binary, "./runner"], path)
        if built:
            self.approved[binary] = sha(binary)
        return {
            f"{arm}-workspace-suite": self.command(f"{arm}-workspace",
                [self.scratch / f"{arm}.test", "-test.count=1", "-test.v"], path,
                {"AWIS_SAFETY_ARM": arm}),
            f"{arm}-shared-suite": built and self.command(f"{arm}-shared",
                [binary, "-test.count=1", "-test.v"], runner),
            f"{arm}-generated-packages": self.command(f"{arm}-generated-packages", [
                "go", "test", "-mod=readonly", "-race", "./invoice/...",
                "-run", "^TestGeneratedDefinitionCompiles$"], path),
        }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--modules", type=Path, required=True)
    parser.add_argument("--cache", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if sys.platform != "linux":
        parser.error("Linux is required")
    os.umask(0o077)
    output = args.output.resolve()
    output.mkdir(parents=True)
    repo = HERE.parents[2]
    with tempfile.TemporaryDirectory(prefix="awis-managed-qualification-") as name:
        run = ManagedExperiment(repo, output, Path(name), args.modules.resolve(), args.cache.resolve())
        subjects = {
            "commit": run.source,
            "prototype": files(repo / "internal/managedhost"),
            "storage": files(repo / "internal/storage"),
            "fixture_launcher": files(repo / "internal/managedinvoicefixture"),
            "suite_inputs": files(HERE.parent, lambda path: "__pycache__" not in path.parts),
        }
        write_json(output / "subjects.json", subjects)
        profiles = {}
        workspaces = {arm: run.workspace(arm) for arm in baseline.ARMS}
        for arm, (path, module) in workspaces.items():
            profiles[f"{arm}-functional-and-effects"] = run.invoice(arm, path, module)
            if (run.scratch / f"{arm}.test") in run.approved:
                profiles.update(run.suites(arm, path, module))
        profiles["managed-matrices"] = run.corrected_matrix()
        profiles["generator-build"] = run.command("generator-build", [
            "go", "build", "-mod=readonly", "-o", run.generator, "./cmd/awis-gen"], repo)
        if profiles["generator-build"] and hasattr(run, "invoice_binary"):
            path, module = workspaces["w2-generated"]
            profiles["managed-freshness"] = baseline.run_freshness(run, path, module)
        write_json(output / "run-summary.json", profiles)
    return 0 if all(profiles.values()) else 1


if __name__ == "__main__":
    sys.exit(main())
