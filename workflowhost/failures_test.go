package workflowhost_test

import (
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
	"testing"
)

func TestFailureView(t *testing.T) {
	e := sdk.ExecutionEvent{InstanceID: "i", StepID: "lookup", SequenceNum: 4, EventType: sdk.EventTypeStepFailed,
		Payload: []byte(`{"step_id":"lookup","attempt":1,"retrying":true,"error":{"code":"handler_error","message":"cannot find"}}`)}
	next := sdk.ExecutionEvent{InstanceID: "i", SequenceNum: 8, EventType: sdk.EventTypeWorkflowFailed, Payload: []byte(`{"step_id":"lookup","error":{"code":"handler_error","message":"missing"}}`)}
	got, err := workflowhost.Failures([]sdk.ExecutionEvent{e, next})
	if err != nil || len(got) != 2 || !got[0].Retrying || got[1].Retrying || got[1].StepID != "lookup" || got[1].Message != "missing" {
		t.Fatalf("view %+v %v", got, err)
	}
	for _, edit := range []func(*sdk.ExecutionEvent){
		func(v *sdk.ExecutionEvent) { v.SequenceNum = 3 },
		func(v *sdk.ExecutionEvent) { v.InstanceID = "other" },
		func(v *sdk.ExecutionEvent) { v.StepID = "different" },
		func(v *sdk.ExecutionEvent) { v.Payload = nil },
		func(v *sdk.ExecutionEvent) { v.EventType = sdk.EventTypeStepFailed },
	} {
		bad := next
		edit(&bad)
		if got, err := workflowhost.Failures([]sdk.ExecutionEvent{e, bad}); err == nil || got != nil {
			t.Fatalf("accepted malformed event %v", bad)
		}
	}
}
