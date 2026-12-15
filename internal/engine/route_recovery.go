package engine

// LA-C6 R3-M1 (PR #4 review round 3): a committed route (3) decision whose WorkflowFailed append
// failed leaves its instance `waiting` while a parked sibling still waits on a signal or a timer.
// The no-fault run never delivers or times out that sibling: after WorkflowFailed the instance is
// terminal, and B3 rejects a delivery to a non-waiting instance. Without the mechanism below,
// SIGNAL_SCAN and SIGNAL_TIMEOUT_SCAN resume the sibling, and the faulted run diverges (its
// compensation includes the sibling's undo, and the workflow may complete through it). Three parts:
//
//	(1) committedRouteAwaitingTerminal reads the EventLog for a committed route (3) decision that
//	    has no workflow-terminal event after it (LA-C3's static rule, with its guards);
//	(2) the gate (routeRecoveryGate) refuses a signal delivery (Engine.Resolve) and a timeout
//	    (signalTimeoutScan) while such a decision awaits its terminal event, and records the
//	    instance in e.routeRecovery;
//	(3) completeRouteRecovery (tick, before SIGNAL_SCAN) completes the committed route for the
//	    recorded instances and for every instance whose processInstance failed while it was not
//	    running. It completes a committed route or reconciles a missing start
//	    projection. It never gathers or dispatches steps.
//
// Scope: LA-C6 R3-M1: completes an already-committed route (3); not the LA-D1 recovery stage
// (design pending founder approval). A condition-dependent route (settle-time route (3) through an
// on_error edge, LA-C6 R3-H1) is outside this rule: the EventLog cannot reproduce its route
// (LA-D2 / EDR-012, pending).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/awis/awis/internal/core"
)

// logFailedCandidates derives the terminally failed steps of evs with hydrate's own rules
// (hydrate.go: relevant, last and fallbackAfter): a step is a candidate when its latest relevant
// event (StepStarted, StepCompleted or StepFailed) is a StepFailed{retrying:false}. The result is
// in commit order. A payload that cannot be decoded is an error, as hydrate treats it.
func logFailedCandidates(evs []core.ExecutionEvent) ([]committedFailure, error) {
	type latestFail struct {
		seq      int
		err      core.StepError
		retrying bool
	}
	relevant := make(map[string]core.EventType)
	last := make(map[string]latestFail)
	fallbackAfter := make(map[string]bool)
	for _, ev := range evs {
		switch ev.EventType {
		case core.EventTypeStepStarted, core.EventTypeStepCompleted:
			if ev.StepID == "" {
				continue
			}
			relevant[ev.StepID] = ev.EventType
			delete(last, ev.StepID)
		case core.EventTypeStepFailed:
			if ev.StepID == "" {
				continue
			}
			var p stepFailedPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				return nil, fmt.Errorf("engine: route recovery decode StepFailed %s/%s seq=%d: %w", ev.InstanceID, ev.StepID, ev.SequenceNum, err)
			}
			relevant[ev.StepID] = ev.EventType
			last[ev.StepID] = latestFail{seq: ev.SequenceNum, err: p.Error, retrying: p.Retrying}
			delete(fallbackAfter, ev.StepID)
		case core.EventTypeStepFallbackActivated:
			var p stepFallbackActivatedPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				return nil, fmt.Errorf("engine: route recovery decode StepFallbackActivated %s seq=%d: %w", ev.InstanceID, ev.SequenceNum, err)
			}
			if p.StepID != "" {
				fallbackAfter[p.StepID] = true
			}
		}
	}
	var out []committedFailure
	for stepID, et := range relevant {
		if et != core.EventTypeStepFailed {
			continue
		}
		lf := last[stepID]
		if lf.retrying {
			continue
		}
		out = append(out, committedFailure{stepID: stepID, seq: lf.seq, err: lf.err, fallbackDone: fallbackAfter[stepID]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out, nil
}

// hasWorkflowTerminal reports whether evs holds a workflow-terminal event (WorkflowCompleted,
// WorkflowFailed or WorkflowCancelled). When afterSeq is >= 0 only events with a greater
// sequence_num count. Nothing may be appended after such an event (LA-C4a F-T, hydrate.go).
func hasWorkflowTerminal(evs []core.ExecutionEvent, afterSeq int) bool {
	for _, ev := range evs {
		if ev.SequenceNum <= afterSeq {
			continue
		}
		switch ev.EventType {
		case core.EventTypeWorkflowCompleted, core.EventTypeWorkflowFailed, core.EventTypeWorkflowCancelled:
			return true
		}
	}
	return false
}

// routeThreeAwaiting finds the first committed failure whose reconstructed
// route ends the workflow, unless a later terminal event already settled it.
func routeThreeAwaiting(dv *defView, evs []core.ExecutionEvent) (string, bool, error) {
	if hasWorkflowTerminal(evs, -1) {
		return "", false, nil
	}
	cands, err := logFailedCandidates(evs)
	if err != nil {
		return "", false, err
	}
	routes, err := recoverFailureRoutes(dv, evs, cands)
	if err != nil {
		return "", false, err
	}
	for _, route := range routes {
		if route.fallback == "" && len(route.onError) == 0 {
			return route.failure.stepID, true, nil
		}
	}
	return "", false, nil
}

// committedRouteAwaitingTerminal reports whether iid holds a committed route (3) decision with no
// workflow-terminal event after it (LA-C6 R3-M1), and returns that step's id when it does. A
// cancellation request is guard (a) of LA-C3: the B4 cancellation gate owns that instance, so
// nothing is reported for the route rule. LA-C7 HIGH-1/2: a durable workflow-terminal event whose
// projection is behind is also awaiting (step id ""), whatever the cancellation flag says
// (projectionBehindTerminal). A read or decode error is returned; the caller refuses the action it guards.
func (e *Engine) committedRouteAwaitingTerminal(ctx context.Context, iid core.InstanceID) (string, bool, error) {
	cur, found, err := e.getInstance(ctx, iid)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, nil
	}
	dv, err := e.defViewFor(ctx, cur)
	if err != nil {
		return "", false, err
	}
	evs, err := e.storage.ReadEvents(ctx, iid, 0)
	if err != nil {
		return "", false, fmt.Errorf("engine: committed route check %s: %w", iid, err)
	}
	if projectionBehindTerminal(cur, evs) {
		return "", true, nil
	}
	flagged, err := e.cancellationRequested(ctx, iid)
	if err != nil {
		return "", false, err
	}
	if flagged {
		return "", false, nil
	}
	if cur.Status == core.InstanceStatusWaiting && missingProjectedStart(cur, evs) {
		// A stale start may still settle the workflow. Keep the sibling wait
		// parked until recovery establishes whether it can proceed.
		return "", true, nil
	}
	return routeThreeAwaiting(dv, evs)
}

// projectionBehindTerminal reports whether iid's projection is behind a durable workflow-terminal
// event that the terminal fence (applyTerminalFence) will apply (LA-C7 HIGH-1/2): the projection
// reads non-terminal, the log holds a workflow-terminal event (hasWorkflowTerminal), and the log's
// last terminal-class event is not WorkflowCompensating (LA-D1: an open compensation bracket is
// left alone, so it does not await). emit appends before it projects, so an ack-lost append (an
// error returned for a durable event) leaves exactly this state.
func projectionBehindTerminal(cur core.WorkflowInstance, evs []core.ExecutionEvent) bool {
	if isTerminalStatus(cur.Status) || !hasWorkflowTerminal(evs, -1) {
		return false
	}
	last, _ := terminalFenceState(evs)
	return last != nil && last.EventType != core.EventTypeWorkflowCompensating
}

// completeAwaitingRoutes completes the committed route(s) of a non-terminal instance by the
// LA-C3 rule (completeCommittedRoutes). It also recovers a missing start projection
// when a waiting sibling kept the workflow out of the runnable scan.
// LA-C7 HIGH-1/2: a log that already holds a workflow-terminal event is re-projected by the terminal
// fence (applyTerminalFence, the body hydrate runs) before any committed route is completed or gated.
func (e *Engine) completeAwaitingRoutes(ctx context.Context, iid core.InstanceID) error {
	cur, found, err := e.getInstance(ctx, iid)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	evs, err := e.storage.ReadEvents(ctx, iid, 0)
	if err != nil {
		return fmt.Errorf("engine: route recovery read events %s: %w", iid, err)
	}
	if hasWorkflowTerminal(evs, -1) {
		return e.applyLoggedTerminal(ctx, cur, evs)
	}
	cands, err := logFailedCandidates(evs)
	if err != nil {
		return err
	}
	if cur.Status == core.InstanceStatusWaiting && missingProjectedStart(cur, evs) {
		flagged, err := e.cancellationRequested(ctx, iid)
		if err != nil || flagged {
			return err // the waiting cancellation stage owns a flagged instance
		}
		dv, err := e.defViewFor(ctx, cur)
		if err != nil {
			return err
		}
		e.resetInstanceRecovery(iid)
		return e.hydrate(ctx, dv, cur)
	}
	if len(cands) == 0 {
		return nil
	}
	dv, err := e.defViewFor(ctx, cur)
	if err != nil {
		return err
	}
	flagged, err := e.cancellationRequested(ctx, iid)
	if err != nil {
		return err
	}
	routes, err := recoverFailureRoutes(dv, evs, cands)
	if err != nil {
		return err
	}
	if err := e.completeCommittedRoutes(ctx, dv, cur, routes, false, flagged); err != nil {
		// LA-C7 HIGH-1/2: the route's own WorkflowFailed may be durable with its error (an ack-lost
		// append; emit.go appends before it projects). Re-project it now rather than on a later tick:
		// the record that would bring it back is in memory, and a restart would lose it. The route's
		// error is returned, joined with any error of the fence.
		if ferr := e.fenceLoggedTerminal(ctx, iid); ferr != nil {
			return errors.Join(err, ferr)
		}
		return err
	}
	return nil
}

func missingProjectedStart(inst core.WorkflowInstance, events []core.ExecutionEvent) bool {
	settled := make(map[string]bool)
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		switch ev.EventType {
		case core.EventTypeStepCompleted, core.EventTypeStepFailed:
			settled[ev.StepID] = true
		case core.EventTypeStepStarted:
			if !settled[ev.StepID] && !slices.Contains(inst.CurrentSteps, ev.StepID) {
				return true
			}
		}
	}
	return false
}

// applyLoggedTerminal applies the terminal fence (applyTerminalFence) to cur from its log evs when
// the log holds a workflow-terminal event (LA-C7 HIGH-1/2). It is a no-op otherwise.
func (e *Engine) applyLoggedTerminal(ctx context.Context, cur core.WorkflowInstance, evs []core.ExecutionEvent) error {
	if !hasWorkflowTerminal(evs, -1) {
		return nil
	}
	dv, err := e.defViewFor(ctx, cur)
	if err != nil {
		return err
	}
	_, err = e.applyTerminalFence(ctx, dv, cur, evs)
	return err
}

// fenceLoggedTerminal reads iid afresh and applies applyLoggedTerminal to it (LA-C7 HIGH-1/2).
// A failed read is returned; an absent instance is a no-op.
func (e *Engine) fenceLoggedTerminal(ctx context.Context, iid core.InstanceID) error {
	cur, found, err := e.getInstance(ctx, iid)
	if err != nil || !found {
		return err
	}
	evs, err := e.storage.ReadEvents(ctx, iid, 0)
	if err != nil {
		return fmt.Errorf("engine: route recovery read events %s: %w", iid, err)
	}
	return e.applyLoggedTerminal(ctx, cur, evs)
}

// routeRecoveryGate reports whether a signal delivery or a timeout for iid must NOT proceed in this
// tick because a committed route (3) awaits its terminal event, or a durable terminal event's
// projection is behind (LA-C6 R3-M1; LA-C7 HIGH-1/2). site names the caller
// for the log. A refusal on a decision is recorded in e.routeRecovery so completeRouteRecovery
// finishes it. A read error refuses WITHOUT recording: the next tick's scan retries the check, and
// the signal stays undelivered in the inbox (internal/signal Waits.Resolve: ok=false leaves the
// signal for a later scan).
func (e *Engine) routeRecoveryGate(ctx context.Context, iid core.InstanceID, site string) bool {
	stepID, awaiting, err := e.committedRouteAwaitingTerminal(ctx, iid)
	if err != nil {
		e.log().Error("LA-C6 route gate: committed-route check failed; not proceeding this tick",
			"site", site, "instance_id", string(iid), "error", err.Error())
		return true
	}
	if !awaiting {
		return false
	}
	e.setRouteRecovery(iid, true)
	e.log().Info("durable history awaits route recovery; leaving the wait parked",
		"site", site, "instance_id", string(iid), "step_id", stepID)
	return true
}

// setRouteRecovery adds (on) or removes iid from the engine's routeRecovery set under e.mu.
func (e *Engine) setRouteRecovery(iid core.InstanceID, on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if on {
		e.routeRecovery[iid] = true
		return
	}
	delete(e.routeRecovery, iid)
}

// routeRecoverySnapshot returns the recorded instances in a deterministic (sorted) order.
func (e *Engine) routeRecoverySnapshot() []core.InstanceID {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]core.InstanceID, 0, len(e.routeRecovery))
	for iid := range e.routeRecovery {
		out = append(out, iid)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// completeRouteRecovery is the LA-C6 R3-M1 tick stage. It runs after SCAN_RUNNABLE and before
// SIGNAL_SCAN, and also when a stop is requested (LA-C8 R5-2: it completes only an already durable
// decision, so it never gathers, claims or dispatches). Its candidates are the instances recorded in
// e.routeRecovery and each instance in errored (processInstance failed in this tick) whose status,
// read afresh, is not running: processInstance may have parked the instance in `waiting` (enterWait)
// before it failed. For each candidate it runs completeAwaitingRoutes, then keeps the record while a
// committed route (3) still awaits its terminal event (or while its check failed), and drops it
// once a workflow-terminal event is durable. Every read error in this stage (the instance read here,
// and each read or check of completeAwaitingRoutes and the awaiting check) keeps or puts the record
// (LA-C7 HIGH-3), so the next tick retries it.
//
// LA-C6 R3-M1: completes an already-committed route (3); not the LA-D1 recovery stage (design
// pending founder approval). Errors are returned for tick to join; the instance is retried next tick.
func (e *Engine) completeRouteRecovery(ctx context.Context, errored []core.InstanceID) []error {
	var errs []error
	todo := make(map[core.InstanceID]bool)
	for _, iid := range e.routeRecoverySnapshot() {
		todo[iid] = true
	}
	for _, iid := range errored {
		if todo[iid] {
			continue
		}
		inst, found, err := e.getInstance(ctx, iid)
		if err != nil {
			// LA-C7 HIGH-3: the status is unknown, and a waiting instance is not scanned again, so the
			// record is what makes the next tick retry it (an unrecorded iid would never be retried).
			errs = append(errs, fmt.Errorf("engine: route recovery read instance %s: %w", iid, err))
			e.log().Error("LA-C7 route recovery: reading the instance failed; retried next tick",
				"instance_id", string(iid), "error", err.Error())
			e.setRouteRecovery(iid, true)
			continue
		}
		if !found || inst.Status == core.InstanceStatusRunning {
			continue
		}
		todo[iid] = true
	}
	ids := make([]core.InstanceID, 0, len(todo))
	for iid := range todo {
		ids = append(ids, iid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, iid := range ids {
		if err := e.completeAwaitingRoutes(ctx, iid); err != nil {
			errs = append(errs, fmt.Errorf("engine: route recovery %s: %w", iid, err))
			e.log().Error("LA-C6 route recovery: completing the committed route failed; retried next tick",
				"instance_id", string(iid), "error", err.Error())
			e.setRouteRecovery(iid, true)
			continue
		}
		_, awaiting, err := e.committedRouteAwaitingTerminal(ctx, iid)
		if err != nil {
			errs = append(errs, fmt.Errorf("engine: route recovery check %s: %w", iid, err))
			e.setRouteRecovery(iid, true)
			continue
		}
		e.setRouteRecovery(iid, awaiting)
	}
	return errs
}
