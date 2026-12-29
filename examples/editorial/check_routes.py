"""Check the captured qualification output of the trusted editorial workflow."""
from collections import defaultdict, Counter
import json
from pathlib import Path
import sys

traces = defaultdict(list)
for line in Path(sys.argv[1]).read_text().splitlines():
    item = json.loads(line)
    if item.get("Output", "").startswith("{"):
        name = item["Test"].split("/", 1)[1]
        traces[name].append(json.loads(item["Output"]))

cases = []
for name, trace in traces.items():
    if name.startswith("invalid/") or name == "validation-before-hold":
        branch = "failed"
        expected = ["validate"]
    elif name in {"approved", "licensed-approved", "declined", "staff-declined"}:
        branch = "decline" if name.endswith("declined") else "publish"
        expected = ["validate", "rights", "sponsorship", "review", branch]
    elif name in {"minimum", "maximum", "trim-and-preserve"}:
        branch = "direct"
        expected = ["validate", "rights", "sponsorship", branch]
    else:
        branch = "hold"
        expected = ["validate", "rights", branch]
    ids = {e["instance_id"] for e in trace}
    assert len(ids) == 1, (name, ids)
    steps = [e["step_id"] for e in trace if e.get("event_type") == "StepStarted"]
    assert steps == expected, (name, steps)
    outcome = [e["event_type"] for e in trace if e.get("event_type", "").startswith("Workflow")]
    assert outcome == ["WorkflowStarted", "WorkflowFailed" if branch == "failed" else "WorkflowCompleted"], (name, outcome)
    signals = [e["msg"] for e in trace if "signal_name" in e]
    if "review" in expected:
        assert signals == ["wait entry", "signal intake", "signal delivered"], (name, signals)
        assert all(e["signal_name"] == "review" for e in trace if "signal_name" in e)
    else:
        assert not signals, (name, signals)
    if branch == "failed":
        assert any(e.get("event_type") == "StepFailed" and e.get("step_id") == "validate" for e in trace)
    cases.append(dict(name=name, instance=ids.pop(), steps=steps, signals=signals, branch=branch))
counts = Counter(c["branch"] for c in cases)
assert counts == dict(failed=15, hold=6, direct=3, publish=2, decline=2), counts
assert len(set(c["instance"] for c in cases)) == 28
print(json.dumps(dict(cases=cases, counts=counts), indent=2))
