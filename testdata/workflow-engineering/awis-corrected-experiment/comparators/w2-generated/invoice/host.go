package invoice

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	wfv1 "github.com/awis/awis/fixtures/w2-generated/invoice/generated_v1"
	wfv2 "github.com/awis/awis/fixtures/w2-generated/invoice/generated_v2"
	"github.com/awis/awis/internal/managedhost"
	"github.com/awis/awis/internal/managedinvoicefixture"
	"github.com/awis/awis/sdk"
)

const (
	workflowNamespace = "finance-ops"
	workflowID        = "invoice-approval"
	maxDriverTicks    = 64
)

var stepIDToLogical = map[string]string{
	"validate-invoice": "validate_invoice",
	"evaluate-policy":  "evaluate_policy",
	"reserve-budget":   "reserve_budget",
	"post-ledger":      "post_ledger",
	"write-audit":      "write_audit",
	"park-for-review":  "park_for_review",
}

func normalizeStepID(id string) string {
	if mapped, ok := stepIDToLogical[id]; ok {
		return mapped
	}
	return strings.ReplaceAll(id, "-", "_")
}

func isTerminalStatus(status sdk.InstanceStatus) bool {
	switch status {
	case sdk.InstanceStatusCompleted,
		sdk.InstanceStatusFailed,
		sdk.InstanceStatusCancelled,
		sdk.InstanceStatusCompensated:
		return true
	default:
		return false
	}
}

func extractRecordAndBranch(inst sdk.WorkflowInstance) (record, branch string) {
	if out, ok := inst.Variables["write-audit"].(map[string]any); ok {
		if r, ok := out["record"].(string); ok {
			return r, "auto_approve"
		}
	}
	if out, ok := inst.Variables["park-for-review"].(map[string]any); ok {
		if r, ok := out["record"].(string); ok {
			return r, "manual_review"
		}
	}
	return "", ""
}

func extractFailureMessage(events []sdk.ExecutionEvent) string {
	var fallback string
	for _, ev := range events {
		if ev.EventType == sdk.EventTypeWorkflowFailed || ev.EventType == sdk.EventTypeStepFailed {
			var payload struct {
				Error json.RawMessage `json:"error"`
			}
			msg := string(ev.Payload)
			if err := json.Unmarshal(ev.Payload, &payload); err == nil && len(payload.Error) > 0 {
				var stepErr sdk.StepError
				var errStr string
				if json.Unmarshal(payload.Error, &stepErr) == nil && stepErr.Message != "" {
					msg = stepErr.Message
				} else if json.Unmarshal(payload.Error, &errStr) == nil && errStr != "" {
					msg = errStr
				} else {
					msg = string(payload.Error)
				}
			}
			if ev.EventType == sdk.EventTypeWorkflowFailed {
				return msg
			}
			fallback = msg
		}
	}
	return fallback
}

func driveUntilDone(
	ctx context.Context,
	id sdk.InstanceID,
	tick func(context.Context) error,
	getInstance func(context.Context, sdk.InstanceID) (sdk.WorkflowInstance, error),
	getEvents func(context.Context, sdk.InstanceID) ([]sdk.ExecutionEvent, error),
) (RunResult, error) {
	for range maxDriverTicks {
		inst, err := getInstance(ctx, id)
		if err != nil {
			return RunResult{}, err
		}
		if isTerminalStatus(inst.Status) {
			events, err := getEvents(ctx, id)
			if err != nil {
				return RunResult{}, err
			}
			record, branch := extractRecordAndBranch(inst)
			res := RunResult{
				InstanceID: string(inst.InstanceID),
				Version:    string(inst.DefinitionVersion),
				Status:     string(inst.Status),
				Record:     record,
				Branch:     branch,
			}
			if inst.Status == sdk.InstanceStatusFailed {
				res.Error = extractFailureMessage(events)
			}
			return res, nil
		}
		if err := tick(ctx); err != nil {
			return RunResult{}, err
		}
	}
	return RunResult{}, fmt.Errorf("instance %s did not reach terminal state within %d ticks", id, maxDriverTicks)
}

type persistentHost struct {
	host *managedhost.Host
}

// OpenPersistent verifies and opens the simulated invoice profile.
func OpenPersistent(dbPath string, stores *Stores) (PersistentHost, error) {
	return openPersistent(context.Background(), dbPath, stores, false)
}

func openPersistent(ctx context.Context, dbPath string, stores *Stores, conflict bool) (*persistentHost, error) {
	if stores == nil {
		return nil, fmt.Errorf("stores is nil")
	}
	v1, h1, _, err := wfv1.Compile(&adapterV1{stores: stores})
	if err != nil {
		return nil, err
	}
	v2, h2, _, err := wfv2.Compile(&adapterV2{stores: stores})
	if err != nil {
		return nil, err
	}
	if conflict {
		v1.Name += " (conflicting)"
	}
	h, err := managedinvoicefixture.Open(ctx, dbPath, "generated", []managedinvoicefixture.Binding{
		{Definition: v1, Handlers: h1},
		{Definition: v2, Handlers: h2},
	}, true)
	if err != nil {
		return nil, err
	}
	return &persistentHost{host: h}, nil
}

func (p *persistentHost) StartV1(ctx context.Context, in InputV1) (string, error) {
	return p.StartVersion(ctx, "1.0.0", map[string]any{
		"invoice_id":      in.InvoiceID,
		"vendor_id":       in.VendorID,
		"currency":        in.Currency,
		"line_items_json": in.LineItemsJSON,
		"cost_center":     in.CostCenter,
		"scenario":        in.Scenario,
	})
}

func (p *persistentHost) StartV2(ctx context.Context, in InputV2) (string, error) {
	return p.StartVersion(ctx, "2.0.0", map[string]any{
		"invoice_id":      in.InvoiceID,
		"vendor_id":       in.VendorID,
		"currency":        in.Currency,
		"line_items_json": in.LineItemsJSON,
		"cost_center":     in.CostCenter,
		"scenario":        in.Scenario,
		"discount_bps":    in.DiscountBPS,
	})
}

func (p *persistentHost) StartVersion(ctx context.Context, version string, inputs map[string]any) (string, error) {
	id, err := p.host.Submit(ctx, workflowNamespace, workflowID, sdk.SemVer(version), inputs)
	if err != nil {
		return "", err
	}
	return string(id), nil
}

func (p *persistentHost) RunUntilDone(ctx context.Context, instanceID string) (RunResult, error) {
	return driveUntilDone(ctx, sdk.InstanceID(instanceID), p.host.Tick, p.host.Instance, p.host.Events)
}

func (p *persistentHost) Inspect(ctx context.Context, instanceID string) (InstanceInspection, error) {
	id := sdk.InstanceID(instanceID)
	inst, err := p.host.Instance(ctx, id)
	if err != nil {
		return InstanceInspection{}, err
	}
	events, err := p.host.Events(ctx, id)
	if err != nil {
		return InstanceInspection{}, err
	}
	starts := make(map[string]int)
	states := make(map[string]string)
	for _, ev := range events {
		if ev.StepID == "" {
			continue
		}
		logical := normalizeStepID(ev.StepID)
		switch ev.EventType {
		case sdk.EventTypeStepStarted:
			starts[logical]++
			states[logical] = "running"
		case sdk.EventTypeStepCompleted:
			states[logical] = "completed"
		case sdk.EventTypeStepFailed:
			states[logical] = "failed"
		}
	}
	record, _ := extractRecordAndBranch(inst)
	return InstanceInspection{
		InstanceID: string(inst.InstanceID),
		Version:    string(inst.DefinitionVersion),
		Status:     string(inst.Status),
		EventCount: len(events),
		StepStarts: starts,
		StepStates: states,
		Record:     record,
	}, nil
}

func (p *persistentHost) Close() error {
	return p.host.Close()
}

// RegisterConflictCheck asks guarded startup to verify a conflicting v1.
func RegisterConflictCheck(dbPath string) error {
	h, err := openPersistent(context.Background(), dbPath, NewStores(), true)
	if err != nil {
		return err
	}
	return h.Close()
}
