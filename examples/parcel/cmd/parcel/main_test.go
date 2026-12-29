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
		if (len(r.Events) > 0) != (tc.trace || tc.status == sdk.InstanceStatusFailed) {
			t.Error("unexpected trace scope")
		}
	}
	for _, r := range []request{{workflow: "dispatch", version: "2.0.0"}, {workflow: "quote", version: "1.0.0", member: true}, {workflow: "dispatch", version: "1.0.0", decision: "accepted"}} {
		if _, err := r.execute(t.Context()); err == nil || strings.TrimSpace(err.Error()) == "" {
			t.Errorf("accepted %+v", r)
		}
	}
}
