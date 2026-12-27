"""Independent SQLite and handler-receipt witness for a named pure-step cut."""

from collections import Counter
from contextlib import closing
from copy import deepcopy
import json
import selectors
import signal
import sqlite3
import subprocess
import time

from integrity import write_json

WORKER_MARKER = b"AWIS_RECOVERY_WORKER "
BINDINGS = {
    "w1-handwritten": "return compileWorkflows(newLockedStores(stores))",
    "w2-handwritten": """
        g := &storeGuard{s: stores}
        d1, h1, err := compileV1(g)
        if err != nil { return nil, nil, err }
        d2, h2, err := compileV2(g)
        return []*sdk.WorkflowDefinition{d1, d2}, append(h1, h2...), err
    """,
    "w1-generated": """
        state := newDomainState(stores)
        d1, h1, _, err := witnessV1.Compile(&adapterV1{state: state})
        if err != nil { return nil, nil, err }
        d2, h2, _, err := witnessV2.Compile(&adapterV2{state: state})
        return []*sdk.WorkflowDefinition{d1, d2}, append(h1, h2...), err
    """,
    "w2-generated": """
        d1, h1, _, err := witnessV1.Compile(&adapterV1{stores: stores})
        if err != nil { return nil, nil, err }
        d2, h2, _, err := witnessV2.Compile(&adapterV2{stores: stores})
        return []*sdk.WorkflowDefinition{d1, d2}, append(h1, h2...), err
    """,
}


def worker_file(template, arm, package, module):
    imports = ""
    if arm.endswith("-generated"):
        imports = "\n".join(f'witnessV{version} "{module}/{package}/generated_v{version}"'
                            for version in (1, 2))
    host = "&persistentHost{}"
    if arm == "w1-generated":
        host = "&persistentHost{namespace: defs[0].Namespace, id: defs[0].ID}"
    return (template.replace("@PACKAGE@", package).replace("@IMPORTS@", imports)
            .replace("@BINDINGS@", BINDINGS[arm]).replace("@HOST_FIELDS@", host))


def triage_trial(version):
    identifier = f"TKT-905{version[0]}"
    inputs = {"ticket_id": identifier, "customer_tier": "enterprise", "subject": "security",
              "body": "outage", "reported_at": "2026-12-01T00:00:00Z"}
    queue, person, severity, category, tier = "oncall-sec", "sec-1", "critical", "security", "enterprise"
    if version == "2.0.0":
        tier, severity, category, queue, person = "standard", "normal", "inquiry", "oncall-sre", "sre-1"
        inputs.update(customer_tier=tier, subject="general question", body="help", vip_override="true")
    record = f"escalated:{identifier}:{person}:{queue}:15m:2026-12-01T00:15:00Z"
    roster = {
        "oncall-sec": [{"Name": "sec-1", "Available": True, "ReservedBy": ""}],
        "oncall-sre": [{"Name": name, "Available": True, "ReservedBy": ""} for name in ("sre-1", "sre-2")],
        "tier2-eng": [], "tier1-support": [],
    }
    before = {"Roster": roster, "FailPageFor": {}, "Alerts": None, "Queued": None, "Records": {}}
    after = deepcopy(before)
    after["Roster"][queue][0].update(Available=False, ReservedBy=identifier)
    summary = "|".join((identifier, tier, severity, category, queue, "15"))
    after.update(Alerts=[{"TicketID": identifier, "Assignee": person, "Queue": queue,
                          "Summary": summary}], Records={identifier: record})
    return ("support-triage", "support-ops", inputs, record, before, after,
            ["parse_ticket", "assess_sla", "assign_oncall", "page_oncall"], {"assign_oncall", "page_oncall"})


def invoice_trial(version):
    identifier = f"INV-905{version[0]}"
    inputs = {"invoice_id": identifier, "vendor_id": "V-100", "currency": "USD",
              "line_items_json": '[{"sku":"desk","qty":1,"unit_cents":10000}]',
              "cost_center": "CC-ENG", "scenario": "ok"}
    amount, vendor, cost_center = 10800, "V-100", "CC-ENG"
    if version == "2.0.0":
        amount, vendor, cost_center = 12960, "V-300", "CC-MKT"
        inputs.update(vendor_id=vendor, cost_center=cost_center, discount_bps="2000",
                      line_items_json='[{"sku":"booth","qty":1,"unit_cents":15000}]')
    reservation, journal = f"RES-{identifier}", f"JRN-{identifier}"
    record = f"posted:{identifier}:{journal}:{cost_center}:{amount}"
    before = {"ApprovedVendors": {v: True for v in ("V-100", "V-200", "V-300")},
              "BudgetRemaining": {"CC-ENG": 100000, "CC-OPS": 40000, "CC-MKT": 20000},
              "Reservations": {}, "Journals": {}, "Audits": {}, "ReviewQueue": None}
    after = deepcopy(before)
    after["BudgetRemaining"][cost_center] -= amount
    after["Reservations"][reservation] = {"ID": reservation, "InvoiceID": identifier,
                                            "CostCenter": cost_center, "AmountCents": amount}
    after["Journals"][journal] = {"ID": journal, "InvoiceID": identifier, "VendorID": vendor, "Currency": "USD",
                                 "CostCenter": cost_center, "TotalCents": amount,
                                 "USDEquivalentCents": amount, "ReservationID": reservation}
    after["Audits"][identifier] = record
    return ("invoice-approval", "finance-ops", inputs, record, before, after,
            ["validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"],
            {"reserve_budget", "post_ledger", "write_audit"})


def snapshot(db):
    # Use a separate read-only SQLite implementation and include live WAL commits.
    with closing(sqlite3.connect(f"{db.as_uri()}?mode=ro", uri=True, timeout=2)) as conn:
        conn.row_factory = sqlite3.Row
        conn.execute("BEGIN")

        def rows(sql):
            return [dict(row) for row in conn.execute(sql)]

        return {
            "instances": rows("SELECT instance_id, definition_id, definition_version, namespace, "
                              "status, current_steps, variables FROM workflow_instances ORDER BY instance_id"),
            "events": rows("SELECT * FROM execution_events ORDER BY instance_id, sequence_num, event_id"),
            "definitions": rows("SELECT * FROM workflow_definitions ORDER BY id, version"),
        }


def observer_line(pipe, capture, timeout=20):
    with selectors.DefaultSelector() as selector:
        selector.register(pipe, selectors.EVENT_READ)
        deadline = time.monotonic() + timeout
        buffered = b""
        while time.monotonic() < deadline:
            if not selector.select(max(0, deadline - time.monotonic())):
                break
            chunk = pipe.read1(4096)
            if not chunk:
                raise RuntimeError(f"Worker exited before its checkpoint: {buffered!r}")
            capture.write(chunk)
            buffered += chunk
            if len(buffered) > 65536:
                raise RuntimeError("Recovery worker output limit exceeded")
            while b"\n" in buffered:
                line, buffered = buffered.split(b"\n", 1)
                if line.startswith(WORKER_MARKER):
                    return json.loads(line[len(WORKER_MARKER):])
        raise TimeoutError("Recovery worker did not report a parked checkpoint")


def receipt_rows(path):
    return [json.loads(line) for line in path.read_bytes().splitlines()]


def counts(events, event_type):
    return Counter(row["step_id"].replace("-", "_") for row in events if row["event_type"] == event_type)


def control(condition, description):
    if not condition:
        raise ValueError(description)


def validate_receipts(receipts, instance, phase, steps, effects):
    observations = [(row["step"], row["state"]) for row in receipts]
    expected = [(step, state) for step in steps for state in ("entered", "returned")]
    control(observations == expected and all(row["phase"] == phase and row["attempt"] == 1
            and row["instance"] == instance and row["handler"] for row in receipts),
            "Independent handler receipts differ from the declared cut or execution path")
    return dict(Counter(row["step"] for row in receipts
                        if row["step"] in effects and row["state"] == "returned"))


def run_case(runner, arm, binary, version):
    trial = triage_trial if arm.startswith("w1") else invoice_trial
    workflow, namespace, inputs, terminal, baseline, recovered, steps, effects = trial(version)
    pure = steps[0]
    case_id = f"recovery.{arm}.v{version[0]}"
    case = runner.scratch / case_id
    case.mkdir()
    db = case / "workflow.sqlite"
    receipts = case / "receipts.jsonl"
    receipts.touch()
    argv = [str(binary), "-test.run=^TestSafetyRecoveryWorker$", "-test.count=1"]
    env = {"AWIS_SAFETY_RECOVERY_DB": str(db), "AWIS_SAFETY_RECOVERY_RECEIPTS": str(receipts),
           "AWIS_SAFETY_RECOVERY_VERSION": version, "AWIS_SAFETY_RECOVERY_INPUT": json.dumps(inputs)}
    data = {"id": case_id, "argv": argv, "env": env, "pure_step": pure,
            "expected_record": terminal, "expected_steps": steps, "expected_version": version}
    destination = runner.output / "recovery" / case_id
    destination.mkdir(parents=True)
    began = time.monotonic()
    try:
        with (destination / "cut-worker.stderr").open("wb") as stderr:
            worker = subprocess.Popen(argv, env=runner.env | env | {"AWIS_SAFETY_RECOVERY_PHASE": "cut"},
                                      cwd=case, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=stderr)
            try:
                with (destination / "cut-worker.stdout").open("wb") as capture:
                    checkpoint = observer_line(worker.stdout, capture)
                instance = checkpoint["instance"]
                before = snapshot(db)
                pre_receipts = receipt_rows(receipts)
                data.update(checkpoint=checkpoint, before_kill=before, before_receipts=pre_receipts,
                            worker_pid=worker.pid)
                started = counts(before["events"], "StepStarted")
                committed = counts(before["events"], "StepCompleted")
                states = before["instances"]
                selected = states[0] if len(states) == 1 else {}
                control(selected.get("instance_id") == instance and selected.get("definition_id") == workflow
                        and selected.get("namespace") == namespace and selected.get("definition_version") == version
                        and selected.get("status") == "running", "The declared instance was not independently live")
                control(sorted(row["version"] for row in before["definitions"]) == ["1.0.0", "2.0.0"],
                        "The fixture did not register both supported versions")
                pre_events = before["events"]
                control([row["event_type"] for row in pre_events] ==
                        ["WorkflowStarted", "StepStarted", "StepCompleted"],
                        "The cut contains events outside the first successful execution")
                control(all(row["instance_id"] == instance for row in pre_events),
                        "The prefix contains another instance")
                payload = json.loads(pre_events[-1]["payload"])
                control(started == committed == {pure: 1} and payload.get("attempt") == 1
                        and bool(payload.get("outputs")), "Expected exactly one durable pure-step commitment")
                control(checkpoint["stores"] == baseline, "Application stores changed before interruption")
                data["effects_before_kill"] = validate_receipts(pre_receipts, instance, "cut", [pure], effects)
                control(not data["effects_before_kill"], "An application effect ran before interruption")
                control(worker.poll() is None, "Worker did not remain alive at the external checkpoint")
                worker.send_signal(signal.SIGKILL)
                data["kill_returncode"] = worker.wait(timeout=10)
                control(data["kill_returncode"] == -signal.SIGKILL, "Worker death was not SIGKILL")
            finally:
                if worker.poll() is None:
                    worker.kill()
                    worker.wait(timeout=10)
                worker.stdin.close()
                worker.stdout.close()
        after_kill = snapshot(db)
        data["after_kill"] = after_kill
        control(after_kill == before and receipt_rows(receipts) == pre_receipts,
                "Database projection, event prefix, or receipts changed across the process cut")
        ok = runner.command(case_id + "-resume", argv, case, env | {
            "AWIS_SAFETY_RECOVERY_PHASE": "resume", "AWIS_SAFETY_RECOVERY_INSTANCE": instance}, timeout=30)
        control(ok, "Recovery worker did not close successfully")
        resume_lines = [line for line in runner.logtext(case_id + "-resume").splitlines()
                        if line.startswith(WORKER_MARKER.decode())]
        control(len(resume_lines) == 1, "Missing or ambiguous recovery report")
        report = json.loads(resume_lines[0][len(WORKER_MARKER):])
        after = snapshot(db)
        post_receipts = receipt_rows(receipts)
        data.update(after_resume=after, after_receipts=post_receipts, resume=report)
        total_events = after["events"]
        control(total_events[:len(pre_events)] == pre_events and len(total_events) > len(pre_events),
                "Recovered event history did not retain the exact original prefix")
        states = after["instances"]
        control(len(states) == 1 and states[0]["instance_id"] == instance
                and states[0]["definition_id"] == workflow and states[0]["namespace"] == namespace
                and states[0]["definition_version"] == version and states[0]["status"] == "completed"
                and after["definitions"] == after_kill["definitions"], "Recovery changed the instance or definition")
        sequences = [row["sequence_num"] for row in total_events]
        control(all(row["instance_id"] == instance for row in total_events)
                and total_events[-1]["event_type"] == "WorkflowCompleted"
                and all(previous < current for previous, current in zip(sequences, sequences[1:])),
                "Recovered execution history is incomplete or inconsistent")
        control(counts(total_events, "StepStarted") == counts(total_events, "StepCompleted") == dict.fromkeys(steps, 1)
                and not counts(total_events, "StepFailed"), "Unexpected step execution counts")
        result = report["result"]
        control(result["Version"] == version and result["InstanceID"] == instance and result["Error"] == ""
                and result["Status"] == "completed" and result["Record"] == terminal, "Wrong terminal business result")
        control(report["stores"] == recovered, "Recovered application state differed from the frozen fixture")
        control(post_receipts[:len(pre_receipts)] == pre_receipts, "Original receipts changed during recovery")
        data["simulated_effect_counts"] = validate_receipts(post_receipts[len(pre_receipts):], instance,
                                                           "resume", steps[1:], effects)
        data["actual"] = "pass"
    except (ValueError, RuntimeError, TimeoutError, OSError, sqlite3.Error, KeyError, subprocess.TimeoutExpired) as err:
        data.update(actual="error", error=str(err))
    finally:
        data["wall_seconds"] = round(time.monotonic() - began, 4)
        write_json(destination / "witness.json", data)
        (destination / "receipts.jsonl").write_bytes(receipts.read_bytes())
    return {"id": case_id, "actual": data["actual"], "evidence": str(destination.relative_to(runner.output)),
            "error": data.get("error")}
