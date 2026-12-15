package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/signal"
	"github.com/awis/awis/internal/storage"
)

// Run drives the pull loop at Config.TickInterval until ctx is cancelled. A tick
// error is logged and the loop continues (a transient storage error must not kill
// the engine); ctx cancellation returns ctx.Err().
//
// D-18: for Run's lifetime, e's logger is swapped for one wrapped in a
// non-blocking relay (nonblocking_log.go) — this covers every e.log() call
// reachable from Tick (the D-17 per-instance failure log, signalTimeoutScan's
// Warn, logEmit's Info, dispatch/settle, …), not just this function's own
// "tick failed" line: log/slog's built-in handlers hold ONE shared mutex
// around the writer for the duration of each write, so relaying only one
// call site is not sufficient — any OTHER direct call sharing the same
// underlying handler would still block trying to acquire that mutex while a
// different goroutine's write to it is stuck. The original logger is
// restored when Run returns, so Tick() called directly (no Run() active —
// e.g. by tests) logs synchronously, exactly as before D-18.
//
// LA-C2 (PRD FR-RM-04: "`awis stop` gracefully stops the runtime (in-flight steps
// complete; no new steps dispatched)"; docs/CLI_CONTRACT.md §SIGTERM Handling:
// "Context cancel → engine tick completes in-flight step → graceful drain → exit 0"):
// ctx cancellation is a stop request, not an abort. Every tick runs on
// context.WithoutCancel(ctx), so a step already dispatched keeps a live ctx and
// its StepCompleted/StepFailed is appended normally (Blueprint: "In-flight steps
// (already dispatched) run to completion."). ctx.Done() is handed to tick as the
// stop signal, which withholds every NEW dispatch (see tick). The drain is bounded
// only by each in-flight step's own timeout (native: the step's timeout, else the
// runner default, 30s in production) — there is deliberately no separate drain
// deadline. Run returns ctx.Err() once the in-flight tick returns.
func (e *Engine) Run(ctx context.Context) error {
	orig := e.log()
	relay := newNonBlockingHandler(orig.Handler())
	e.loggerPtr.Store(slog.New(relay))
	defer func() {
		e.loggerPtr.Store(orig)
		// relay.close() drains any records still queued in the relay's
		// channel (bounded — see nonBlockingHandlerDrainDeadline) so a
		// normal shutdown does not silently discard queued log lines (D-18
		// gap 1). Anything still undelivered when the deadline is reached is
		// surfaced here, via the now-restored synchronous logger, rather
		// than left uncountable — but undelivered > 0 only happens when the
		// inner handler is itself stalled (GAP 2, documented in
		// nonblocking_log.go), and orig wraps that SAME handler: calling
		// orig.Warn inline here could therefore block on the very stall that
		// produced the residual, which Run()'s return must never do (D-18's
		// ticker/Run-never-freezes property outranks this diagnostic). So
		// the warning is logged from a detached goroutine instead — it may
		// leak in the pathological permanently-stalled case, exactly like
		// the GAP 2 leak already documented for the relay goroutine itself,
		// but it can never delay Run() returning.
		if undelivered := relay.close(); undelivered > 0 {
			go orig.Warn("log relay: queued records undelivered at shutdown drain deadline",
				"dropped_log_lines_at_shutdown", undelivered)
		}
	}()

	ticker := time.NewTicker(e.cfg.TickInterval)
	defer ticker.Stop()
	// LA-C2: the tick runs on work (never cancelled, so in-flight steps settle);
	// ctx.Done() is the stop signal. See the Run doc above.
	work := context.WithoutCancel(ctx)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := e.tick(work, ctx.Done()); err != nil {
				e.log().Error("tick failed", "error", err.Error())
			}
		}
	}
}

// Tick runs one pass of the pull pipeline (Blueprint §8 stage order).
//
// D-17: a single instance's error must not prevent every other instance, or
// the two scan stages below the SCAN_RUNNABLE loop, from running. Each
// instance is processed in isolation — its error is logged immediately
// (instance_id + error, so the failure is diagnosable per instance, which is
// the entire point: this class of failure was previously undiagnosable
// because it silently starved everything after the first failing instance)
// and collected, but does NOT stop the loop. SIGNAL_SCAN and
// SIGNAL_TIMEOUT_SCAN then run unconditionally — even when ListInstances
// itself failed (so this tick saw zero instances) or every instance errored —
// because they are independent stages, not a continuation of SCAN_RUNNABLE.
//
// Tick still returns an error: the individual per-instance errors (each
// already logged) and any ListInstances error are joined with errors.Join and
// returned together, so a caller that wants the full picture (or wants to
// errors.Is/As against a specific cause) still can, while no single error
// aborts processing of anything else this tick. A nil return means every
// instance this tick, and the ListInstances call, succeeded.
func (e *Engine) Tick(ctx context.Context) error {
	return e.tick(ctx, nil)
}

// tick is Tick with a stop signal (LA-C2). A nil stop never fires, so Tick(ctx)
// is exactly the pre-LA-C2 pass. Once stop is closed, the tick dispatches nothing
// new (PRD FR-RM-04: "no new steps dispatched"; docs/CLI_CONTRACT.md §SIGTERM
// Handling: "graceful drain"):
//
//	(a) no SCAN_TRIGGERABLE and no SCAN_RUNNABLE at all;
//	(b) no processInstance for the instances not yet reached (loop break);
//	(c) inside processInstance, no gatherDispatch — no claim, no StepStarted,
//	    no retry re-dispatch;
//	(d) no SIGNAL_SCAN and no SIGNAL_TIMEOUT_SCAN.
//
// Work already dispatched is NOT interrupted: its DISPATCH and SETTLE run on ctx,
// which Run supplies as context.WithoutCancel, so its StepCompleted/StepFailed is
// persisted (Blueprint: "In-flight steps (already dispatched) run to completion.").
// stop is threaded as a parameter and is never stored in engine state.
//
// The check at (c) is a check-then-act window, not a lock: a stop that fires after
// the check but during gatherDispatch can leave items already claimed. Each such
// item holds a durable StepStarted, so it is dispatched and settled like any
// gathered item (LA-C1 F2) and is never stranded.
//
// LA-C4b F-M: tick holds e.tickMu for its whole body, so Run's ticks and a public
// Tick never overlap (single dispatcher, Blueprint §Concurrency Model). The LA-C1
// F1 reset below relies on this: a reset is only safe when no dispatch for the
// instance is live, which holds exactly when ticks are serial.
func (e *Engine) tick(ctx context.Context, stop <-chan struct{}) error {
	e.tickMu.Lock()
	defer e.tickMu.Unlock()

	// LA-C2 (a): a stopped tick does nothing — not even the read-only ListInstances.
	if stopRequested(stop) {
		return nil
	}

	errs := e.recoverCompensationBrackets(ctx)

	// SCAN_TRIGGERABLE (T5/F-2) — trigger.go.
	e.scanTriggerable(ctx)

	// SCAN_RUNNABLE.
	// errored collects the instances whose processInstance failed this tick (LA-C6 R3-M1).
	var errored []core.InstanceID
	instances, err := e.storage.ListInstances(ctx, core.InstanceFilter{Status: core.InstanceStatusRunning})
	if err != nil {
		errs = append(errs, fmt.Errorf("engine: Tick list running instances: %w", err))
	} else {
		for _, inst := range instances {
			// LA-C2 (b): once stop is closed, no further instance is processed.
			if stopRequested(stop) {
				break
			}
			if err := e.processInstance(ctx, inst, stop); err != nil {
				// LA-C1 F1: a failed processInstance may leave a StepStarted that no
				// in-process path settles (L1/L2/L3/L6). Reset this instance's recovery
				// bookkeeping so the next tick re-hydrates it from the EventLog and RC-1
				// settles the step, exactly as a restarted process would (hydrate.go).
				// No dispatch for inst is in flight here: processInstance joins its
				// dispatch goroutines (wg.Wait) before SETTLE, and no other tick runs
				// concurrently because tick holds e.tickMu for its whole body (LA-C4b F-M).
				e.resetInstanceRecovery(inst.InstanceID)
				e.log().Error("process instance failed; skipping for this tick",
					"instance_id", string(inst.InstanceID), "error", err.Error())
				errs = append(errs, fmt.Errorf("engine: Tick process instance %s: %w", inst.InstanceID, err))
				errored = append(errored, inst.InstanceID)
			}
		}
	}

	// LA-C6 R3-M1: completes a committed route (3) whose WorkflowFailed append failed, for the
	// recorded instances and for each instance that errored while not running, BEFORE the signal
	// scans (route_recovery.go). Committed-route completion only: no gather, no claim, no dispatch,
	// no RC-1. LA-C8 R5-2: runs also once stop is closed. It completes only a decision that is
	// already durable, as the settle's inline route (3) does in a stopped tick, so no LA-C2 gate
	// applies to it. Skipping it here left an instance that errored in a stopped tick unrecorded:
	// it stayed `waiting` with no later tick to revisit it.
	errs = append(errs, e.completeRouteRecovery(ctx, errored)...)
	errs = append(errs, e.finishQueuedCancellations(ctx)...)

	// SIGNAL_SCAN — deliver undelivered inbox signals (M07-C2). Runs
	// regardless of any error above (D-17 point 2). LA-C2 (d): skipped once
	// stop is closed; an undelivered signal stays in the inbox for a later scan.
	if !stopRequested(stop) {
		e.signalScan(ctx)
	}

	// SIGNAL_TIMEOUT_SCAN — expire timed-out wait_records (M07-C3r). Runs
	// regardless of any error above (D-17 point 2). LA-C2 (d): skipped once
	// stop is closed, checked separately from SIGNAL_SCAN above.
	if !stopRequested(stop) {
		e.signalTimeoutScan(ctx)
	}

	return errors.Join(errs...)
}

// stopRequested reports whether stop has been closed (LA-C2). A nil stop never
// fires: a receive from a nil channel is never ready, so the default branch runs.
func stopRequested(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

// signalScan is the SIGNAL_SCAN stage: it drives the delivery scan (internal/
// signal) once per tick. A storage that does not support the signal tables
// no-ops the stage (graceful degradation, mirroring cancellationStore /
// triggerStore); a scan error is logged and never returned so a transient
// signal-store fault cannot wedge the tick.
func (e *Engine) signalScan(ctx context.Context) {
	store, ok := e.storage.(signal.Store)
	if !ok {
		return
	}
	sc := signal.NewScanner(store, e, e.now, e.newID, e.cfg.WorkerID, e.log())
	if err := sc.Scan(ctx); err != nil {
		e.log().Warn("signal scan failed", "error", err.Error())
	}
}

// dispatchItem is one claimed step awaiting dispatch within a tick.
type dispatchItem struct {
	step        core.Step
	sc          core.StepContext
	startedAt   time.Time
	assembleErr *core.StepError // set when input assembly failed (template_error)
}

// dispatchResult is the outcome of one step's Runner execution. usage is the
// optional ADJ-8 side-channel value (nil for native runners / cache hits).
type dispatchResult struct {
	out     core.StepResult
	usage   *core.Usage
	stepErr *core.StepError
}

// processInstance runs CLAIM → DISPATCH → SETTLE for one running instance,
// generalized (C2) with retry re-dispatch, failure routing, and the cancellation
// gate. The stages remain those C1 established; the failure branch and the
// activation sources are what C2 broadened.
func (e *Engine) processInstance(ctx context.Context, inst core.WorkflowInstance, stop <-chan struct{}) error {
	dv, err := e.defViewFor(ctx, inst)
	if err != nil {
		return err
	}

	// engine-hardening Step 2a: reconstruct this instance's retry/pending/
	// terminally-failed bookkeeping from the EventLog the first time THIS
	// process touches it (hydrate.go); a no-op after the first tick.
	if err := e.hydrate(ctx, dv, inst); err != nil {
		return err
	}

	// Refresh instance after hydrate in case crash recovery updated status/current_steps.
	cur, found, err := e.getInstance(ctx, inst.InstanceID)
	if err != nil {
		return err
	}
	if !found || isTerminalStatus(cur.Status) || e.compensationRecoveryQueued(inst.InstanceID) {
		return nil
	}
	inst = cur

	// ── Cancellation gate (top of tick) — Finalization B4 step 3 ──────────────
	// If cancellation was requested on a prior tick, NO new step activates and NO
	// retry re-dispatches; retry-waiting steps are terminally failed and the
	// instance finalizes when current_steps drains.
	flagged, err := e.cancellationRequested(ctx, inst.InstanceID)
	if err != nil {
		return err
	}
	if flagged {
		return e.drainCancellation(ctx, dv, inst)
	}

	// ── LA-C2 (c): stop gate before any claim ─────────────────────────────────
	// Once stop is closed nothing is gathered: no claim, no StepStarted, no retry
	// re-dispatch (PRD FR-RM-04). The return is nil, not an error — a withheld
	// dispatch is not a failure and must not reset recovery bookkeeping in tick.
	// No dispatch of THIS call exists yet: DISPATCH and SETTLE of a gathered
	// batch both finish inside one processInstance call (wg.Wait), so nothing is
	// abandoned here. The completion check below is also deferred by this return;
	// it runs on the first tick that is not stopped (see M07-C3r note below).
	if stopRequested(stop) {
		return nil
	}

	// ── Gather dispatch items ─────────────────────────────────────────────────
	// LA-C1 F2: a gather failure does NOT abandon the items gathered before it.
	// Each of those already holds a durable StepStarted (and a won claim), so it is
	// dispatched and settled below; only then is the gather error returned, which
	// makes Tick reset recovery (F1). Without this, a sibling's StepStarted is
	// stranded (L2) and, after restart, RC-1 would fail a step that never ran.
	items, gatherErr := e.gatherDispatch(ctx, dv, inst)
	// semantics-bearing (M07-C3r OUTPUT 0): do NOT early-return when items=0.
	// SIGNAL_SCAN (or SIGNAL_TIMEOUT_SCAN) may have emitted StepCompleted for a
	// signal step in this same tick, leaving the instance with current_steps=[].
	// The completion check at the bottom of processInstance must run regardless of
	// whether this tick dispatched new work; it re-reads the projection, so it
	// safely handles the stall / join-wait case (current_steps≠[] → return nil).

	// ── DISPATCH (concurrent, bounded) ────────────────────────────────────────
	// Only handler execution is concurrent; every result index is written by a
	// single goroutine, and all event emission happens afterward, serially.
	results := make([]dispatchResult, len(items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, e.cfg.MaxParallelSteps)
	for i := range items {
		it := items[i]
		if it.assembleErr != nil {
			results[i] = dispatchResult{stepErr: it.assembleErr}
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, di dispatchItem) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = e.dispatchOne(ctx, inst.InstanceID, di.step, di.sc)
		}(i, it)
	}
	wg.Wait()

	// ── SETTLE (serial, dispatch order) ───────────────────────────────────────
	// LA-C4b F-S (LA-C1 F2: "already-started items are dispatched and settled"):
	// every dispatched item is settled, not only the items before the first
	// failure. A dispatched handler has already run and its StepStarted is durable;
	// abandoning it leaves its outcome unrecorded, and RC-1 (LA-C1 F1) would then
	// record a successful sibling as worker_crash. So a settle error for item i is
	// recorded and the loop CONTINUES with i+1..n; the errors are joined and returned
	// after the loop, so Tick still resets recovery (F1).
	//
	// Terminal stop (LA-C5 N2: the first committed terminal decision wins). Once the
	// workflow has a committed terminal decision, no further item is settled and no
	// event is appended after it. The stop is taken when (a) settleFailure reports
	// terminal. routeTerminalFailure reports terminal=true for every outcome once its
	// StepFailed{retrying:false} is durable (route 3), so a failed WorkflowFailed
	// append, a projection fault or a failed compensation stops the loop WITH its
	// error. Or (b) a settle error occurred and the EventLog holds a committed terminal
	// decision for this item (durableTerminal, LA-C5 N2b): a workflow-terminal event, or
	// the item's own durable route-(3) StepFailed. The second case is an ack-lost append:
	// the StepFailed committed, but its append returned an error, so routeTerminalFailure
	// never reached its own terminal return. No other settle path appends a
	// workflow-terminal event and then reports terminal=false. Items after the stop keep
	// their StepStarted and are not settled in this tick. The next tick's hydrate completes
	// the committed route (LA-C3 completeCommittedRoutes), and the LA-C4a fence covers the
	// post-terminal side.
	var settleErrs []error
	stopped := false
	for i := range items {
		it := items[i]
		r := results[i]
		var (
			terminal bool
			err      error
		)
		if r.stepErr != nil {
			terminal, err = e.settleFailure(ctx, dv, inst, it.step, it.sc.Attempt, *r.stepErr)
			if errors.Is(err, storage.ErrExecutionDecided) {
				terminal, err = false, nil // cancellation owns the workflow decision
			}
		} else {
			err = e.settleSuccess(ctx, inst, it, r)
		}
		if err != nil {
			settleErrs = append(settleErrs, err)
			if !terminal {
				durable, derr := e.durableTerminal(ctx, dv, inst, it.step)
				if derr != nil {
					settleErrs = append(settleErrs, derr)
				}
				// An unreadable EventLog cannot prove the workflow is still running:
				// stop rather than append after a possible terminal event.
				terminal = durable || derr != nil
			}
		}
		if terminal {
			stopped = true
			break
		}
	}
	if len(settleErrs) > 0 {
		// LA-C1 F2: a gather error is still surfaced so that Tick resets recovery (F1).
		return errors.Join(append([]error{gatherErr}, settleErrs...)...)
	}
	if stopped {
		// Workflow reached a terminal state; stop settling. LA-C1 F2: a gather
		// error is still surfaced so that Tick resets recovery (F1).
		return gatherErr
	}
	// LA-C1 F2: every gathered item is now dispatched and settled; surface the
	// gather failure so Tick resets recovery (F1). Returning here skips the
	// post-settle gates, which the next tick's top-of-tick gates re-evaluate.
	if gatherErr != nil {
		return gatherErr
	}

	// ── Cancellation gate (post-settle) — Finalization B4 steps 2/3 ───────────
	// A handler may have requested cancellation DURING dispatch (the B4 fixture
	// cancels from inside Execute). Re-read the flag: if set, no next step
	// activates and the instance finalizes once current_steps drains.
	flagged2, err := e.cancellationRequested(ctx, inst.InstanceID)
	if err != nil {
		return err
	}
	if flagged2 {
		cur, found, err := e.getInstance(ctx, inst.InstanceID)
		if err != nil {
			return err
		}
		if found {
			return e.drainCancellation(ctx, dv, cur)
		}
		return nil
	}

	// ── Completion check ──────────────────────────────────────────────────────
	// A workflow completes when a FinalStep has completed, no steps are running,
	// and no further steps are activatable — including failure-driven pending
	// activations (EDR-011 §2/§8).
	inst2, found, err := e.getInstance(ctx, inst.InstanceID)
	if err != nil {
		return err
	}
	if !found || len(e.activatableFor(dv, inst2)) != 0 {
		return nil
	}
	if len(inst2.CurrentSteps) != 0 {
		return e.parkSignalOnlyInstance(ctx, dv, inst2)
	}
	finals := completedFinalOutputs(dv, inst2)
	if len(finals) == 0 {
		// SEC-08: no step is running, none is activatable, and no final step has
		// completed — every path the instance actually took has terminated
		// without ever reaching final_steps (e.g. an unconditional branch led to
		// a step with no outgoing transition, while the sibling branch that DID
		// reach a final step never fired). activatableFor is a stateless
		// function of persisted completed-step state (EDR-011 §1), so this is a
		// permanent fixed point, not a transient join-wait: a step awaiting a
		// signal keeps the instance in status "waiting" (excluded from this
		// running-instance scan), and a step with a pending retry stays in
		// CurrentSteps (project() only removes it on a non-retrying StepFailed),
		// so neither can reach this branch. Route to WorkflowFailed instead of
		// leaving the instance wedged in "running" forever.
		return e.emitWorkflowFailed(ctx, inst2, "", core.StepError{
			Code:    "stalled",
			Message: "workflow reached a dead end: no final step was completed and no further step is activatable",
		})
	}
	return e.emitWorkflowCompleted(ctx, inst2, finals)
}

// gatherDispatch builds this tick's dispatch items from two sources: newly
// activatable steps (join gate + failure-driven pending set), which CLAIM and
// emit StepStarted{attempt:1}; and due retries (steps already in current_steps
// under an existing claim), which re-emit StepStarted{attempt:n} WITHOUT
// re-claiming (retries do not re-claim, EDR-011 §3). Both are bounded by
// MaxParallelSteps; the sources are disjoint (retries are running, activatable
// excludes running).
//
// LA-C1 F2: on a failure for item k (claim, StepStarted emission, enterWait, or a
// retry's StepStarted emission) gathering stops — no item after k is considered —
// and the items gathered before k are returned TOGETHER WITH the error. Each of
// them already holds a durable StepStarted, so processInstance must still dispatch
// and settle them; it then surfaces the error.
func (e *Engine) gatherDispatch(ctx context.Context, dv *defView, inst core.WorkflowInstance) ([]dispatchItem, error) {
	items := make([]dispatchItem, 0, e.cfg.MaxParallelSteps)

	// (1) Newly activatable — CLAIM + StepStarted{attempt:1}.
	for _, stepID := range e.activatableFor(dv, inst) {
		if len(items) >= e.cfg.MaxParallelSteps {
			break
		}
		won, err := e.claim(ctx, inst.InstanceID, stepID)
		if err != nil {
			return items, err // LA-C1 F2: items gathered so far are still dispatched.
		}
		if !won {
			e.noteClaimLost(inst.InstanceID, stepID)
			continue
		}
		e.clearClaimLostStreak(inst.InstanceID, stepID)
		step := dv.steps[stepID]
		sc, aerr := e.assembleContext(inst, step, 1)
		if aerr != nil {
			items = append(items, dispatchItem{step: step, assembleErr: aerr})
			continue
		}
		startedAt, err := e.emitStepStarted(ctx, inst, stepID, sc.Attempt, sc.Inputs)
		if err != nil {
			// The claim above committed in ClaimStep's own transaction
			// (sqlite.go); if this emission fails, the claim must not be left
			// orphaned — activatableFor never consults step_claims, so the
			// step would stay activatable forever while the claim could never
			// be won again (PK conflict), wedging the instance permanently
			// (D-6). Best-effort compensating release: if it also fails, log
			// clearly and still return the ORIGINAL emission error (never mask
			// it with a release failure).
			if rs, ok := e.storage.(claimReleaseStore); ok {
				if rerr := rs.ReleaseStepClaim(ctx, inst.InstanceID, stepID); rerr != nil {
					e.log().Error("failed to release orphaned step claim after StepStarted emission failure",
						"instance_id", string(inst.InstanceID), "step_id", stepID,
						"emit_error", err.Error(), "release_error", rerr.Error())
				}
			}
			return items, err // LA-C1 F2: items gathered so far are still dispatched.
		}
		e.clearPending(inst.InstanceID, stepID)

		// WAIT-step entry: a signal step activates through the existing step-entry
		// path (StepStarted above) but does NOT dispatch to a runner. It parks the
		// instance in `waiting` and records a wait_record; SIGNAL_SCAN resumes it
		// atomically (Finalization B3) when the awaited signal arrives.
		if step.Type == core.StepTypeSignal {
			if err := e.enterWait(ctx, inst, step); err != nil {
				return items, err // LA-C1 F2: items gathered so far are still dispatched.
			}
			continue
		}

		e.log().Info("dispatch", "instance_id", string(inst.InstanceID), "step_id", stepID)
		items = append(items, dispatchItem{step: step, sc: sc, startedAt: startedAt})
	}

	// (2) Due retries — re-dispatch WITHOUT re-claiming (EDR-011 §3).
	for _, stepID := range e.dueRetries(inst.InstanceID, inst.CurrentSteps) {
		if len(items) >= e.cfg.MaxParallelSteps {
			break
		}
		attempt := e.retryAttempt(inst.InstanceID, stepID)
		step := dv.steps[stepID]
		sc, aerr := e.assembleContext(inst, step, attempt)
		if aerr != nil {
			items = append(items, dispatchItem{step: step, assembleErr: aerr})
			continue
		}
		startedAt, err := e.emitStepStarted(ctx, inst, stepID, sc.Attempt, sc.Inputs)
		if err != nil {
			return items, err // LA-C1 F2: items gathered so far are still dispatched.
		}
		e.log().Info("dispatch retry", "instance_id", string(inst.InstanceID), "step_id", stepID, "attempt", attempt)
		items = append(items, dispatchItem{step: step, sc: sc, startedAt: startedAt})
	}

	return items, nil
}

// settleSuccess emits StepCompleted for a successful dispatch and clears any
// retry bookkeeping. Intelligence-type steps with a live usage side-channel
// carry the ADJ-8 {adapter, model, tokens_used} triple; every other step uses
// the plain four-field payload (usage keys absent).
func (e *Engine) settleSuccess(ctx context.Context, inst core.WorkflowInstance, it dispatchItem, r dispatchResult) error {
	e.clearRetry(inst.InstanceID, it.step.ID)
	if it.step.Type == core.StepTypeIntelligence && r.usage != nil {
		if err := e.emitStepCompletedUsage(ctx, inst, it.step.ID, it.sc.Attempt, r.out.Outputs, it.startedAt, *r.usage); err != nil {
			return err
		}
	} else {
		if err := e.emitStepCompleted(ctx, inst, it.step.ID, it.sc.Attempt, r.out.Outputs, it.startedAt); err != nil {
			return err
		}
	}
	e.log().Info("settle", "instance_id", string(inst.InstanceID), "step_id", it.step.ID, "outcome", "completed")
	return nil
}

// durableTerminal reports whether iid's EventLog holds a committed terminal decision
// for the item whose settle returned an error (step). It is consulted only on a
// NON-terminal settle error (LA-C4b F-S), and a read or decode error is returned so
// the caller stops (conservative). Two durable facts count:
//
//   - a workflow-terminal event (WorkflowCompleted, WorkflowFailed or WorkflowCancelled).
//     The log is read, not the projection: emit appends before it projects, so a
//     projection failure leaves the terminal event durable while the instance still
//     reads as running.
//   - the item's own route-(3) StepFailed{retrying:false}, committed by an append
//     whose error was returned (LA-C5 N2b; see committedRouteThree).
//
// inst is the instance value processInstance passed to settleFailure for this item
// (LA-C6 R3-H1): committedRouteThree classifies the route on that same value.
func (e *Engine) durableTerminal(ctx context.Context, dv *defView, inst core.WorkflowInstance, step core.Step) (bool, error) {
	iid := inst.InstanceID
	evs, err := e.storage.ReadEvents(ctx, iid, 0)
	if err != nil {
		return false, fmt.Errorf("engine: settle terminal check %s: %w", iid, err)
	}
	for _, ev := range evs {
		switch ev.EventType {
		case core.EventTypeWorkflowCompleted, core.EventTypeWorkflowFailed, core.EventTypeWorkflowCancelled:
			return true, nil
		}
	}
	committed, err := committedRouteThree(dv, inst, step, evs)
	if err != nil {
		return false, fmt.Errorf("engine: settle terminal check %s: %w", iid, err)
	}
	return committed, nil
}

// committedRouteThree reports whether step's own route-(3) terminal decision is durable
// in evs (LA-C5 N2b, the ack-lost case of LA-C3 completeCommittedRoutes). The decision is
// a StepFailed{retrying:false} for step appended after the step's latest StepStarted
// (this tick's attempt; a step with no StepStarted counts from the start of the log,
// which is the template_error item that never emitted one). Codes "cancelled" and
// "signal_timeout" carry no routing decision (LA-C3 guards (b) and (c)). A payload that
// cannot be decoded is an error.
//
// LA-C6 R3-H1: the route is classified with the SAME computation routeTerminalFailure
// performs for this item, on the SAME inst that processInstance passed to settleFailure:
// route (3) iff step.Fallback == "" and firingOnError(dv, step.ID, buildEnv(inst)) is
// empty. An on_error condition is evaluated against the settle-time environment, so a
// conditional edge whose condition is false is route (3) here, while the static rule of
// The live path has the original snapshot. Recovery reconstructs that snapshot
// from the event log (EDR-012).
//
// Route (1) and route (2) decisions return false, so their siblings keep settling
// (LA-C4b behaviour, unchanged).
func committedRouteThree(dv *defView, inst core.WorkflowInstance, step core.Step, evs []core.ExecutionEvent) (bool, error) {
	if step.Fallback != "" || len(firingOnError(dv, step.ID, buildEnv(inst))) != 0 {
		return false, nil
	}
	startedSeq := 0
	for _, ev := range evs {
		if ev.EventType == core.EventTypeStepStarted && ev.StepID == step.ID && ev.SequenceNum > startedSeq {
			startedSeq = ev.SequenceNum
		}
	}
	for _, ev := range evs {
		if ev.EventType != core.EventTypeStepFailed || ev.StepID != step.ID || ev.SequenceNum <= startedSeq {
			continue
		}
		var p stepFailedPayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return false, fmt.Errorf("decode StepFailed %s/%s seq=%d: %w", ev.InstanceID, step.ID, ev.SequenceNum, err)
		}
		if p.Retrying || p.Error.Code == "cancelled" || p.Error.Code == "signal_timeout" {
			continue
		}
		return true, nil
	}
	return false, nil
}

// claim wraps ClaimStep and keeps the engine's tracked version in lock-step with
// the claim's in-tx version bump (EDR-006).
func (e *Engine) claim(ctx context.Context, iid core.InstanceID, stepID string) (bool, error) {
	won, err := e.storage.ClaimStep(ctx, iid, stepID, e.cfg.WorkerID)
	if err != nil {
		return false, fmt.Errorf("engine: claim %s/%s: %w", iid, stepID, err)
	}
	if won {
		e.bumpVersion(iid)
	}
	return won, nil
}

// claimLostWedgeThreshold is the number of CONSECUTIVE lost-claim ticks for
// the same (instance, step) after which a lost claim stops being routine
// contention and starts being surfaced as the D-6 wedge signature (a claim
// that can never be won again because it was orphaned by a failed StepStarted
// emission with no compensating release — the case Part 1 of this fix now
// handles going forward, but a lease-bounded or pre-fix orphan can still
// exhibit this pattern). Three consecutive ticks (well under a second at the
// default 100ms tick interval) is enough to rule out a one-tick race with
// another dispatch while still surfacing genuinely stuck claims quickly.
const claimLostWedgeThreshold = 3

// noteClaimLost records one more consecutive claim-loss for (iid, stepID) and
// logs it. Below the wedge threshold this is routine, low-severity noise
// (Info); at the threshold, and every claimLostWedgeThreshold losses
// thereafter (so the signal is NOT re-logged every single tick once a wedge
// is suspected — non-noisy per D-6), it is logged at Error as the wedge
// signature so it cannot silently persist unnoticed the way the original
// defect did for a month.
func (e *Engine) noteClaimLost(iid core.InstanceID, stepID string) {
	key := retryKey{iid: iid, step: stepID}
	e.mu.Lock()
	e.claimLostStreak[key]++
	streak := e.claimLostStreak[key]
	e.mu.Unlock()

	if streak >= claimLostWedgeThreshold && streak%claimLostWedgeThreshold == 0 {
		e.log().Error("step claim lost on repeated consecutive ticks; instance may be permanently wedged (D-6 orphan-claim signature)",
			"instance_id", string(iid), "step_id", stepID, "consecutive_losses", streak)
		return
	}
	e.log().Info("claim lost", "instance_id", string(iid), "step_id", stepID)
}

// clearClaimLostStreak resets the consecutive-loss counter for (iid, stepID)
// once a claim is won again, so a later unrelated bout of contention starts
// counting from zero rather than inheriting a stale streak.
func (e *Engine) clearClaimLostStreak(iid core.InstanceID, stepID string) {
	key := retryKey{iid: iid, step: stepID}
	e.mu.Lock()
	delete(e.claimLostStreak, key)
	e.mu.Unlock()
}

// dispatchOne runs one step through the idempotency cache and its Runner. It is
// called from a dispatch goroutine; it performs no event emission and no engine
// state-map mutation (only storage cache reads/writes, which are concurrency-safe).
func (e *Engine) dispatchOne(ctx context.Context, iid core.InstanceID, step core.Step, sc core.StepContext) dispatchResult {
	// Idempotency key = instance_id/step_id/attempt (Blueprint §20; attempt=1 at C1).
	key := resultCacheKey(iid, step.ID, sc.Attempt)
	if cached, ok, err := e.storage.GetCachedResult(ctx, key); err != nil {
		e.log().Warn("cache read failed; treating as miss",
			"instance_id", string(iid), "step_id", step.ID, "error", err.Error())
	} else if ok {
		return dispatchResult{out: cached, usage: e.cachedUsage(ctx, step, key)}
	}

	runner, ok := e.runners[step.Type]
	if !ok {
		// Unregistered StepType (signal=M07, subprocess=M11, plugin=M12 register
		// later; EDR-011 §5). Retry/fallback routing runs in front of this at settle.
		return dispatchResult{stepErr: &core.StepError{
			Code:    "runner_unavailable",
			Message: fmt.Sprintf("no runner registered for step type %q", step.Type),
		}}
	}

	// Prefer the ADJ-8 usage side-channel when the runner reports it. The
	// invocation is wrapped by runInvoke's panic backstop (engine-hardening
	// Step 2c): dispatchOne runs on a dispatch goroutine (processInstance's
	// DISPATCH stage, tick.go) with no recover above it in the call stack, so
	// an unrecovered Runner panic here would crash the whole process.
	out, usage, serr := e.runInvoke(ctx, runner, sc, step)
	if serr != nil {
		return dispatchResult{stepErr: serr}
	}
	if step.Type == core.StepTypeIntelligence && usage != nil {
		e.cacheUsage(ctx, key, *usage)
	}
	if err := e.storage.CacheResult(ctx, key, out, idempotencyTTL); err != nil {
		e.log().Warn("cache write failed",
			"instance_id", string(iid), "step_id", step.ID, "error", err.Error())
	}
	return dispatchResult{out: out, usage: usage}
}

// maxRunnerPanicStackBytes bounds the stack trace recorded in StepError.Details
// on a runner panic. StepError is carried inside the StepFailed payload, which
// is appended to the APPEND-ONLY EventLog and can never be rewritten (TDS-01
// §1); an unbounded goroutine stack would be persisted forever. Mirrors
// internal/runner/native's maxPanicStackBytes bound (native.go) — same
// technique, kept local so engine does not import a specific runner package.
const maxRunnerPanicStackBytes = 4096

// runInvoke calls runner.Run / RunWithUsage with a panic backstop: a panic
// inside the Runner is recovered and converted into a StepError{code:
// "runner_panic"} instead of propagating past dispatchOne's goroutine and
// crashing the process. internal/runner/native already recovers HANDLER
// panics into StepError{code:"handler_panic"} (Blueprint B-3) — that is a
// runner catching its own dispatched handler; this is the backstop for the
// runner itself (or any OTHER runner kind — intelligence, subprocess, plugin,
// or a future custom Runner) misbehaving, so the distinct code is kept so a
// caller can tell the two apart.
func (e *Engine) runInvoke(ctx context.Context, runner Runner, sc core.StepContext, step core.Step) (out core.StepResult, usage *core.Usage, serr *core.StepError) {
	defer func() {
		if r := recover(); r != nil {
			stack := debug.Stack()
			if len(stack) > maxRunnerPanicStackBytes {
				stack = append(stack[:maxRunnerPanicStackBytes:maxRunnerPanicStackBytes],
					[]byte("\n... stack truncated ...")...)
			}
			out = core.StepResult{}
			usage = nil
			serr = &core.StepError{
				Code:    "runner_panic",
				Message: fmt.Sprintf("step %q runner panicked: %v", step.ID, r),
				Details: map[string]any{"stack": string(stack)},
			}
		}
	}()
	if ur, ok := runner.(UsageRunner); ok {
		out, usage, serr = ur.RunWithUsage(ctx, sc, step)
		return out, usage, serr
	}
	out, serr = runner.Run(ctx, sc, step)
	return out, nil, serr
}
