package engine

import (
	"fmt"

	"github.com/awis/awis/internal/core"
)

type recoveredFailureRoute struct {
	failure  committedFailure
	fallback string
	onError  []string
}

// recoverFailureRoutes uses the immutable definition and the same projection
// rules used during live settlement. A forced-compensation timeout commits the
// terminal route directly. Cancellation uses its own settlement path.
func recoverFailureRoutes(dv *defView, events []core.ExecutionEvent, failures []committedFailure) ([]recoveredFailureRoute, error) {
	var routes []recoveredFailureRoute
	for _, failure := range failures {
		step, ok := dv.steps[failure.stepID]
		if !ok || failure.err.Code == "cancelled" {
			continue
		}
		if failure.err.Code == "signal_timeout" {
			if step.WaitSignal == nil || step.WaitSignal.TimeoutAction == "continue" {
				continue
			}
			if step.WaitSignal.TimeoutAction == "compensate" {
				routes = append(routes, recoveredFailureRoute{failure: failure})
				continue
			}
		}
		route := recoveredFailureRoute{failure: failure, fallback: step.Fallback}
		if route.fallback == "" && hasErrorEdge(dv, step.ID) {
			var snapshot core.WorkflowInstance
			boundary := failureRouteBoundary(events, failure)
			for _, event := range events {
				if event.SequenceNum >= boundary {
					break
				}
				if err := applyEventToInstance(&snapshot, event); err != nil {
					return nil, fmt.Errorf("engine: replay failure route %s/%s: %w", event.InstanceID, failure.stepID, err)
				}
			}
			route.onError = firingOnError(dv, failure.stepID, buildEnv(snapshot))
		}
		routes = append(routes, route)
	}
	return routes, nil
}

// A runner result uses the projection from before its gather batch. RC-1
// and timeout settlement use the projection from just before StepFailed.
// Adjacent batches with no intervening event cannot be distinguished.
func failureRouteBoundary(events []core.ExecutionEvent, failure committedFailure) int {
	if failure.err.Code == "worker_crash" || failure.err.Code == "signal_timeout" {
		return failure.seq
	}
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event.SequenceNum >= failure.seq || event.EventType != core.EventTypeStepStarted || event.StepID != failure.stepID {
			continue
		}
		for i > 0 && events[i-1].EventType == core.EventTypeStepStarted {
			i--
		}
		return events[i].SequenceNum
	}
	return failure.seq
}

func hasErrorEdge(dv *defView, stepID string) bool {
	for _, transition := range dv.def.Transitions {
		if transition.From == stepID && transition.OnError {
			return true
		}
	}
	return false
}
