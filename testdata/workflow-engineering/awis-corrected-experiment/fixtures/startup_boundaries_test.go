package triage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type changedStartupHandler struct{ sdk.StepHandler }

func (changedStartupHandler) Execute(sdk.StepContext) (sdk.StepResult, error) {
	return sdk.StepResult{}, errors.New("fixture-replacement-executable")
}

func startupBoundarySQL(t *testing.T, path, query string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestExperimentalStartupBoundaries(t *testing.T) {
	for _, name := range []string{"missing-handler", "same-id-changed-executable", "changed-configuration",
		"unknown-field", "corrupt-definition", "inconsistent-row-namespace", "partial-registration",
		"snapshot-race-and-second-open", "unselected-event-trigger"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			path := filepath.Join(t.TempDir(), "work.sqlite")
			_, selected := startupSeed(t, ctx, path, "identical")
			before := startupRead(t, ctx, path)
			stores := NewStores()
			def1, def2, handlers := startupCompile(t, stores)
			beforeStores, err := json.Marshal(stores)
			if err != nil {
				t.Fatal(err)
			}
			first := def1.Steps[0].Handler
			for _, step := range def1.Steps {
				if step.ID == def1.InitialStep {
					first = step.Handler
				}
			}
			observed := map[string]any{"id": "probe." + name, "actual": "pass", "before": before}
			input := map[string]any{"ticket_id": "TKT-7777", "customer_tier": "enterprise",
				"subject": "Security outage detected", "body": "Unauthorized access during outage",
				"reported_at": "2026-12-01T00:00:00Z"}

			switch name {
			case "missing-handler", "same-id-changed-executable":
				index := -1
				for i, h := range handlers {
					if h.ID() == string(first) {
						index = i
					}
				}
				if index < 0 {
					t.Fatal("the compiled initial handler is absent")
				}
				if name == "missing-handler" {
					handlers = append(handlers[:index:index], handlers[index+1:]...)
				} else {
					handlers[index] = changedStartupHandler{handlers[index]}
				}
			case "changed-configuration":
				slot := stores.Roster["oncall-sec"]
				slot[0].Name = "sec-replacement"
			case "unknown-field", "corrupt-definition", "inconsistent-row-namespace":
				raw, err := json.Marshal(def1)
				if err != nil {
					t.Fatal(err)
				}
				switch name {
				case "unknown-field":
					drift := string(raw[:len(raw)-1]) + `,"future_field":{"different":true}}`
					var decoded sdk.WorkflowDefinition
					if err := json.Unmarshal([]byte(drift), &decoded); err != nil {
						t.Fatal(err)
					}
					remarshaled, err := json.Marshal(decoded)
					if err != nil || string(remarshaled) != string(raw) {
						t.Fatalf("unknown field did not disappear: %s, %v", remarshaled, err)
					}
					startupBoundarySQL(t, path, "UPDATE workflow_definitions SET definition = ?", drift)
					observed["typed_roundtrip_matches"] = true
				case "corrupt-definition":
					startupBoundarySQL(t, path, "UPDATE workflow_definitions SET definition = ?", "{")
				case "inconsistent-row-namespace":
					startupBoundarySQL(t, path, "UPDATE workflow_definitions SET namespace = ?", "other-namespace")
				}
				drifted := startupRead(t, ctx, path)
				err = startupLocalPreflight(drifted, selected)
				if err == nil {
					t.Fatal("raw definition and row comparison missed drift")
				}
				observed["raw_preflight_error"] = err.Error()
			}

			// Hold the fixture's advisory lock only for the ownership probe.
			if name == "snapshot-race-and-second-open" {
				lockPath := filepath.Join(filepath.Dir(path), "owner.lock")
				owner, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
				if err != nil {
					t.Fatal(err)
				}
				defer owner.Close()
				if err := syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
					t.Fatal(err)
				}
				contender, err := os.OpenFile(lockPath, os.O_RDWR, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer contender.Close()
				if err := syscall.Flock(int(contender.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
					t.Fatalf("competing cooperating lock: %v", err)
				}
				observed["cooperating_lock_refused"] = true
				if err := startupLocalPreflight(before, selected); err != nil {
					t.Fatalf("original snapshot should pass: %v", err)
				}
			}
			h, err := workflowhost.Open(path, handlers...)
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			opened := startupRead(t, ctx, path)
			if !startupUnchangedWorkflow(before, opened) {
				t.Fatal("opening the host changed workflow execution state")
			}
			observed["host_opened"] = true

			switch name {
			case "partial-registration":
				if err := h.Register(ctx, *def2); err != nil {
					t.Fatal(err)
				}
				// This second call has no definition equality or batch rollback.
				if err := h.Register(ctx, *def1); err == nil || !strings.Contains(err.Error(), "already registered") {
					t.Fatalf("second registration: %v", err)
				} else {
					observed["registration_error"] = err.Error()
				}
				if err := h.Close(); err != nil {
					t.Fatal(err)
				}
				after := startupRead(t, ctx, path)
				if len(after.Definitions) != 2 || after.Definitions[1] != selected[1] || !startupUnchangedWorkflow(before, after) {
					t.Fatalf("partial registration snapshot: %+v", after)
				}
			case "snapshot-race-and-second-open", "unselected-event-trigger":
				hidden := *def1
				hidden.Version = "9.9.9"
				var id sdk.InstanceID
				if name == "snapshot-race-and-second-open" {
					// An uncoordinated host opens and writes while the advisory lock is held.
					other, err := workflowhost.Open(path, handlers...)
					if err != nil {
						t.Fatal(err)
					}
					defer other.Close()
					if err = other.Register(ctx, hidden); err != nil {
						t.Fatal(err)
					}
					id, err = other.Submit(ctx, hidden.Namespace, hidden.ID, hidden.Version, input)
					if err != nil {
						t.Fatal(err)
					}
					if err := startupLocalPreflight(startupRead(t, ctx, path), selected); err == nil {
						t.Fatal("fresh inventory failed to detect work added after check")
					}
					observed["second_host_opened_and_admitted"] = true
				} else {
					hidden.Triggers = []sdk.Trigger{{Type: sdk.TriggerTypeEvent, Config: map[string]any{"event": "fixture.start"}}}
					if err := h.Register(ctx, hidden); err != nil {
						t.Fatal(err)
					}
					payload, err := json.Marshal(input)
					if err != nil {
						t.Fatal(err)
					}
					startupBoundarySQL(t, path, `INSERT INTO domain_events
						(event_id, namespace, event_type, source, payload, emitted_at) VALUES (?, ?, ?, ?, ?, ?)`,
						"startup-fixture", hidden.Namespace, "fixture.start", "fixture", string(payload), time.Now().UTC().Format(time.RFC3339Nano))
					if len(startupRead(t, ctx, path).Instances) != 0 {
						t.Fatal("trigger fixture already contains running work")
					}
				}
				if err := h.Tick(ctx); err != nil {
					t.Fatal(err)
				}
				ticked := startupRead(t, ctx, path)
				if len(ticked.Instances) != 1 || ticked.Instances[0].Version != "9.9.9" ||
					(id != "" && string(id) != ticked.Instances[0].ID) {
					t.Fatalf("unexpected dispatch scope: %+v", ticked)
				}
				if !slicesContainStartupEvent(ticked.Events, "parse-ticket", "StepCompleted") {
					t.Fatalf("hidden first step did not complete: %+v", ticked.Events)
				}
			default:
				id, err := h.Submit(ctx, def1.Namespace, def1.ID, def1.Version, input)
				if name == "corrupt-definition" {
					if err == nil || id != "" || !strings.Contains(err.Error(), "unmarshal") {
						t.Fatalf("corrupt definition submit: id=%q err=%v", id, err)
					}
					observed["admission_error"] = err.Error()
					if !startupUnchangedWorkflow(before, startupRead(t, ctx, path)) {
						t.Fatal("failed admission changed workflow state")
					}
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				observed["admitted"] = string(id)
				switch name {
				case "missing-handler", "same-id-changed-executable":
					if err := h.Tick(ctx); err != nil {
						t.Fatal(err)
					}
					events, err := h.Events(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					want := "handler_not_found"
					if name == "same-id-changed-executable" {
						want = "fixture-replacement-executable"
					}
					detected := false
					for _, event := range events {
						if event.EventType == "StepFailed" && strings.Contains(string(event.Payload), want) {
							observed["step_failure"] = json.RawMessage(event.Payload)
							detected = true
						}
					}
					if !detected {
						t.Fatalf("expected dispatched step failure %q: %+v", want, events)
					}
				case "changed-configuration":
					wrapped := &persistentHost{host: h, namespace: def1.Namespace, id: def1.ID}
					result, err := wrapped.RunUntilDone(ctx, string(id))
					if err != nil || result.Status != "completed" || !strings.Contains(result.Record, ":sec-replacement:") {
						t.Fatalf("changed configuration did not change assignee: %+v, %v", result, err)
					}
					observed["result"] = result
				}
			}
			afterStores, err := json.Marshal(stores)
			if err != nil {
				t.Fatal(err)
			}
			if name != "changed-configuration" && !reflect.DeepEqual(beforeStores, afterStores) {
				t.Fatal("fixture changed simulated stores unexpectedly")
			}
			observed["after"] = startupRead(t, ctx, path)
			raw, err := json.Marshal(observed)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("AWIS_SAFETY_RESULT %s\n", raw)
		})
	}
}

func slicesContainStartupEvent(events []startupEvent, step, eventType string) bool {
	for _, event := range events {
		if event.Step == step && event.Type == eventType {
			return true
		}
	}
	return false
}
