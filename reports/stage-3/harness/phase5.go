package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type Phase5Result struct {
	ExperimentID string         `json:"experiment_id"`
	Passed       bool           `json:"passed"`
	Expected     string         `json:"expected"`
	Observed     string         `json:"observed"`
	Details      map[string]any `json:"details,omitempty"`
}

func countEventType(evs []sdk.ExecutionEvent, et string) int {
	n := 0
	for _, ev := range evs {
		if string(ev.EventType) == et {
			n++
		}
	}
	return n
}

func eventSummary(evs []sdk.ExecutionEvent) []string {
	out := make([]string, 0, len(evs))
	for _, ev := range evs {
		if ev.StepID != "" {
			out = append(out, fmt.Sprintf("%s:%s", ev.EventType, ev.StepID))
		} else {
			out = append(out, string(ev.EventType))
		}
	}
	return out
}

func runPhase5(outDir string) error {
	ctx := context.Background()
	logFile := filepath.Join(outDir, "phase5_stderr.log")
	lf, err := os.Create(logFile)
	if err != nil {
		return err
	}
	origStderr := os.Stderr
	os.Stderr = lf
	defer func() {
		os.Stderr = origStderr
		_ = lf.Close()
	}()

	var results []Phase5Result
	dbCounter := 0
	freshDB := func(name string) string {
		dbCounter++
		p := filepath.Join(outDir, fmt.Sprintf("p5_%02d_%s.db", dbCounter, name))
		_ = os.Remove(p)
		_ = os.Remove(p + "-wal")
		_ = os.Remove(p + "-shm")
		return p
	}
	driveToTerminal := func(host *workflowhost.Host, id sdk.InstanceID, maxTicks int) sdk.WorkflowInstance {
		for i := 0; i < maxTicks; i++ {
			_ = host.Tick(ctx)
			st, err := host.Instance(ctx, id)
			if err == nil && (st.Status == "completed" || st.Status == "failed" || st.Status == "cancelled" || st.Status == "compensated" || st.Status == "compensation_failed") {
				return st
			}
		}
		st, _ := host.Instance(ctx, id)
		return st
	}

	// 5A. First, intermediate, and final operation failure (4-step chain)
	for _, failStep := range []string{"s0001", "s0002", "s0004"} {
		dbPath := freshDB("fail_" + failStep)
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.fail", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == failStep {
				return nil, errors.New("boom at " + failStep)
			}
			return map[string]any{"done": sc.StepID}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := buildSequentialDef("p5.fail4", "1.0.0", 4, "p5.fail")
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_, _, _, spans := rec.stats()
		_ = host.Close()

		wantCalls := map[string]int{"s0001": 1, "s0002": 2, "s0004": 4}[failStep]
		wfFail := countEventType(evs, "WorkflowFailed")
		wfComp := countEventType(evs, "WorkflowCompleted")
		ok := st.Status == "failed" && len(spans) == wantCalls && wfFail == 1 && wfComp == 0
		results = append(results, Phase5Result{
			ExperimentID: "P5-FAIL-" + failStep,
			Passed:       ok,
			Expected:     fmt.Sprintf("status=failed calls=%d (no downstream steps) WorkflowFailed=1", wantCalls),
			Observed:     fmt.Sprintf("status=%s calls=%d WorkflowFailed=%d WorkflowCompleted=%d", st.Status, len(spans), wfFail, wfComp),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5B. Transient failure followed by retry success (3 attempts, fail first 2)
	{
		dbPath := freshDB("retry_ok")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.flaky", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "a" && sc.Attempt < 3 {
				return nil, fmt.Errorf("transient error attempt %d", sc.Attempt)
			}
			return map[string]any{"recovered_attempt": sc.Attempt}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.retry_ok", Version: "1.0.0", Namespace: "stage3", Name: "retry_ok",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p5.flaky",
					Retry: &sdk.RetryPolicy{Attempts: 3, Backoff: "immediate"}},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p5.flaky"},
			},
			Transitions: []sdk.Transition{{From: "a", To: "b"}},
			InitialStep: "a", FinalSteps: []string{"b"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_, _, _, spans := rec.stats()
		_ = host.Close()
		var aAttempts []int
		for _, sp := range spans {
			if sp.StepID == "a" {
				aAttempts = append(aAttempts, sp.Attempt)
			}
		}
		ok := st.Status == "completed" && slices.Equal(aAttempts, []int{1, 2, 3}) && countEventType(evs, "WorkflowCompleted") == 1
		results = append(results, Phase5Result{
			ExperimentID: "P5-RETRY-SUCCESS",
			Passed:       ok,
			Expected:     "step a retries attempts [1,2,3], succeeds on 3, b completes",
			Observed:     fmt.Sprintf("status=%s a_attempts=%v total_calls=%d", st.Status, aAttempts, len(spans)),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5C. Retry exhaustion (3 attempts, always fail)
	{
		dbPath := freshDB("retry_exhaust")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.alwaysfail", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			return nil, errors.New("permanent error")
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.retry_ex", Version: "1.0.0", Namespace: "stage3", Name: "retry_ex",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p5.alwaysfail",
					Retry: &sdk.RetryPolicy{Attempts: 3, Backoff: "immediate"}},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p5.alwaysfail"},
			},
			Transitions: []sdk.Transition{{From: "a", To: "b"}},
			InitialStep: "a", FinalSteps: []string{"b"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_, _, _, spans := rec.stats()
		_ = host.Close()
		ok := st.Status == "failed" && len(spans) == 3 && countEventType(evs, "WorkflowFailed") == 1
		results = append(results, Phase5Result{
			ExperimentID: "P5-RETRY-EXHAUSTION",
			Passed:       ok,
			Expected:     "exactly 3 attempts on a, step b never runs, status=failed",
			Observed:     fmt.Sprintf("status=%s calls=%d WorkflowFailed=%d", st.Status, len(spans), countEventType(evs, "WorkflowFailed")),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5D. Native operation timeout (timeout=50ms, handler sleeps 200ms)
	{
		dbPath := freshDB("native_timeout")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.slow", rec, 200*time.Millisecond, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.timeout", Version: "1.0.0", Namespace: "stage3", Name: "timeout",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p5.slow", Timeout: "50ms"},
			},
			InitialStep: "a", FinalSteps: []string{"a"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		t0 := time.Now()
		st := driveToTerminal(host, id, 10)
		dt := durMS(time.Since(t0).Nanoseconds())
		evs, _ := host.Events(ctx, id)
		_ = host.Close()
		// Wait briefly to see whether the non-cooperative handler goroutine still finished in background
		time.Sleep(220 * time.Millisecond)
		_, _, bgCalls, _ := rec.stats()
		ok := st.Status == "failed" && countEventType(evs, "WorkflowFailed") == 1
		results = append(results, Phase5Result{
			ExperimentID: "P5-NATIVE-TIMEOUT",
			Passed:       ok,
			Expected:     "step fails with timeout around 50ms; document whether uncooperative goroutine continues past timeout",
			Observed:     fmt.Sprintf("status=%s settled_in=%.2fms handler_completed_after_wait=%d", st.Status, dt, bgCalls),
			Details:      map[string]any{"events": eventSummary(evs), "note": "native runner does not forcefully kill goroutines ignoring ctx"},
		})
	}

	// 5E. Cancellation during active execution
	{
		dbPath := freshDB("cancel_active")
		rec := newSpanRecorder()
		var hostRef *workflowhost.Host
		var instRef sdk.InstanceID
		h := makeRecordedHandler("p5.cancel", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "a" {
				_ = hostRef.Cancel(ctx, instRef, "cancel mid-flight", false)
			}
			return map[string]any{"step": sc.StepID}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		hostRef = host
		def := buildSequentialDef("p5.canactive", "1.0.0", 3, "p5.cancel")
		// rename ids for clarity
		def.Steps[0].ID, def.Steps[0].Name = "a", "a"
		def.Steps[1].ID, def.Steps[1].Name = "b", "b"
		def.Steps[2].ID, def.Steps[2].Name = "c", "c"
		def.Transitions = []sdk.Transition{{From: "a", To: "b"}, {From: "b", To: "c"}}
		def.InitialStep = "a"
		def.FinalSteps = []string{"c"}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		instRef = id
		st := driveToTerminal(host, id, 10)
		evs, _ := host.Events(ctx, id)
		_, _, calls, _ := rec.stats()
		_ = host.Close()
		ok := st.Status == "cancelled" && calls == 1 && countEventType(evs, "WorkflowCancelled") == 1
		results = append(results, Phase5Result{
			ExperimentID: "P5-CANCEL-DURING-ACTIVE",
			Passed:       ok,
			Expected:     "after step a calls Cancel, steps b and c do NOT execute; status=cancelled",
			Observed:     fmt.Sprintf("status=%s calls=%d events=%v", st.Status, calls, eventSummary(evs)),
		})
	}

	// 5F. on_error route execution
	{
		dbPath := freshDB("on_error")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.errroute", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "risky" {
				return nil, errors.New("primary failed")
			}
			return map[string]any{"handled_by": sc.StepID}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.onerror", Version: "1.0.0", Namespace: "stage3", Name: "onerror",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "risky", Name: "risky", Type: sdk.StepTypeNative, Handler: "p5.errroute"},
				{ID: "ok_end", Name: "ok_end", Type: sdk.StepTypeNative, Handler: "p5.errroute"},
				{ID: "recover", Name: "recover", Type: sdk.StepTypeNative, Handler: "p5.errroute"},
			},
			Transitions: []sdk.Transition{
				{From: "risky", To: "ok_end"},
				{From: "risky", To: "recover", OnError: true},
			},
			InitialStep: "risky", FinalSteps: []string{"ok_end", "recover"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 10)
		evs, _ := host.Events(ctx, id)
		_, _, _, spans := rec.stats()
		_ = host.Close()
		var executed []string
		for _, sp := range spans {
			executed = append(executed, sp.StepID)
		}
		ok := st.Status == "completed" && slices.Equal(executed, []string{"risky", "recover"})
		results = append(results, Phase5Result{
			ExperimentID: "P5-ON-ERROR-ROUTE",
			Passed:       ok,
			Expected:     "risky fails, ok_end skipped, recover runs, status=completed",
			Observed:     fmt.Sprintf("status=%s executed=%v", st.Status, executed),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5G. Compensation after partial completion (a, b, c succeed, d fails -> undo c, b, a in reverse)
	{
		dbPath := freshDB("comp_ok")
		rec := newSpanRecorder()
		var undoOrder []string
		var umu sync.Mutex
		fwd := makeRecordedHandler("p5.fwd", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "d" {
				return nil, errors.New("d failed")
			}
			return map[string]any{"val": sc.StepID}, nil
		})
		mkUndo := func(name string) sdk.StepHandler {
			return &fnHandler{id: "undo-" + name, fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
				umu.Lock()
				undoOrder = append(undoOrder, name)
				umu.Unlock()
				return sdk.StepResult{Outputs: map[string]any{"undone": name}}, nil
			}}
		}
		host, _ := workflowhost.Open(dbPath, fwd, mkUndo("a"), mkUndo("b"), mkUndo("c"), mkUndo("e"))
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.comp", Version: "1.0.0", Namespace: "stage3", Name: "comp",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "c", Name: "c", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "d", Name: "d", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "e", Name: "e", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
			},
			Transitions: []sdk.Transition{
				{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "d"}, {From: "d", To: "e"},
			},
			Compensation: makeCompPlan("a", "undo-a", "b", "undo-b", "c", "undo-c", "e", "undo-e"),
			InitialStep: "a", FinalSteps: []string{"e"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_ = host.Close()
		ok := st.Status == "compensated" && slices.Equal(undoOrder, []string{"c", "b", "a"})
		results = append(results, Phase5Result{
			ExperimentID: "P5-COMPENSATION-REVERSE-ORDER",
			Passed:       ok,
			Expected:     "undo runs [c, b, a], skips uncompleted e, status=compensated",
			Observed:     fmt.Sprintf("status=%s undo_order=%v", st.Status, undoOrder),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5H. Compensation failure (undo-b fails -> status=compensation_failed, undo-a not called)
	{
		dbPath := freshDB("comp_fail")
		rec := newSpanRecorder()
		var undoOrder []string
		var umu sync.Mutex
		fwd := makeRecordedHandler("p5.fwd", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "d" {
				return nil, errors.New("d failed")
			}
			return map[string]any{"val": sc.StepID}, nil
		})
		mkUndo := func(name string, fail bool) sdk.StepHandler {
			return &fnHandler{id: "undo-" + name, fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
				umu.Lock()
				undoOrder = append(undoOrder, name)
				umu.Unlock()
				if fail {
					return sdk.StepResult{}, errors.New("undo failed at " + name)
				}
				return sdk.StepResult{}, nil
			}}
		}
		host, _ := workflowhost.Open(dbPath, fwd, mkUndo("a", false), mkUndo("b", true), mkUndo("c", false))
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p5.compfail", Version: "1.0.0", Namespace: "stage3", Name: "compfail",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "c", Name: "c", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
				{ID: "d", Name: "d", Type: sdk.StepTypeNative, Handler: "p5.fwd"},
			},
			Transitions: []sdk.Transition{
				{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "d"},
			},
			Compensation: makeCompPlan("a", "undo-a", "b", "undo-b", "c", "undo-c"),
			InitialStep: "a", FinalSteps: []string{"d"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_ = host.Close()
		ok := st.Status == "compensation_failed" && slices.Equal(undoOrder, []string{"c", "b"})
		results = append(results, Phase5Result{
			ExperimentID: "P5-COMPENSATION-FAILURE",
			Passed:       ok,
			Expected:     "undo runs [c, b], stops on b failure without running a, status=compensation_failed",
			Observed:     fmt.Sprintf("status=%s undo_order=%v", st.Status, undoOrder),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5I. Failure in one parallel branch (4-arm fork, arm 2 fails, join must NOT run)
	{
		dbPath := freshDB("par_branch_fail")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p5.parfail", rec, 15*time.Millisecond, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.StepID == "a02_01" {
				return nil, errors.New("branch 2 failed")
			}
			return map[string]any{"ok": true}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := buildParallelForkDef("p5.par4", "1.0.0", 4, 1, "p5.parfail")
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		st := driveToTerminal(host, id, 15)
		evs, _ := host.Events(ctx, id)
		_, _, _, spans := rec.stats()
		_ = host.Close()
		joinRan := false
		for _, sp := range spans {
			if sp.StepID == "join" {
				joinRan = true
			}
		}
		ok := st.Status == "failed" && !joinRan && countEventType(evs, "WorkflowFailed") == 1
		results = append(results, Phase5Result{
			ExperimentID: "P5-PARALLEL-BRANCH-FAILURE",
			Passed:       ok,
			Expected:     "arm 2 fails, join never executes, exactly 1 WorkflowFailed",
			Observed:     fmt.Sprintf("status=%s join_ran=%v calls=%d wf_failed=%d", st.Status, joinRan, len(spans), countEventType(evs, "WorkflowFailed")),
			Details:      map[string]any{"events": eventSummary(evs)},
		})
	}

	// 5J. Mixed pass/fail isolation (10 failing + 10 succeeding instances in same engine)
	{
		dbPath := freshDB("mixed_isolation")
		rec := newSpanRecorder()
		failSet := make(map[string]bool)
		var fmu sync.Mutex
		h := makeRecordedHandler("p5.iso", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			fmu.Lock()
			sf := failSet[sc.InstanceID]
			fmu.Unlock()
			if sf && sc.StepID == "s0002" {
				return nil, errors.New("intentional failure")
			}
			return map[string]any{"ok": true}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := buildSequentialDef("p5.iso", "1.0.0", 3, "p5.iso")
		_ = host.Register(ctx, def)
		n := 20
		ids := make([]sdk.InstanceID, n)
		expectFail := make([]bool, n)
		for i := 0; i < n; i++ {
			expectFail[i] = (i%2 == 0)
			ids[i], _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"should_fail": expectFail[i]})
			fmu.Lock()
			failSet[string(ids[i])] = expectFail[i]
			fmu.Unlock()
		}
		for t := 0; t < 10; t++ {
			_ = host.Tick(ctx)
		}
		okPass, okFail, mismatches := 0, 0, 0
		for i, id := range ids {
			st, _ := host.Instance(ctx, id)
			if expectFail[i] && st.Status == "failed" {
				okFail++
			} else if !expectFail[i] && st.Status == "completed" {
				okPass++
			} else {
				mismatches++
			}
		}
		_ = host.Close()
		results = append(results, Phase5Result{
			ExperimentID: "P5-FAILURE-ISOLATION-MIXED-20",
			Passed:       mismatches == 0 && okPass == 10 && okFail == 10,
			Expected:     "10 failed + 10 completed with 0 cross-instance contamination",
			Observed:     fmt.Sprintf("completed=%d failed=%d mismatches=%d", okPass, okFail, mismatches),
		})
	}

	_ = lf.Close()
	payload := map[string]any{
		"phase":            "Phase 5 - Failure, Retry, Timeout and Compensation",
		"stderr_log_bytes": fileSize(logFile),
		"results":          results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase5_failures.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 5 done (%d experiments) -> %s\n", len(results), outPath)
	for _, r := range results {
		fmt.Fprintf(os.Stdout, "  %-34s pass=%-5v %s\n", r.ExperimentID, r.Passed, r.Observed)
	}
	return nil
}
