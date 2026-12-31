# Real-World Application Acceptance Handoff (Stage 4 Preparation)

This handoff translates Stage 2 (authoring/planning) and Stage 3 (capacity/stress/reliability) evidence into concrete acceptance criteria for **Stage 4: Real-World Application Acceptance** on AWIS v1.0.0 (feature freeze preserved).

## 1. Operational Envelope & Deployment Prerequisites

Deploy AWIS v1.0.0 in Stage 4 **strictly inside its proven operating envelope**:
- **Single execution worker per SQLite database** (mandatory — enforce via service manager stop-before-start or external `flock`; never run overlapping processes against the same `.db`).
- **DB file permissions `0600`** on persistent local storage (NVMe/SSD; avoid network filesystems like NFS for SQLite WAL).
- **Log rotation / sink redirection** (default stderr JSON logs ~3.27 KB/instance).
- **Bounded history expectation:** Target `< 10,000` retained instances per SQLite DB (`< 55 MB`) during acceptance; monitor RSS and tick latency if retained volume grows beyond 10k.
- **Handler contract:** Every native adapter MUST honor `ctx.Done()` promptly (non-preemptive Go timeouts) and use application-owned **idempotency keys / reconciliation** for external side effects (AWIS EventLog does NOT guarantee exactly-once external effects).
- **No orphan signal spam:** Validate/authorize signal senders and instance status before invoking `Signal()` to avoid populating `signal_inbox` with undelivered rows for terminal instances.

## 2. Recommended Characteristics of the Stage 4 Application

Choose a **real, founder-usable application** (do NOT build it during Stage 3; founder retains scope authority) that naturally exercises:
1. **Authored workflow(s) within `≤ 16` steps, `≤ 32` transitions, `≤ 4` pure linear parallel arms, acyclic DAG.**
2. **Real business logic** behind the generated Go adapter contracts (beyond simulated fixtures — exact decimal/currency math, validation, real domain rules).
3. **Persistent business data** in the application's own storage (distinct from AWIS's internal SQLite event log).
4. **Human-in-the-loop signal wait** with a real UI/API interaction (approve/reject/timeout path, plus restart-while-waiting).
5. **At least one failure/retry/`on_error` path** and (where linear) **compensation/rollback** with real external/business-state reconciliation.
6. **Version coexistence check** (upgrade workflow definition from `1.0.0` to `1.1.0` while an instance of `1.0.0` is waiting).

## 3. Acceptance Criteria for Stage 4

### Functional
- [ ] All workflows generated from declarative specs (no handwritten AWIS orchestration boilerplate).
- [ ] Real user actions trigger admission (`Submit`), signal delivery (`Signal`), cancellation (`Cancel`), and inspection of status/trace.
- [ ] Parallel steps (if used) stay fast and non-blocking; no long-running blocking calls inside a single host that shares latency-sensitive flows.
- [ ] Business data remains consistent with AWIS terminal states (`completed`, `failed`, `cancelled`, `compensated`).

### Failure & Recovery
- [ ] Transient external error retries and converges without duplicate business side effects (application idempotency key verified).
- [ ] Unrecoverable error triggers expected `on_error` route or reverse compensation order.
- [ ] Restart (`SIGTERM` and `SIGKILL`) while waiting on a human approval preserves wait state, resumes on signal delivery, and passes `PRAGMA integrity_check`.
- [ ] Crash during active step settles as `worker_crash` (no silent duplicate execution); human operator can inspect and reconcile.
- [ ] Crash with unknown compensation outcome refuses automatic replay (`recovery_stopped`) and alerts operator.
- [ ] Zero overlapping workers on the same DB verified during restart/redeploy.

### Human Acceptance
- [ ] Founder executes realistic end-to-end user scenarios without developer intervention and signs off on UX, auditability, error clarity, and operational runbook.
