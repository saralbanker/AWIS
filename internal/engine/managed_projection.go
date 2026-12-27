package engine

import "github.com/awis/awis/internal/core"

// ProjectRetainedEvent applies the live projection rules in memory during
// private managed-host qualification. It performs no engine or storage work.
func ProjectRetainedEvent(inst *core.WorkflowInstance, event core.ExecutionEvent) error {
	return applyEventToInstance(inst, event)
}
