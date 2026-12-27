package calibration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"syscall"
	"testing"
	"time"

	wf "github.com/awis/awis/examples/generation/calibration/generated"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

func TestCalibrationSession(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s, err := wf.Open(ctx, Bench{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { check(t, s.Close()) })

	input := calibrationInput(t, " s-42 ", "1004")
	var ids [8]sdk.InstanceID
	var errs [8]error
	var requests sync.WaitGroup
	for i := range ids {
		requests.Go(func() { ids[i], errs[i] = s.Submit(ctx, "same", input) })
	}
	requests.Wait()
	for i, id := range ids {
		if errs[i] != nil || id == "" || id != ids[0] {
			t.Fatalf("duplicate %d admitted as %q: %v", i, id, errs[i])
		}
	}
	if _, err := s.Submit(ctx, "same", calibrationInput(t, "S-42", "1010")); !errors.Is(err, wf.ErrRequestConflict) {
		t.Fatalf("changed-input duplicate: %v", err)
	}
	rejected, err := s.Submit(ctx, "out-of-range", calibrationInput(t, "S-42", "1010"))
	check(t, err)
	failed, err := s.Submit(ctx, "invalid", calibrationInput(t, "S-42", "malformed"))
	check(t, err)

	for range 10 {
		check(t, s.Tick(ctx))
	}
	a, err := s.Instance(ctx, ids[0])
	check(t, err)
	assertRecord(t, a, "certify", "certified:S-42:4")
	b, err := s.Instance(ctx, rejected)
	check(t, err)
	assertRecord(t, b, "quarantine", "quarantined:S-42:10")
	c, err := s.Instance(ctx, failed)
	check(t, err)
	if c.Status != sdk.InstanceStatusFailed || len(c.Variables) != 1 {
		t.Fatalf("invalid reading was not contained: %+v", c)
	}
	events, err := s.Events(ctx, ids[0])
	check(t, err)
	assertStarts(t, events, []string{"normalize", "measure", "certify"})
	events, err = s.Events(ctx, failed)
	check(t, err)
	assertStarts(t, events, []string{"normalize"})
}

func TestCalibrationProcessRestart(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := filepath.Join(t.TempDir(), "calibration.db")
	childCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestCalibrationWorker$")
	cmd.Env = append(os.Environ(), "AWIS_CALIBRATION_WORKER_DB="+db)
	stdin, err := cmd.StdinPipe()
	check(t, err)
	stdout, err := cmd.StdoutPipe()
	check(t, err)
	cmd.Stderr = os.Stderr
	check(t, cmd.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	var cut checkpoint
	check(t, json.NewDecoder(stdout).Decode(&cut))
	if cut.ID == "" || len(cut.Events) != 3 ||
		cut.Events[2].StepID != "normalize" || cut.Events[2].EventType != "StepCompleted" {
		t.Fatalf("unverified committed boundary: %+v", cut)
	}
	check(t, cmd.Process.Kill())
	var exited *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exited) || exited.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("expected SIGKILL, got %v", err)
	}

	def, handlers, _, err := wf.Compile(Bench{})
	check(t, err)
	h, err := workflowhost.Open(db, handlers...)
	check(t, err)
	t.Cleanup(func() { check(t, h.Close()) })
	input := map[string]any{"sensor": "S-42", "reading": "1004"}
	wantStep, wantRecord, wantVersion := "certify", "certified:S-42:4", sdk.SemVer("1.0.0")
	if os.Getenv("AWIS_CALIBRATION_REVISION") == "2" {
		input["reference"] = "990"
		wantStep, wantRecord, wantVersion = "quarantine", "quarantined:S-42:14", "2.0.0"
	}
	if def.Version != wantVersion {
		t.Fatalf("generated version %s, wanted %s", def.Version, wantVersion)
	}
	if _, err := h.Submit(ctx, def.Namespace, def.ID, "9.0.0", input); err == nil {
		t.Fatal("unregistered version was accepted")
	}
	changed := *def
	changed.Name += " changed"
	if err := h.Register(ctx, changed); err == nil {
		t.Fatal("modified definition reused an immutable version")
	}
	for range 4 {
		check(t, h.Tick(ctx))
	}
	inst, err := h.Instance(ctx, cut.ID)
	check(t, err)
	if inst.DefinitionVersion != wantVersion || inst.Namespace != def.Namespace {
		t.Fatalf("wrong definition after restart: %+v", inst)
	}
	assertRecord(t, inst, wantStep, wantRecord)
	events, err := h.Events(ctx, cut.ID)
	check(t, err)
	if len(events) != len(cut.Events)+5 || !reflect.DeepEqual(cut.Events, events[:len(cut.Events)]) {
		t.Fatalf("recovery changed the committed prefix or history length: %+v", events)
	}
	assertStarts(t, events, []string{"normalize", "measure", wantStep})
	t.Logf("SIGKILL after %s; unchanged %d-event prefix; version %s; %s", cut.Events[2].EventType, len(cut.Events), wantVersion, wantRecord)
}

type checkpoint struct {
	ID     sdk.InstanceID
	Events []sdk.ExecutionEvent
}

func TestCalibrationWorker(t *testing.T) {
	db := os.Getenv("AWIS_CALIBRATION_WORKER_DB")
	if db == "" {
		t.Skip("subprocess entry point")
	}
	ctx := t.Context()
	def, handlers, _, err := wf.Compile(Bench{})
	check(t, err)
	h, err := workflowhost.Open(db, handlers...)
	check(t, err)
	defer func() { check(t, h.Close()) }()
	check(t, h.Register(ctx, *def))
	input := map[string]any{"sensor": " s-42 ", "reading": "1004"}
	if os.Getenv("AWIS_CALIBRATION_REVISION") == "2" {
		input["reference"] = "990"
	}
	id, err := h.Submit(ctx, def.Namespace, def.ID, def.Version, input)
	check(t, err)
	check(t, h.Tick(ctx))
	events, err := h.Events(ctx, id)
	check(t, err)
	check(t, json.NewEncoder(os.Stdout).Encode(checkpoint{ID: id, Events: events}))
	_, err = io.Copy(io.Discard, os.Stdin)
	check(t, err)
	t.Fatal("parent did not interrupt the worker")
}

func assertStarts(t *testing.T, events []sdk.ExecutionEvent, want []string) {
	t.Helper()
	var starts []string
	for _, event := range events {
		if event.EventType == "StepStarted" {
			starts = append(starts, string(event.StepID))
		}
	}
	if !reflect.DeepEqual(starts, want) {
		t.Fatalf("starts %v, wanted %v", starts, want)
	}
}

func assertRecord(t *testing.T, inst sdk.WorkflowInstance, step, want string) {
	t.Helper()
	out, _ := inst.Variables[step].(map[string]any)
	if inst.Status != sdk.InstanceStatusCompleted || len(inst.Variables) != 4 || out["record"] != want {
		t.Fatalf("wanted %s, got %+v", want, inst)
	}
}

func calibrationInput(t *testing.T, sensor, reading string) wf.Inputs {
	t.Helper()
	fields := map[string]string{"sensor": sensor, "reading": reading}
	if os.Getenv("AWIS_CALIBRATION_REVISION") == "2" {
		fields["reference"] = "1000"
	}
	raw, err := json.Marshal(fields)
	check(t, err)
	var input wf.Inputs
	check(t, json.Unmarshal(raw, &input))
	return input
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
