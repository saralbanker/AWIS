package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/runner/native"
	"github.com/awis/awis/internal/storage"
)

type undoExitStore struct{ *storage.SQLiteStorage }

func (s undoExitStore) CacheResult(ctx context.Context, key core.IdempotencyKey, result core.StepResult, ttl time.Duration) error {
	err := s.SQLiteStorage.CacheResult(ctx, key, result, ttl)
	if err == nil && strings.HasPrefix(string(key), "undo-done/") {
		os.Exit(cutExit)
	}
	return err
}

type undoReceiptHandler struct {
	dir, step string
	cut       bool
}

func (h undoReceiptHandler) ID() string { return "undo-" + h.step }

func (h undoReceiptHandler) Execute(core.StepContext) (core.StepResult, error) {
	f, err := os.OpenFile(filepath.Join(h.dir, "undos"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return core.StepResult{}, err
	}
	_, err = f.WriteString(h.step)
	if err := errors.Join(err, f.Close()); err != nil {
		return core.StepResult{}, err
	}
	if h.cut {
		os.Exit(cutExit)
	}
	return core.StepResult{}, nil
}

func undoExitEngine(s core.StoragePort, clock func() time.Time, dir string, cut bool) *Engine {
	r := native.New()
	for _, step := range []string{"a", "b", "c", "x"} {
		r.Register(&stepHandler{id: "h" + step})
		r.Register(undoReceiptHandler{dir: dir, step: step, cut: cut})
	}
	r.Register(&stepHandler{id: "hd", err: errBoom})
	return New(s, map[core.StepType]Runner{core.StepTypeNative: r}, Config{Clock: clock}, discardLogger())
}

func TestCompensationExitWorker(t *testing.T) {
	dir := os.Getenv("AWIS_TEST_UNDO_EXIT_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	done := os.Getenv("AWIS_TEST_UNDO_EXIT_MODE") == "done"
	clock := newManualClock(engineStart)
	_, store := openCrashDB(t, dir, clock.now)
	var port core.StoragePort = store
	if done {
		port = undoExitStore{store}
	}
	e := undoExitEngine(port, clock.now, dir, !done)
	def := compDef()
	if err := store.RegisterWorkflow(t.Context(), def); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Submit(t.Context(), def.ID, def.Version, nil); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := e.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("worker did not exit at the requested undo cut")
}

func TestLA_CompensationProcessExitReceipts(t *testing.T) {
	for _, mode := range []string{"done", "ambiguous", "stop-write-fails"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCompensationExitWorker$")
			child.Env = append(os.Environ(), "AWIS_TEST_UNDO_EXIT_DIR="+dir, "AWIS_TEST_UNDO_EXIT_MODE="+mode)
			output, err := child.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != cutExit {
				t.Fatalf("undo cut was not reached: %v\n%s", err, output)
			}
			clock := newManualClock(engineStart)
			_, store := openCrashDB(t, dir, clock.now)
			rows, err := store.ListInstances(ctx, core.InstanceFilter{})
			if err != nil || len(rows) != 1 || rows[0].Status != core.InstanceStatusCompensating {
				t.Fatalf("cut did not leave an open bracket: %v, %v", rows, err)
			}
			id := rows[0].InstanceID
			assertUndoReceipts(t, dir, "c")
			var port core.StoragePort = store
			if mode == "stop-write-fails" {
				fault := newLAFaultStorage(store)
				fault.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeWorkflowCompensationFailed})
				run := undoExitEngine(fault, clock.now, dir, false)
				laWantInjected(t, []error{run.Tick(ctx)})
				if fault.trippedCount() != 1 {
					t.Fatal("stop write fault did not fire")
				}
				if err := run.Tick(ctx); err != nil {
					t.Fatal(err)
				}
				laCheck(t, store, id, mode, core.InstanceStatusCompensating)
				assertUndoReceipts(t, dir, "c")
				_, port = openCrashDB(t, dir, clock.now)
			}
			for range 2 {
				if err := undoExitEngine(port, clock.now, dir, false).Tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			events := laEvents(t, store, id)
			last, _ := terminalFenceState(events)
			if laCount(events, core.EventTypeWorkflowCompensating) != 1 ||
				laCount(events, core.EventTypeWorkflowCompensated)+laCount(events, core.EventTypeWorkflowCompensationFailed) != 1 {
				t.Fatalf("invalid compensation bracket: %v", events)
			}
			if mode == "done" {
				laCheck(t, store, id, mode, core.InstanceStatusCompensated)
				assertUndoReceipts(t, dir, "cba")
			} else {
				laCheck(t, store, id, mode, core.InstanceStatusCompensationFailed)
				assertUndoReceipts(t, dir, "c")
				var stopped workflowCompensationFailedPayload
				decodePayload(t, *last, &stopped)
				if stopped.Error.Code != "recovery_stopped" || stopped.Error.Details["crash_point"] != "compensation_interrupted" {
					t.Fatalf("missing stop diagnostic: %+v", stopped)
				}
			}
			audit, err := store.ListAudit(ctx, 30)
			if err != nil {
				t.Fatal(err)
			}
			var attempts int
			for _, entry := range audit {
				if entry.EventType == "RecoveryAttempt" {
					attempts++
				}
			}
			if attempts != 1 {
				t.Fatalf("recovery attempts=%d, want 1", attempts)
			}
		})
	}
}

func assertUndoReceipts(t *testing.T, dir, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, "undos"))
	if err != nil || string(got) != want {
		t.Fatalf("undo receipts=%q, want %q, err=%v", got, want, err)
	}
}
