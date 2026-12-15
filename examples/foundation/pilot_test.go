//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/foundation"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type pilotResult struct {
	path    []string
	outputs map[string]any
	code    string
}

// call records an actual manual handler invocation and maps a handler failure
// to the same acceptance code. The manual arm has no durable event contract.
func (r *pilotResult) call(step string, handler fixtureHandler, inputs map[string]any) map[string]any {
	r.path = append(r.path, step)
	var err error
	r.outputs, err = handler(inputs)
	if err != nil {
		r.code = "handler_error"
	}
	return r.outputs
}

func TestPilot(t *testing.T) {
	for _, path := range []string{
		"notes/clean-note", "notes/assigned-task", "invoice/disposition-record",
		"notes/supplied-task", "invoice/invoice-screen", "invoice/invoice-disposition",
		"notes/note-summary", "invoice/review-record", "invoice/hold-record", "notes/supplied-assignment",
	} {
		t.Run(path, func(t *testing.T) { testPilotWorkflow(t, path, "1.0.0") })
	}
}

func TestPilotUpgrade(t *testing.T) {
	for _, path := range []string{"invoice/disposition-record", "invoice/invoice-disposition", "invoice/review-record"} {
		t.Run(path, func(t *testing.T) { testPilotWorkflow(t, path, "1.1.0") })
	}
}

func testPilotWorkflow(t *testing.T, path, version string) {
	t.Helper()
	domain, id, _ := strings.Cut(path, "/")
	ns := "pilot-" + domain
	dir := filepath.Join("testdata", "pilot", path)
	catalog := filepath.Join("testdata", "pilot", domain, "catalog.json")
	if version != "1.0.0" {
		dir = filepath.Join(dir, "upgrade")
		catalog = filepath.Join(filepath.Dir(catalog), "catalog-updated.json")
	}
	suiteRaw := read(t, filepath.Join(dir, "suite.json"))
	var suite struct {
		Cases []noteCase
	}
	if err := json.Unmarshal(suiteRaw, &suite); err != nil {
		t.Fatal(err)
	}
	t.Run("manual", func(t *testing.T) {
		key := id
		if version != "1.0.0" {
			key += "@" + version
		}
		run := pilotManual[key]
		if run == nil {
			t.Fatal("add the manual orchestration")
		}
		for _, tc := range suite.Cases {
			checkPilot(t, run(tc.Inputs), tc)
		}
	})
	t.Run("existing", func(t *testing.T) {
		def, handlers, info, err := workflowhost.Compile(read(t, filepath.Join(dir, "intent.yaml")), ns, pilotExistingCatalog(ns))
		if err != nil {
			t.Fatal(err)
		}
		if info.ID != id || info.Version != version {
			t.Fatalf("wrong package identity: %+v", info)
		}
		for _, tc := range suite.Cases {
			checkPilot(t, observePilot(t, def, handlers, tc.Inputs), tc)
		}
	})
	t.Run("composition", func(t *testing.T) {
		root := t.TempDir()
		if parent := os.Getenv("AWIS_FOUNDATION_EVIDENCE"); parent != "" {
			var err error
			root, err = os.MkdirTemp(parent, "pilot-"+id+"-"+version+".")
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("evidence: %s", root)
		}
		write(t, filepath.Join(root, "catalog.json"), read(t, catalog))
		write(t, filepath.Join(root, "plan.json"), read(t, filepath.Join(dir, "plan.json")))
		write(t, filepath.Join(root, "suite.json"), suiteRaw)
		lock := callPilot(t, root, "build", "catalog.json", "plan.json", "package")
		var info foundation.Lock
		if err := json.Unmarshal(lock, &info); err != nil || info.ID != id || info.Version != version {
			t.Fatalf("wrong package identity: %s (%v)", lock, err)
		}
		callPilot(t, root, "build", "catalog.json", "plan.json", "duplicate")
		samePilotBundle(t, root, "package", "duplicate")
		receipt := callPilot(t, root, "qualify", "catalog.json", "plan.json", "package", "suite.json")
		write(t, filepath.Join(root, "receipt.json"), receipt)
		verified := callPilot(t, root, "verify", "catalog.json", "plan.json", "package", "suite.json", "receipt.json")
		if !bytes.Equal(receipt, verified) {
			t.Fatal("qualification receipt changed")
		}
	})
}

func callPilot(t *testing.T, root string, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := run(t.Context(), append([]string{"-workspace", root}, args...), &out); err != nil {
		t.Fatalf("%s: %s: %v", args[0], foundation.ErrorCode(err), err)
	}
	return out.Bytes()
}

func checkPilot(t *testing.T, got pilotResult, want noteCase) {
	t.Helper()
	if !slices.Equal(got.path, want.Path) || got.code != want.ErrorCode || !maps.Equal(got.outputs, want.Outputs) {
		t.Fatalf("common acceptance mismatch: got %+v, want %+v", got, want)
	}
}

func observePilot(t *testing.T, def *sdk.WorkflowDefinition, handlers []sdk.StepHandler, inputs map[string]any) pilotResult {
	t.Helper()
	ctx := t.Context()
	host, err := workflowhost.Open(":memory:", handlers...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := host.Register(ctx, *def); err != nil {
		t.Fatal(err)
	}
	id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, inputs)
	if err != nil {
		t.Fatal(err)
	}
	for range 2*len(def.Steps) + 1 {
		if err := host.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		instance, err := host.Instance(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if instance.Status != sdk.InstanceStatusCompleted && instance.Status != sdk.InstanceStatusFailed {
			continue
		}
		if instance.Namespace != def.Namespace || instance.DefinitionID != def.ID || instance.DefinitionVersion != def.Version {
			t.Fatal("wrong execution identity")
		}
		events, err := host.Events(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return readPilotResult(t, events)
	}
	t.Fatal("execution did not reach a terminal state")
	return pilotResult{}
}

func readPilotResult(t *testing.T, events []sdk.ExecutionEvent) pilotResult {
	t.Helper()
	var result pilotResult
	for _, event := range events {
		switch event.EventType {
		case core.EventTypeStepStarted:
			result.path = append(result.path, event.StepID)
		case core.EventTypeWorkflowCompleted, core.EventTypeWorkflowFailed:
			var payload struct {
				Outputs map[string]map[string]any `json:"outputs"`
				Error   core.StepError            `json:"error"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			result.outputs = payload.Outputs[result.path[len(result.path)-1]]
			result.code = payload.Error.Code
			return result
		}
	}
	t.Fatal("execution has no terminal event")
	return result
}
