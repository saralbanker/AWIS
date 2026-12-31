# Phase 5 Dossier — Failure, Retry, Timeout & Compensation

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

All 12 experiments passed after fixing 2 isolated test-harness handler bugs documented in `ledger/planning_and_decisions.json`.

| Experiment ID | Pass | Expected | Observed |
|---|---|---|---|
| `P5-FAIL-s0001` | True | status=failed calls=1 (no downstream steps) WorkflowFailed=1 | status=failed calls=1 WorkflowFailed=1 WorkflowCompleted=0 |
| `P5-FAIL-s0002` | True | status=failed calls=2 (no downstream steps) WorkflowFailed=1 | status=failed calls=2 WorkflowFailed=1 WorkflowCompleted=0 |
| `P5-FAIL-s0004` | True | status=failed calls=4 (no downstream steps) WorkflowFailed=1 | status=failed calls=4 WorkflowFailed=1 WorkflowCompleted=0 |
| `P5-RETRY-SUCCESS` | True | step a retries attempts [1,2,3], succeeds on 3, b completes | status=completed a_attempts=[1 2 3] total_calls=4 |
| `P5-RETRY-EXHAUSTION` | True | exactly 3 attempts on a, step b never runs, status=failed | status=failed calls=3 WorkflowFailed=1 |
| `P5-NATIVE-TIMEOUT` | True | step fails with timeout around 50ms; document whether uncooperative goroutine continues past timeout | status=failed settled_in=53.00ms handler_completed_after_wait=1 |
| `P5-CANCEL-DURING-ACTIVE` | True | after step a calls Cancel, steps b and c do NOT execute; status=cancelled | status=cancelled calls=1 events=[WorkflowStarted StepStarted:a StepCompleted:a WorkflowCancelled] |
| `P5-ON-ERROR-ROUTE` | True | risky fails, ok_end skipped, recover runs, status=completed | status=completed executed=[risky recover] |
| `P5-COMPENSATION-REVERSE-ORDER` | True | undo runs [c, b, a], skips uncompleted e, status=compensated | status=compensated undo_order=[c b a] |
| `P5-COMPENSATION-FAILURE` | True | undo runs [c, b], stops on b failure without running a, status=compensation_failed | status=compensation_failed undo_order=[c b] |
| `P5-PARALLEL-BRANCH-FAILURE` | True | arm 2 fails, join never executes, exactly 1 WorkflowFailed | status=failed join_ran=false calls=5 wf_failed=1 |
| `P5-FAILURE-ISOLATION-MIXED-20` | True | 10 failed + 10 completed with 0 cross-instance contamination | completed=10 failed=10 mismatches=0 |
