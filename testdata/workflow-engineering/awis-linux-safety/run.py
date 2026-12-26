#!/usr/bin/env python3
"""Replay the historical qualification and execute the disposable safety matrix."""

import argparse
import concurrent.futures
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import platform
import re
import shutil
import shlex
import sqlite3
import signal
import subprocess
import sys
import tempfile
import time

from integrity import inventory, preserved_trial, sha, write_json

HERE = Path(__file__).resolve().parent
SOURCE = "332d0a189df36819d00f9f79978c2782af332e9a"
BRANCH = "multi-file-workflow-generation-foundation"
ARMS = ("w1-handwritten", "w1-generated", "w2-handwritten", "w2-generated")
RESULT_MARKER = "AWIS_SAFETY_RESULT "


class Runner:
    def __init__(self, root, output, scratch, modules):
        self.root = root
        self.scratch = scratch
        self.output = output
        self.trial = root / "AWIS-productivity-trial/trial"
        self.repo = scratch / "source"
        self.logs = output / "logs"
        self.logs.mkdir(parents=True)
        self.origin = root / "AWIS-generation"
        self.env = {key: os.environ[key] for key in ("PATH",) if key in os.environ}
        self.env.update({
            "HOME": str(scratch), "TMPDIR": str(scratch / "tmp"),
            "GOCACHE": str(scratch / "go-build"), "GOMODCACHE": str(scratch / "modules"),
            "GOWORK": "off", "GOTOOLCHAIN": "local", "GOPROXY": "off",
            "GOSUMDB": "off", "GOENV": "off", "CGO_ENABLED": "1",
            "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0", "GIT_OPTIONAL_LOCKS": "0",
            "LC_ALL": "C", "TZ": "UTC", "PYTHONDONTWRITEBYTECODE": "1",
        })
        (scratch / "tmp").mkdir()
        self.modules = modules
        self.generator = scratch / "awis-gen"
        self.case_results = {}

    def command(self, name, argv, cwd=None, env=None, timeout=360, accept=(0,)):
        argv = [str(value) for value in argv]
        log = self.logs / f"{name}.log"
        start = time.monotonic()
        started_utc = datetime.now(timezone.utc).isoformat()
        working = cwd or self.scratch
        with log.open("wb") as destination, subprocess.Popen(
                argv, cwd=working, env=self.env | (env or {}), stdout=destination,
                stderr=subprocess.STDOUT, start_new_session=True) as child:
            try:
                status = child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                try:
                    os.killpg(child.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                child.wait()
                status = "timeout"
        elapsed = time.monotonic() - start
        write_json(self.logs / f"{name}.json", {
            "argv": argv, "cwd": str(working), "extra_env": env or {},
            "started_utc": started_utc, "wall_seconds": round(elapsed, 4),
            "status": status, "accepted_status": list(accept), "log": log.name,
            "bytes": log.stat().st_size})
        print(f"{name}: {status} ({elapsed:.2f}s)", flush=True)
        return status in accept

    def setup(self):
        if not self.modules.is_dir():
            raise RuntimeError(f"Offline Go module cache missing: {self.modules}")
        if not self.command("copy-module-cache",
                            ["cp", "-a", "--reflink=auto", self.modules, self.env["GOMODCACHE"]]):
            raise RuntimeError("Could not make a private Go module cache")
        if not self.command("clone-pinned-source", ["git", "-c", "protocol.file.allow=always", "clone",
                            "--quiet", "--no-local", "--no-checkout", "--single-branch",
                            "--branch", BRANCH, self.origin, self.repo]):
            raise RuntimeError("Could not prepare the isolated source clone")
        if not self.command("checkout-pinned-source",
                            ["git", "checkout", "--quiet", "--detach", SOURCE], self.repo):
            raise RuntimeError("Could not check out the pinned source")
        self.command("source-identity", ["git", "rev-parse", "HEAD", "HEAD^{tree}"], self.repo)
        self.command("source-clean-before", ["git", "status", "--porcelain=v1", "--untracked-files=all"], self.repo)
        if self.logtext("source-identity").splitlines()[0] != SOURCE or self.logtext("source-clean-before"):
            raise RuntimeError("Unexpected source or checkout contents")
        environment = {tool: subprocess.check_output(argv, env=self.env, text=True).strip()
                       for tool, argv in (("go", ["go", "version"]), ("git", ["git", "--version"]),
                                          ("cc", ["gcc", "--version"]), ("bash", ["bash", "--version"]))}
        write_json(self.output / "environment.json", {"uname": list(platform.uname()),
                   "python": platform.python_version(), "observer_sqlite": sqlite3.sqlite_version,
                   "tools": environment, "go_env": {key: value for key, value in self.env.items()
                                                    if key not in ("PATH",)},
                   "source": SOURCE, "branch": BRANCH, "repository": "saralbanker/AWIS",
                   "module_cache_input": str(self.modules), "scratch": str(self.scratch)})
        if not self.command("generator-build", ["go", "build", "-mod=readonly", "-o",
                                                self.generator, "./cmd/awis-gen"], self.repo):
            raise RuntimeError("Generator build failed")
        self.command("generator-build-metadata", ["go", "version", "-m", self.generator])
        write_json(self.output / "build.json", {"generator_sha256": sha(self.generator),
                   "go_mod_sha256": sha(self.repo / "go.mod"), "go_sum_sha256": sha(self.repo / "go.sum")})

    def logtext(self, name):
        return (self.logs / f"{name}.log").read_text(errors="replace")

    def workspace(self, arm):
        path = self.scratch / arm
        shutil.copytree(self.trial / "workspaces" / arm, path)
        mod = path / "go.mod"
        source = mod.read_text()
        updated, count = re.subn(r"(?m)^replace github\.com/awis/awis => .+$",
                                 f"replace github.com/awis/awis => {json.dumps(str(self.repo))}", source)
        if count != 1:
            raise RuntimeError(f"Expected one source replacement for {arm}")
        mod.write_text(updated)
        return path, source.splitlines()[0].split()[1]

    def arm_baseline(self, arm, path, module):
        app = self.command(f"{arm}-workspace", ["go", "test", "-mod=readonly", "-race",
                                                "-count=1", "-v", "./..."], path)
        runner = path / "runner"
        runner.mkdir()
        filename = f"{arm[:2]}_acceptance_test.go"
        suite = (self.trial / "verification" / filename).read_text()
        old = '"example.com/trial/target/'
        if suite.count(old) != 1:
            raise RuntimeError(f"Expected one trial import for {arm}")
        (runner / filename).write_text(suite.replace(old, f'"{module}/'))
        shared = self.command(f"{arm}-shared", ["go", "test", "-mod=readonly", "-race",
                                               "-count=1", "-v", "./runner"], path)
        return {f"{arm}-workspace": app, f"{arm}-shared": shared}

    def lab(self, name, script):
        parent = self.scratch / name
        parent.mkdir()
        command_ok = self.command(name, ["bash", script, parent], self.repo, timeout=900)
        created = list(parent.iterdir())
        if len(created) != 1:
            return False
        trees = created[0]
        if name == "nine-lane":
            for path in sorted(trees.iterdir()):
                if path.name != "awis" and path.is_file() and path.suffix in (
                        ".tsv", ".jsonl", ".json", ".txt", ".stderr"):
                    shutil.copyfile(path, self.logs / f"lab-{path.name}")
            status = trees / "status.tsv"
            if not status.is_file():
                return False
            lanes = [line.split("\t") for line in status.read_text().splitlines()]
            expected = {"cli-workspace.txt", "mcp.json", "authoring.jsonl", "engine.jsonl",
                        "execution-model.jsonl", "execution-crash.jsonl", "recovery-strict.jsonl",
                        "recovery-acceptance.jsonl", "generation.jsonl"}
            return command_ok and len(lanes) == 9 and {key for key, _ in lanes} == expected and all(
                value == "0" for _, value in lanes)
        stdout = self.logtext(name)
        return command_ok and "Linux generation lifecycle passed." in stdout and "input.Reference undefined" in stdout

    def regenerate(self, workspaces):
        comparisons = {}
        for arm, name, package in (("w1-generated", "triage", "triage"), ("w2-generated", "invoice", "invoice")):
            workspace, _ = workspaces[arm]
            for version in (1, 2):
                command = f"regenerate-{arm}-v{version}"
                ok = self.command(command, [self.generator, "-spec", f"specs/{name}-v{version}.json",
                                            "-out", command], workspace)
                original = workspace / package / f"generated_v{version}"
                reissued = workspace / command
                def hashes(tree):
                    return {str(p.relative_to(tree)): sha(p) for p in sorted(tree.rglob("*")) if p.is_file()}
                first, second = hashes(original), hashes(reissued)
                matches = ok and bool(first) and first == second
                comparisons[command] = {"matches": matches, "original": first, "regenerated": second}
        write_json(self.output / "regeneration.json", comparisons)
        return all(row["matches"] for row in comparisons.values())

    def full_baseline(self, workspaces):
        original = self.trial / "verification/awis-gen-negative-controls.sh"
        copied = self.scratch / original.name
        updated, count = re.subn(r"(?m)^GEN=.*$", f"GEN={shlex.quote(str(self.generator))}", original.read_text())
        if count != 1:
            raise RuntimeError("Expected exactly one original generator path")
        copied.write_text(updated)
        with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
            jobs = [pool.submit(self.arm_baseline, arm, *workspaces[arm]) for arm in ARMS]
            lab = pool.submit(self.lab, "nine-lane", "examples/authoring/qualify.sh")
            lifecycle = pool.submit(self.lab, "linux-lifecycle", "examples/generation/qualify-linux.sh")
            negative = pool.submit(self.command, "generator-negative-original", ["bash", copied])
            regression = pool.submit(self.command, "race-regression", [
                "go", "test", "-mod=readonly", "-race", "-count=1", "./internal/workflowgen",
                "./internal/authoring/...", "./internal/authormcp", "./workflowhost", "./sdk"], self.repo)
            results = {}
            for job in jobs:
                results.update(job.result())
            results.update({"nine-lane": lab.result(), "linux-lifecycle": lifecycle.result(),
                            "generator-negative-original": negative.result() and
                            "All 7" in self.logtext("generator-negative-original"),
                            "race-regression": regression.result()})
        results["original-generated-byte-equivalence"] = self.regenerate(workspaces)
        return results

    def go_results(self, log):
        for line in self.logtext(log).splitlines():
            if line.startswith(RESULT_MARKER):
                row = json.loads(line[len(RESULT_MARKER):])
                self.add_result(row | {"log": f"logs/{log}.log"})

    def add_result(self, row):
        name = row["id"]
        if name in self.case_results:
            raise RuntimeError(f"Duplicate observed case: {name}")
        self.case_results[name] = row

    def zero_discount(self, arm):
        rows = [self.case_results.get(f"invoice.{arm}.v{version}.normal") for version in (1, 2)]
        case_id = f"invoice.{arm}.zero-discount-equivalence"
        if any(row is None or row.get("actual") != "pass" for row in rows):
            self.add_result({"id": case_id, "actual": "error", "error": "Missing paired normal observations"})
            return
        original, discounted = rows
        v2_validate = discounted["validate"].copy()
        discount_output = v2_validate.pop("discount_cents", None)
        def stable_result(row):
            return {key: value for key, value in row["result"].items() if key not in ("InstanceID", "Version")}
        compared = {
            "positive_observations": all(row["actual"] == "pass" for row in rows),
            "zero_discount": discounted["discount_bps"] == discount_output == "0",
            "input": original["input"] == discounted["input"],
            "result": stable_result(original) == stable_result(discounted),
            "validate": original["validate"] == v2_validate,
            "policy": original["policy"] == discounted["policy"],
            "step_starts": original["inspection"]["StepStarts"] == discounted["inspection"]["StepStarts"],
            "initial_stores": original["initial_stores"] == discounted["initial_stores"],
            "final_stores": original["stores"] == discounted["stores"],
        }
        self.add_result({"id": case_id, "actual": "pass" if all(compared.values()) else "fail",
                         "compared": compared, "observations": [row["id"] for row in rows]})

    def app_safety(self, arm, path, module):
        from recovery import run_case, worker_file

        package = "triage" if arm.startswith("w1") else "invoice"
        target = path / package
        if arm.startswith("w2"):
            shutil.copyfile(HERE / "fixtures/invoice_test.go", target / "safety_invoice_test.go")
        if arm == "w1-generated":
            shutil.copyfile(HERE / "fixtures/startup_test.go", target / "safety_startup_test.go")
        if arm == "w2-generated":
            shutil.copyfile(HERE / "fixtures/completeness_test.go", target / "safety_completeness_test.go")
        template = (HERE / "fixtures/recovery_worker.go.in").read_text()
        source = target / "safety_recovery_test.go"
        source.write_text(worker_file(template, arm, package, module))
        self.command(f"{arm}-fixture-format", ["gofmt", "-w", source], path)
        binary = self.scratch / f"{arm}.test"
        if not self.command(f"{arm}-safety-build", ["go", "test", "-mod=readonly", "-race", "-trimpath",
                                                   "-c", "-o", binary, f"./{package}"], path):
            return False
        ok = True
        if arm != "w1-handwritten":
            log = f"{arm}-safety"
            ok = self.command(log, [binary, "-test.v", "-test.count=1",
                         "-test.run=^TestLinuxSafety(Invoice|Startup|Completeness)$"], path,
                         {"AWIS_SAFETY_ARM": arm})
            self.go_results(log)
        if arm.startswith("w2"):
            self.zero_discount(arm)
        if arm == "w2-generated":
            self.invoice_binary = binary
            log = "completeness-generated-smoke"
            smoke = self.command(log, ["go", "test", "-mod=readonly", "-race", "-count=1", "-v",
                                       "-run=^TestGeneratedDefinitionCompiles$", "./invoice/generated_v1"], path)
            smoke = smoke and "--- PASS: TestGeneratedDefinitionCompiles" in self.logtext(log)
            self.add_result({"id": "completeness.generated-smoke", "actual": "pass" if smoke else "error",
                             "log": f"logs/{log}.log"})
            ok = ok and smoke
        for version in ("1.0.0", "2.0.0"):
            self.add_result(run_case(self, arm, binary, version))
        return ok

    def matrix(self):
        rows = []
        defined = set()
        parts = HERE / "matrix-parts"
        names = ("completeness-recovery", "freshness", "invoice", "startup")
        for part in (parts / (name + ".json") for name in names):
            for expected in json.loads(part.read_text()):
                case_id = expected["id"]
                if expected["expected"] not in ("pass", "fail"):
                    raise ValueError(f"Invalid expected result for {case_id}")
                if case_id in defined:
                    raise RuntimeError(f"Duplicate expected case: {case_id}")
                defined.add(case_id)
                row = self.case_results.get(case_id, {"id": case_id, "actual": "missing"})
                outcome = ("pass" if row["actual"] == "pass" else "expected-negative") if (
                    row["actual"] == expected["expected"]) else "unexpected"
                rows.append(expected | {"actual": row["actual"], "outcome": outcome})
        unexpected_ids = sorted(self.case_results.keys() - defined)
        write_json(self.output / "case-results.json", self.case_results)
        write_json(self.output / "matrix.json", {"cases": rows, "unexpected_ids": unexpected_ids})
        return not unexpected_ids and all(row["outcome"] != "unexpected" for row in rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--workspace", type=Path, default=HERE.parent)
    parser.add_argument("--modules", type=Path, required=True, help="existing complete Go module cache")
    parser.add_argument("--output", type=Path, required=True, help="new evidence directory")
    parser.add_argument("--checks", choices=("all", "baseline", "safety"), default="all")
    args = parser.parse_args()
    if platform.system() != "Linux":
        raise SystemExit("This harness requires Linux and local SQLite")
    root, output = args.workspace.resolve(), args.output.resolve()
    protected = [path.resolve() for path in root.glob("AWIS*") if path.is_dir()]
    protected.append(root / "awis-unified-architecture")
    if any(output.is_relative_to(path) for path in protected):
        raise SystemExit("Use a new output directory outside the original workspaces and evidence packet")
    output.mkdir(parents=True, exist_ok=False)
    start = time.monotonic()
    before = inventory(root)
    archive = preserved_trial(root)
    write_json(output / "original-before.json", {"entries": before, "preserved_trial": archive})
    def harness_inputs():
        candidates = (*HERE.glob("*.py"), *(HERE / "fixtures").glob("*"), *(HERE / "matrix-parts").glob("*.json"))
        return {str(path.relative_to(HERE)): sha(path) for path in sorted(candidates) if path.is_file()}

    pinned_inputs = harness_inputs()
    write_json(output / "harness-inputs.json", pinned_inputs)
    profiles = {}
    case_matrix = None
    failure = None
    try:
        with tempfile.TemporaryDirectory(prefix="awis-linux-control-") as temporary:
            runner = Runner(root, output, Path(temporary), args.modules.resolve())
            runner.setup()
            workspaces = {arm: runner.workspace(arm) for arm in ARMS}
            if args.checks in ("all", "baseline"):
                profiles.update(runner.full_baseline(workspaces))
            if args.checks in ("all", "safety"):
                for arm in ARMS:
                    profiles[f"{arm}-safety-fixtures"] = runner.app_safety(arm, *workspaces[arm])
                from freshness import run_freshness
                profiles["qualification-freshness"] = hasattr(runner, "invoice_binary") and run_freshness(
                    runner, *workspaces["w2-generated"])
                case_matrix = runner.matrix()
            profiles["scratch-source-clean"] = runner.command(
                "source-clean-after", ["git", "status", "--porcelain=v1", "--untracked-files=all"], runner.repo
            ) and not runner.logtext("source-clean-after")
    except (OSError, ValueError, RuntimeError, KeyError, subprocess.SubprocessError) as err:
        failure = str(err)
        print(f"Harness error: {failure}", file=sys.stderr)
    finally:
        after = inventory(root)
        after_archive = preserved_trial(root)
        write_json(output / "original-after.json", {"entries": after, "preserved_trial": after_archive})
        if harness_inputs() != pinned_inputs:
            failure = "Harness source changed during execution"
        changed = [path for path in sorted(before.keys() | after.keys()) if before.get(path) != after.get(path)]
        original_same = not changed and after_archive == archive
        write_json(output / "integrity.json", {"identical": original_same, "changed_paths": changed,
                   "original_entries": len(before), "preserved_trial": archive,
                   "before_sha256": sha(output / "original-before.json"),
                   "after_sha256": sha(output / "original-after.json")})
        commands = [json.loads(path.read_text()) for path in (output / "logs").glob("*.json")
                    if not path.name.startswith("lab-")]
        write_json(output / "run-summary.json", {"checks": args.checks, "profiles": profiles,
                   "case_matrix": case_matrix, "integrity": original_same, "harness_error": failure,
                   "harness_revision_sha256": sha(output / "harness-inputs.json"),
                   "wall_seconds": round(time.monotonic() - start, 4),
                   "command_wall_seconds_sum": round(sum(cmd["wall_seconds"] for cmd in commands), 4),
                   "machine_scope": "Runner wall time includes setup, builds, concurrent baseline tests, witness and integrity checks."})
    if failure or not original_same or case_matrix is False or not all(profiles.values()):
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
