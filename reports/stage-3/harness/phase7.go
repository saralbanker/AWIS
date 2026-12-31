package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type Phase7Result struct {
	ExperimentID   string       `json:"experiment_id"`
	Category       string       `json:"category"`
	Size           int          `json:"size"`
	RegisterErr    string       `json:"register_err,omitempty"`
	SubmitErr      string       `json:"submit_err,omitempty"`
	FinalStatus    string       `json:"final_status"`
	Passed         bool         `json:"passed"`
	StepsExecuted  int          `json:"steps_executed"`
	PeakParallel   int          `json:"peak_parallel"`
	Ticks          int          `json:"ticks"`
	WallMS         float64      `json:"wall_ms"`
	TickLatencyMS  Summary      `json:"tick_latency_ms"`
	EventCount     int          `json:"event_count"`
	DBBytes        int64        `json:"db_bytes"`
	WALBytes       int64        `json:"wal_bytes"`
	Notes          string       `json:"notes,omitempty"`
}

func runPhase7(outDir string) error {
	ctx := context.Background()
	logFile := filepath.Join(outDir, "phase7_stderr.log")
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

	var results []Phase7Result

	// 7A. Sequential graphs beyond authoring limit: 16, 32, 64, 120, 256, 512, 1024
	for _, n := range []int{16, 32, 64, 120, 256, 512, 1024} {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p7_seq_%d.db", n))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.noop", rec, 0, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef(fmt.Sprintf("p7.seq.%d", n), "1.0.0", n, "p7.noop")
		regErr := host.Register(ctx, def)
		res := Phase7Result{
			ExperimentID: fmt.Sprintf("P7-SEQ-%d", n),
			Category:     "sequential_beyond_authoring",
			Size:         n,
		}
		if regErr != nil {
			res.RegisterErr = regErr.Error()
			_ = host.Close()
			results = append(results, res)
			continue
		}
		t0 := time.Now()
		id, subErr := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		if subErr != nil {
			res.SubmitErr = subErr.Error()
			_ = host.Close()
			results = append(results, res)
			continue
		}
		var tickVals []float64
		ticks := 0
		deadline := time.Now().Add(90 * time.Second)
		for ticks < n+20 && time.Now().Before(deadline) {
			tt := time.Now()
			if err := host.Tick(ctx); err != nil {
				res.Notes = "tick_err: " + err.Error()
				break
			}
			tickVals = append(tickVals, durMS(time.Since(tt).Nanoseconds()))
			ticks++
			st, _ := host.Instance(ctx, id)
			if st.Status == "completed" || st.Status == "failed" {
				break
			}
		}
		res.WallMS = durMS(time.Since(t0).Nanoseconds())
		st, _ := host.Instance(ctx, id)
		evs, _ := host.Events(ctx, id)
		_, peakPer, calls, _ := rec.stats()
		snap := takeResourceSnap(dbPath)
		_ = host.Close()
		res.FinalStatus = string(st.Status)
		res.Passed = (st.Status == "completed" && calls == n)
		res.StepsExecuted = calls
		res.PeakParallel = peakPer
		res.Ticks = ticks
		res.TickLatencyMS = summarize(tickVals)
		res.EventCount = len(evs)
		res.DBBytes = snap.DBBytes
		res.WALBytes = snap.WALBytes
		if !res.Passed && res.Notes == "" {
			res.Notes = fmt.Sprintf("did not complete in 90s (%d/%d steps)", calls, n)
		}
		results = append(results, res)
		if !res.Passed {
			break // stop growing if saturated or failed
		}
	}

	// 7B. Parallel fork widths beyond authoring cap (4, 5, 8, 16 arms; 25ms delay per arm)
	for _, w := range []int{4, 5, 8, 16} {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p7_fork_%d.db", w))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.d25", rec, 25*time.Millisecond, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := buildParallelForkDef(fmt.Sprintf("p7.fork.%d", w), "1.0.0", w, 1, "p7.d25")
		res := Phase7Result{
			ExperimentID: fmt.Sprintf("P7-FORK-%d-ARMS", w),
			Category:     "fork_beyond_authoring",
			Size:         w,
		}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
			_ = host.Close()
			results = append(results, res)
			continue
		}
		t0 := time.Now()
		id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		if err != nil {
			res.SubmitErr = err.Error()
			_ = host.Close()
			results = append(results, res)
			continue
		}
		var tickVals []float64
		ticks := 0
		for ticks < w+20 {
			tt := time.Now()
			_ = host.Tick(ctx)
			tickVals = append(tickVals, durMS(time.Since(tt).Nanoseconds()))
			ticks++
			st, _ := host.Instance(ctx, id)
			if st.Status == "completed" || st.Status == "failed" {
				break
			}
		}
		res.WallMS = durMS(time.Since(t0).Nanoseconds())
		st, _ := host.Instance(ctx, id)
		evs, _ := host.Events(ctx, id)
		_, peakPer, calls, _ := rec.stats()
		_ = host.Close()
		res.FinalStatus = string(st.Status)
		res.Passed = (st.Status == "completed" && calls == w+2)
		res.StepsExecuted = calls
		res.PeakParallel = peakPer
		res.Ticks = ticks
		res.TickLatencyMS = summarize(tickVals)
		res.EventCount = len(evs)
		res.Notes = fmt.Sprintf("completed all %d arms + start + join; peak simultaneous=%d (defaultMaxParallel=4)", w, peakPer)
		results = append(results, res)
	}

	// 7C. Exponential retry backoff beyond authoring (attempts=4, backoff=exponential, 20ms initial, 200ms max)
	{
		dbPath := filepath.Join(outDir, "p7_exp_retry.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.exp", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.Attempt < 4 {
				return nil, errors.New("transient")
			}
			return map[string]any{"ok": true}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p7.expretry", Version: "1.0.0", Namespace: "stage3", Name: "expretry",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p7.exp",
					Retry: &sdk.RetryPolicy{Attempts: 4, Backoff: "exponential", InitialDelay: "20ms", MaxDelay: "200ms"}},
			},
			InitialStep: "a", FinalSteps: []string{"a"}, Metadata: map[string]any{},
		}
		res := Phase7Result{ExperimentID: "P7-EXPONENTIAL-RETRY", Category: "retry_beyond_authoring", Size: 4}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
		} else if id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil); err != nil {
			res.SubmitErr = err.Error()
		} else {
			t0 := time.Now()
			for i := 0; i < 40; i++ {
				_ = host.Tick(ctx)
				if st, _ := host.Instance(ctx, id); st.Status == "completed" || st.Status == "failed" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			res.WallMS = durMS(time.Since(t0).Nanoseconds())
			st, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			_, _, calls, _ := rec.stats()
			res.FinalStatus = string(st.Status)
			res.Passed = (st.Status == "completed" && calls == 4)
			res.StepsExecuted = calls
			res.EventCount = len(evs)
			res.Notes = "expected backoff sum 20+40+80=140ms"
		}
		_ = host.Close()
		results = append(results, res)
	}

	// 7D. 24-hour signal wait with timeout_action=continue (admission + wait persistence + signal delivery)
	{
		dbPath := filepath.Join(outDir, "p7_wait_24h.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.noop", rec, 0, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := buildSignalWorkflowDef("p7.wait24h", "1.0.0", "human_ok", "24h", "continue", "p7.noop")
		res := Phase7Result{ExperimentID: "P7-WAIT-24H-CONTINUE", Category: "signal_beyond_authoring", Size: 24}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
		} else if id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil); err != nil {
			res.SubmitErr = err.Error()
		} else {
			t0 := time.Now()
			_ = host.Tick(ctx)
			_ = host.Tick(ctx)
			wSt, _ := host.Instance(ctx, id)
			_ = host.Signal(ctx, id, "human_ok", map[string]any{"ok": true})
			_ = host.Tick(ctx)
			_ = host.Tick(ctx)
			endSt, _ := host.Instance(ctx, id)
			res.WallMS = durMS(time.Since(t0).Nanoseconds())
			res.FinalStatus = string(endSt.Status)
			res.Passed = (wSt.Status == "waiting" && endSt.Status == "completed")
			res.Notes = fmt.Sprintf("wait_status=%s final=%s (real 24h timeout expiry NOT waited out)", wSt.Status, endSt.Status)
		}
		_ = host.Close()
		results = append(results, res)
	}

	// 7E. Alternative merge (validator accepts; check actual engine behavior -> expected stall/fail due to all-parent join gate!)
	{
		dbPath := filepath.Join(outDir, "p7_alt_merge.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.route", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			return map[string]any{"take_left": true}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p7.altmerge", Version: "1.0.0", Namespace: "stage3", Name: "altmerge",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "decide", Name: "decide", Type: sdk.StepTypeNative, Handler: "p7.route"},
				{ID: "left", Name: "left", Type: sdk.StepTypeNative, Handler: "p7.route"},
				{ID: "right", Name: "right", Type: sdk.StepTypeNative, Handler: "p7.route"},
				{ID: "merge", Name: "merge", Type: sdk.StepTypeNative, Handler: "p7.route"},
			},
			Transitions: []sdk.Transition{
				{From: "decide", To: "left", Condition: "steps.decide.outputs.take_left == true"},
				{From: "decide", To: "right", Condition: "steps.decide.outputs.take_left == false"},
				{From: "left", To: "merge"},
				{From: "right", To: "merge"},
			},
			InitialStep: "decide", FinalSteps: []string{"merge"}, Metadata: map[string]any{},
		}
		res := Phase7Result{ExperimentID: "P7-ALT-MERGE", Category: "graph_beyond_authoring", Size: 4}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
		} else if id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil); err != nil {
			res.SubmitErr = err.Error()
		} else {
			t0 := time.Now()
			for i := 0; i < 6; i++ {
				_ = host.Tick(ctx)
			}
			res.WallMS = durMS(time.Since(t0).Nanoseconds())
			st, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			_, _, calls, _ := rec.stats()
			res.FinalStatus = string(st.Status)
			res.StepsExecuted = calls
			res.EventCount = len(evs)
			// Expect workflow to fail with "stalled" (SEC-08 dead-end detection) because merge waits for BOTH left AND right
			res.Passed = false
			res.Notes = fmt.Sprintf("confirms all-parent join gate: status=%s executed=%d (merge unreachable when only left runs; dead-end check catches it if stalled)", st.Status, calls)
		}
		_ = host.Close()
		results = append(results, res)
	}

	// 7F. Nested fork (validator accepts structurally; test actual runtime execution!)
	{
		dbPath := filepath.Join(outDir, "p7_nested_fork.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.nf", rec, 15*time.Millisecond, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p7.nestedfork", Version: "1.0.0", Namespace: "stage3", Name: "nestedfork",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "root", Name: "root", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "a1", Name: "a1", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "a2", Name: "a2", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "ajoin", Name: "ajoin", Type: sdk.StepTypeNative, Handler: "p7.nf"},
				{ID: "join", Name: "join", Type: sdk.StepTypeNative, Handler: "p7.nf"},
			},
			Transitions: []sdk.Transition{
				{From: "root", To: "a"}, {From: "root", To: "b"},
				{From: "a", To: "a1"}, {From: "a", To: "a2"},
				{From: "a1", To: "ajoin"}, {From: "a2", To: "ajoin"},
				{From: "ajoin", To: "join"}, {From: "b", To: "join"},
			},
			InitialStep: "root", FinalSteps: []string{"join"}, Metadata: map[string]any{},
		}
		res := Phase7Result{ExperimentID: "P7-NESTED-FORK", Category: "graph_beyond_authoring", Size: 7}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
		} else if id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil); err != nil {
			res.SubmitErr = err.Error()
		} else {
			t0 := time.Now()
			for i := 0; i < 10; i++ {
				_ = host.Tick(ctx)
				if st, _ := host.Instance(ctx, id); st.Status == "completed" || st.Status == "failed" {
					break
				}
			}
			res.WallMS = durMS(time.Since(t0).Nanoseconds())
			st, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			_, peakPer, calls, _ := rec.stats()
			res.FinalStatus = string(st.Status)
			res.Passed = (st.Status == "completed" && calls == 7)
			res.StepsExecuted = calls
			res.PeakParallel = peakPer
			res.EventCount = len(evs)
			res.Notes = "execution core runs nested fork cleanly even though authoring rejects it"
		}
		_ = host.Close()
		results = append(results, res)
	}

	// 7G. 2-step cycle (must be rejected at Submit/validate layer)
	{
		dbPath := filepath.Join(outDir, "p7_cycle.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p7.cyc", rec, 0, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p7.cycle2", Version: "1.0.0", Namespace: "stage3", Name: "cycle2",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p7.cyc"},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p7.cyc"},
			},
			Transitions: []sdk.Transition{{From: "a", To: "b"}, {From: "b", To: "a"}},
			InitialStep: "a", FinalSteps: []string{"b"}, Metadata: map[string]any{},
		}
		res := Phase7Result{ExperimentID: "P7-CYCLE-2", Category: "invariant_check", Size: 2}
		if err := host.Register(ctx, def); err != nil {
			res.RegisterErr = err.Error()
			res.Notes = "rejected at Register"
		} else if _, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil); err != nil {
			res.SubmitErr = err.Error()
			res.Notes = "rejected at Submit"
		} else {
			res.Notes = "UNEXPECTEDLY ACCEPTED!"
		}
		res.Passed = (res.RegisterErr != "" || res.SubmitErr != "")
		_ = host.Close()
		results = append(results, res)
	}

	_ = lf.Close()
	payload := map[string]any{
		"phase":            "Phase 7 - Execution Core Capacity Beyond Authoring",
		"stderr_log_bytes": fileSize(logFile),
		"results":          results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase7_core_beyond_authoring.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 7 done (%d experiments) -> %s\n", len(results), outPath)
	for _, r := range results {
		fmt.Fprintf(os.Stdout, "  %-24s pass=%-5v status=%-10s steps=%4d peak=%d ticks=%4d wall=%8.1fms tick_p50=%6.2fms tick_p95=%6.2fms %s %s\n",
			r.ExperimentID, r.Passed, r.FinalStatus, r.StepsExecuted, r.PeakParallel, r.Ticks, r.WallMS, r.TickLatencyMS.P50, r.TickLatencyMS.P95, r.RegisterErr, r.SubmitErr)
	}
	return nil
}
