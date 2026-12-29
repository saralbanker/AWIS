package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/awis/awis/sdk"
)

func TestReceipt(t *testing.T) {
	for _, tc := range []struct {
		request
		status sdk.InstanceStatus
		result string
	}{
		{request{workflow: "dispatch", version: "1.0.0", ref: "P1", grams: "2501", express: true}, sdk.InstanceStatusWaiting, "null"},
		{request{workflow: "dispatch", version: "1.0.0", ref: "P1", grams: "2501", express: true, decision: "cancel"}, sdk.InstanceStatusCancelled, "null"},
		{request{workflow: "dispatch", version: "1.0.0", ref: "P1", grams: "+1"}, sdk.InstanceStatusFailed, "null"},
		{request{workflow: "dispatch", version: "1.0.0", ref: "P2", grams: "3501", decision: "approve", reviewer: "Lin", trace: true}, sdk.InstanceStatusCompleted, `{"release":{"label":"P2:1025:Lin"}}`},
		{request{workflow: "dispatch", version: "1.0.0", ref: "P1", grams: "2501", express: true, decision: "decline", reviewer: "Lin"}, sdk.InstanceStatusCompleted, `{"decline":{"reason":"declined:Lin"}}`},
		{request{workflow: "quote", version: "1.0.0", ref: "P1", grams: "1"}, sdk.InstanceStatusCompleted, `{"quote":{"record":"P1:375"}}`},
		{request{workflow: "quote", version: "2.0.0", ref: "P1", grams: "1", member: true}, sdk.InstanceStatusCompleted, `{"quote":{"record":"P1:275"}}`},
	} {
		r, err := tc.execute(t.Context())
		if err != nil || r.Instance == "" || string(r.Version) != tc.version || r.Workflow != "parcel-"+tc.workflow || r.Status != tc.status {
			t.Fatalf("receipt %+v: %v", r, err)
		}
		b, err := json.Marshal(r.Result)
		if err != nil || string(b) != tc.result {
			t.Errorf("expected %s, got %s / %v", tc.result, b, err)
		}
		if (len(r.Events) > 0) != tc.trace {
			t.Error("unexpected trace scope")
		}
	}
	for _, r := range []request{{workflow: "dispatch", version: "2.0.0"}, {workflow: "quote", version: "1.0.0", member: true}, {workflow: "dispatch", version: "1.0.0", decision: "accepted"}} {
		if _, err := r.execute(t.Context()); err == nil || strings.TrimSpace(err.Error()) == "" {
			t.Errorf("accepted %+v", r)
		}
	}
}

func TestFailureReceipt(t *testing.T) {
	for _, tc := range []struct {
		ref, grams, step string
		status           sdk.InstanceStatus
		firstRetry       bool
	}{
		{"P1", "0", "rate", sdk.InstanceStatusFailed, false},
		{"unknown", "1", "lookup", sdk.InstanceStatusCompleted, true},
	} {
		r, err := (request{workflow: "dispatch", version: "1.0.0", ref: tc.ref, grams: tc.grams}).execute(t.Context())
		if err != nil || r.Status != tc.status || len(r.Events) != 0 || len(r.Failures) != 2 {
			t.Fatalf("failure receipt %+v %v", r, err)
		}
		first, last := r.Failures[0], r.Failures[1]
		if first.Event != sdk.EventTypeStepFailed || first.Attempt != 1 || first.Retrying != tc.firstRetry || first.StepID != tc.step || first.Code != "handler_error" || first.Message == "" || last.Retrying || last.Sequence <= first.Sequence || last.StepID != tc.step {
			t.Fatalf("failure projection %+v", r.Failures)
		}
		if tc.firstRetry && (last.Event != sdk.EventTypeStepFailed || last.Attempt != 2) || !tc.firstRetry && last.Event != sdk.EventTypeWorkflowFailed {
			t.Fatalf("unexpected final failure %+v", last)
		}
	}
}
