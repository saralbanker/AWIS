package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
	_ "modernc.org/sqlite"
)

type Phase6Result struct {
	ExperimentID string         `json:"experiment_id"`
	Passed       bool           `json:"passed"`
	Expected     string         `json:"expected"`
	Observed     string         `json:"observed"`
	RecoveryMS   float64        `json:"recovery_ms,omitempty"`
	DBIntegrity  string         `json:"db_integrity,omitempty"`
	Details      map[string]any `json:"details,omitempty"`
}

func checkSQLiteIntegrity(dbPath string) string {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return "open_error: " + err.Error()
	}
	defer db.Close()
	var res string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&res); err != nil {
		return "query_error: " + err.Error()
	}
	return res
}

func checkEventsMonotonic(evs []sdk.ExecutionEvent) bool {
	last := 0
	for _, ev := range evs {
		if ev.SequenceNum <= last {
			return false
		}
		last = ev.SequenceNum
	}
	return true
}

// Worker subprocess entry point for genuine SIGKILL tests.
func runPhase6Worker(scenario, dbPath, readyFile string) error {
	ctx := context.Background()
	switch scenario {
	case "mid-step":
		h := &fnHandler{id: "p6.step", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
			if sc.StepID == "s0002" {
				// Signal orchestrator that we are inside step 2, then hang awaiting SIGKILL
				_ = os.WriteFile(readyFile, []byte(sc.InstanceID), 0o644)
				time.Sleep(30 * time.Second)
			}
			return sdk.StepResult{Outputs: map[string]any{"done": sc.StepID}}, nil
		}}
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef("p6.midstep", "1.0.0", 4, "p6.step")
		_ = host.Register(ctx, def)
		_, _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		for i := 0; i < 5; i++ {
			_ = host.Tick(ctx)
		}
		_ = host.Close()
	case "mid-wait":
		h := &fnHandler{id: "p6.step", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
			return sdk.StepResult{Outputs: map[string]any{"done": sc.StepID}}, nil
		}}
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSignalWorkflowDef("p6.midwait", "1.0.0", "approve", "10m", "fail", "p6.step")
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		_ = host.Tick(ctx)
		_ = host.Tick(ctx)
		st, _ := host.Instance(ctx, id)
		if st.Status == "waiting" {
			_ = os.WriteFile(readyFile, []byte(id), 0o644)
			time.Sleep(30 * time.Second)
		}
		_ = host.Close()
	case "mid-comp":
		fwd := &fnHandler{id: "p6.fwd", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
			if sc.StepID == "d" {
				return sdk.StepResult{}, errors.New("boom at d")
			}
			return sdk.StepResult{Outputs: map[string]any{"ok": sc.StepID}}, nil
		}}
		mkUndo := func(name string) sdk.StepHandler {
			return &fnHandler{id: "undo-" + name, fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
				if name == "b" {
					_ = os.WriteFile(readyFile, []byte(sc.InstanceID), 0o644)
					time.Sleep(30 * time.Second)
				}
				return sdk.StepResult{}, nil
			}}
		}
		host, err := workflowhost.Open(dbPath, fwd, mkUndo("a"), mkUndo("b"), mkUndo("c"))
		if err != nil {
			return err
		}
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p6.midcomp", Version: "1.0.0", Namespace: "stage3", Name: "midcomp",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p6.fwd"},
				{ID: "b", Name: "b", Type: sdk.StepTypeNative, Handler: "p6.fwd"},
				{ID: "c", Name: "c", Type: sdk.StepTypeNative, Handler: "p6.fwd"},
				{ID: "d", Name: "d", Type: sdk.StepTypeNative, Handler: "p6.fwd"},
			},
			Transitions: []sdk.Transition{
				{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "d"},
			},
			Compensation: makeCompPlan("a", "undo-a", "b", "undo-b", "c", "undo-c"),
			InitialStep: "a", FinalSteps: []string{"d"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		_, _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		for i := 0; i < 6; i++ {
			_ = host.Tick(ctx)
		}
		_ = host.Close()
	}
	return nil
}

func spawnAndKill(selfBin, scenario, dbPath, readyFile string) (sdk.InstanceID, error) {
	_ = os.Remove(readyFile)
	cmd := exec.Command(selfBin, "phase6-worker", scenario, dbPath, readyFile)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(readyFile); err == nil && len(b) > 0 {
			_ = cmd.Process.Signal(syscall.SIGKILL)
			_, _ = cmd.Process.Wait()
			return sdk.InstanceID(strings.TrimSpace(string(b))), nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
	return "", fmt.Errorf("worker %s never reached ready checkpoint", scenario)
}

func runPhase6(outDir string) error {
	ctx := context.Background()
	selfBin, err := os.Executable()
	if err != nil {
		return err
	}
	logFile := filepath.Join(outDir, "phase6_stderr.log")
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

	var results []Phase6Result

	// 6A. Clean shutdown & reopen between operations
	{
		dbPath := filepath.Join(outDir, "p6_clean_restart.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p6.clean", rec, 0, nil)
		host, _ := workflowhost.Open(dbPath, h)
		def := buildSequentialDef("p6.clean4", "1.0.0", 4, "p6.clean")
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		_ = host.Tick(ctx) // s0001
		_ = host.Tick(ctx) // s0002
		midSt, _ := host.Instance(ctx, id)
		_ = host.Close()

		tRec := time.Now()
		host, _ = workflowhost.Open(dbPath, h)
		for i := 0; i < 6; i++ {
			_ = host.Tick(ctx)
		}
		endSt, _ := host.Instance(ctx, id)
		evs, _ := host.Events(ctx, id)
		recMS := durMS(time.Since(tRec).Nanoseconds())
		_ = host.Close()
		integ := checkSQLiteIntegrity(dbPath)
		_, _, _, spans := rec.stats()
		ok := midSt.Status == "running" && endSt.Status == "completed" && len(spans) == 4 && checkEventsMonotonic(evs) && integ == "ok"
		results = append(results, Phase6Result{
			ExperimentID: "P6-CLEAN-RESTART-BETWEEN-OPS",
			Passed:       ok,
			Expected:     "resumes from s0003 after close/reopen, exactly 4 executions, monotonic events, integrity=ok",
			Observed:     fmt.Sprintf("mid=%s end=%s calls=%d events=%d monotonic=%v recovery=%.2fms integrity=%s", midSt.Status, endSt.Status, len(spans), len(evs), checkEventsMonotonic(evs), recMS, integ),
			RecoveryMS:   recMS,
			DBIntegrity:  integ,
		})
	}

	// 6B. Genuine SIGKILL mid-step (RC-1 worker_crash settlement expected)
	{
		dbPath := filepath.Join(outDir, "p6_sigkill_midstep.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		ready := filepath.Join(outDir, "p6_midstep.ready")
		id, err := spawnAndKill(selfBin, "mid-step", dbPath, ready)
		if err != nil {
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-STEP", Passed: false, Observed: err.Error(),
			})
		} else {
			tRec := time.Now()
			rec := newSpanRecorder()
			h := makeRecordedHandler("p6.step", rec, 0, nil)
			host, err := workflowhost.Open(dbPath, h)
			if err != nil {
				return err
			}
			for i := 0; i < 6; i++ {
				_ = host.Tick(ctx)
			}
			st, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			recMS := durMS(time.Since(tRec).Nanoseconds())
			_ = host.Close()
			integ := checkSQLiteIntegrity(dbPath)
			_, _, callsAfterRestart, _ := rec.stats()
			hasWorkerCrash := false
			for _, ev := range evs {
				if strings.Contains(string(ev.Payload), "worker_crash") {
					hasWorkerCrash = true
				}
			}
			// Contract: StepStarted without outcome after SIGKILL is settled as worker_crash (fail), NOT silently re-run
			ok := st.Status == "failed" && hasWorkerCrash && callsAfterRestart == 0 && checkEventsMonotonic(evs) && integ == "ok"
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-STEP",
				Passed:       ok,
				Expected:     "in-flight StepStarted settled as worker_crash (status=failed), 0 duplicate re-executions, integrity=ok",
				Observed:     fmt.Sprintf("status=%s worker_crash=%v calls_after_restart=%d events=%d recovery=%.2fms integrity=%s", st.Status, hasWorkerCrash, callsAfterRestart, len(evs), recMS, integ),
				RecoveryMS:   recMS,
				DBIntegrity:  integ,
			})
		}
	}

	// 6C. Genuine SIGKILL while waiting on signal + reopen + deliver signal
	{
		dbPath := filepath.Join(outDir, "p6_sigkill_midwait.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		ready := filepath.Join(outDir, "p6_midwait.ready")
		id, err := spawnAndKill(selfBin, "mid-wait", dbPath, ready)
		if err != nil {
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-WAIT", Passed: false, Observed: err.Error(),
			})
		} else {
			tRec := time.Now()
			rec := newSpanRecorder()
			h := makeRecordedHandler("p6.step", rec, 0, nil)
			host, err := workflowhost.Open(dbPath, h)
			if err != nil {
				return err
			}
			reopenSt, _ := host.Instance(ctx, id)
			_ = host.Signal(ctx, id, "approve", map[string]any{"ok": "yes"})
			for i := 0; i < 6; i++ {
				_ = host.Tick(ctx)
			}
			finalSt, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			recMS := durMS(time.Since(tRec).Nanoseconds())
			_ = host.Close()
			integ := checkSQLiteIntegrity(dbPath)
			ok := reopenSt.Status == "waiting" && finalSt.Status == "completed" && checkEventsMonotonic(evs) && integ == "ok"
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-WAIT",
				Passed:       ok,
				Expected:     "wait survives SIGKILL; signal after restart resumes instance to completed, integrity=ok",
				Observed:     fmt.Sprintf("reopen=%s final=%s events=%d recovery=%.2fms integrity=%s", reopenSt.Status, finalSt.Status, len(evs), recMS, integ),
				RecoveryMS:   recMS,
				DBIntegrity:  integ,
			})
		}
	}

	// 6D. Genuine SIGKILL mid-compensation (undo-b started, no done marker -> MUST REFUSE automatic replay!)
	{
		dbPath := filepath.Join(outDir, "p6_sigkill_midcomp.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		ready := filepath.Join(outDir, "p6_midcomp.ready")
		id, err := spawnAndKill(selfBin, "mid-comp", dbPath, ready)
		if err != nil {
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-COMPENSATION", Passed: false, Observed: err.Error(),
			})
		} else {
			tRec := time.Now()
			undoReplayed := 0
			mkUndo := func(name string) sdk.StepHandler {
				return &fnHandler{id: "undo-" + name, fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
					undoReplayed++
					return sdk.StepResult{}, nil
				}}
			}
			fwd := &fnHandler{id: "p6.fwd", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
				return sdk.StepResult{}, nil
			}}
			host, err := workflowhost.Open(dbPath, fwd, mkUndo("a"), mkUndo("b"), mkUndo("c"))
			if err != nil {
				return err
			}
			for i := 0; i < 4; i++ {
				_ = host.Tick(ctx)
			}
			st, _ := host.Instance(ctx, id)
			evs, _ := host.Events(ctx, id)
			recMS := durMS(time.Since(tRec).Nanoseconds())
			_ = host.Close()
			integ := checkSQLiteIntegrity(dbPath)
			hasRecoveryStopped := false
			for _, ev := range evs {
				if strings.Contains(string(ev.Payload), "recovery_stopped") {
					hasRecoveryStopped = true
				}
			}
			// Safety refusal contract: unknown undo outcome MUST emit recovery_stopped -> compensation_failed, NOT replay undo-b!
			ok := st.Status == "compensation_failed" && hasRecoveryStopped && undoReplayed == 0 && integ == "ok"
			results = append(results, Phase6Result{
				ExperimentID: "P6-SIGKILL-MID-COMPENSATION-REFUSAL",
				Passed:       ok,
				Expected:     "safety refusal: unknown undo-b outcome emits recovery_stopped (compensation_failed), 0 unsafe undo replays",
				Observed:     fmt.Sprintf("status=%s recovery_stopped=%v undo_replayed=%d recovery=%.2fms integrity=%s", st.Status, hasRecoveryStopped, undoReplayed, recMS, integ),
				RecoveryMS:   recMS,
				DBIntegrity:  integ,
			})
		}
	}

	// 6E. Restart around retry boundary (attempt 1 fails with retry backoff, close & reopen, attempt 2 succeeds)
	{
		dbPath := filepath.Join(outDir, "p6_retry_restart.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p6.retry", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			if sc.Attempt == 1 {
				return nil, errors.New("fail attempt 1")
			}
			return map[string]any{"ok_attempt": sc.Attempt}, nil
		})
		host, _ := workflowhost.Open(dbPath, h)
		def := sdk.WorkflowDefinition{
			SchemaVersion: 1, ID: "p6.retry", Version: "1.0.0", Namespace: "stage3", Name: "retry",
			Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
			Steps: []sdk.Step{
				{ID: "a", Name: "a", Type: sdk.StepTypeNative, Handler: "p6.retry",
					Retry: &sdk.RetryPolicy{Attempts: 3, Backoff: "linear", InitialDelay: "50ms", MaxDelay: "200ms"}},
			},
			InitialStep: "a", FinalSteps: []string{"a"}, Metadata: map[string]any{},
		}
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		_ = host.Tick(ctx) // attempt 1 fails, retry scheduled
		midSt, _ := host.Instance(ctx, id)
		_ = host.Close()

		time.Sleep(80 * time.Millisecond)
		tRec := time.Now()
		host, _ = workflowhost.Open(dbPath, h)
		for i := 0; i < 6; i++ {
			_ = host.Tick(ctx)
		}
		endSt, _ := host.Instance(ctx, id)
		evs, _ := host.Events(ctx, id)
		recMS := durMS(time.Since(tRec).Nanoseconds())
		_ = host.Close()
		integ := checkSQLiteIntegrity(dbPath)
		_, _, _, spans := rec.stats()
		ok := midSt.Status == "running" && endSt.Status == "completed" && len(spans) == 2 && spans[1].Attempt == 2 && checkEventsMonotonic(evs) && integ == "ok"
		results = append(results, Phase6Result{
			ExperimentID: "P6-RESTART-AROUND-RETRY",
			Passed:       ok,
			Expected:     "hydrate reconstructs retry schedule across restart; attempt 2 runs and completes",
			Observed:     fmt.Sprintf("mid=%s end=%s calls=%d attempt2=%d recovery=%.2fms integrity=%s", midSt.Status, endSt.Status, len(spans), spans[len(spans)-1].Attempt, recMS, integ),
			RecoveryMS:   recMS,
			DBIntegrity:  integ,
		})
	}

	// 6F. Restart with multiple retained workflow versions (1.0.0 & 2.0.0 pinned across restart)
	{
		dbPath := filepath.Join(outDir, "p6_versions.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h1 := makeRecordedHandler("p6.v1", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			return map[string]any{"ver": "1.0.0"}, nil
		})
		h2 := makeRecordedHandler("p6.v2", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
			return map[string]any{"ver": "2.0.0"}, nil
		})
		host, _ := workflowhost.Open(dbPath, h1, h2)
		d1 := buildSequentialDef("p6.multi", "1.0.0", 3, "p6.v1")
		d2 := buildSequentialDef("p6.multi", "2.0.0", 3, "p6.v2")
		_ = host.Register(ctx, d1)
		_ = host.Register(ctx, d2)
		id1, _ := host.Submit(ctx, d1.Namespace, d1.ID, d1.Version, nil)
		id2, _ := host.Submit(ctx, d2.Namespace, d2.ID, d2.Version, nil)
		_ = host.Tick(ctx) // s0001 both versions
		_ = host.Close()

		tRec := time.Now()
		host, _ = workflowhost.Open(dbPath, h1, h2)
		for i := 0; i < 6; i++ {
			_ = host.Tick(ctx)
		}
		st1, _ := host.Instance(ctx, id1)
		st2, _ := host.Instance(ctx, id2)
		recMS := durMS(time.Since(tRec).Nanoseconds())
		_ = host.Close()
		integ := checkSQLiteIntegrity(dbPath)
		v1out, _ := st1.Variables["s0003"].(map[string]any)
		v2out, _ := st2.Variables["s0003"].(map[string]any)
		ok := st1.Status == "completed" && st2.Status == "completed" &&
			st1.DefinitionVersion == "1.0.0" && st2.DefinitionVersion == "2.0.0" &&
			v1out["ver"] == "1.0.0" && v2out["ver"] == "2.0.0" && integ == "ok"
		results = append(results, Phase6Result{
			ExperimentID: "P6-RESTART-MULTI-VERSION",
			Passed:       ok,
			Expected:     "in-flight v1.0.0 and v2.0.0 stay pinned to their exact definitions and handlers across restart",
			Observed:     fmt.Sprintf("v1=(%s,%v,%s) v2=(%s,%v,%s) recovery=%.2fms integrity=%s", st1.DefinitionVersion, v1out["ver"], st1.Status, st2.DefinitionVersion, v2out["ver"], st2.Status, recMS, integ),
			RecoveryMS:   recMS,
			DBIntegrity:  integ,
		})
	}

	// 6G. Repeated restart loop across a 16-step sequential workflow (restart between every step!)
	{
		dbPath := filepath.Join(outDir, "p6_repeated_restart_16.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p6.rep", rec, 0, nil)
		def := buildSequentialDef("p6.rep16", "1.0.0", 16, "p6.rep")
		host, _ := workflowhost.Open(dbPath, h)
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		_ = host.Close()

		tAll := time.Now()
		restarts := 0
		var endSt sdk.WorkflowInstance
		for i := 0; i < 20; i++ {
			host, _ = workflowhost.Open(dbPath, h)
			restarts++
			_ = host.Tick(ctx)
			endSt, _ = host.Instance(ctx, id)
			_ = host.Close()
			if endSt.Status == "completed" {
				break
			}
		}
		totalMS := durMS(time.Since(tAll).Nanoseconds())
		integ := checkSQLiteIntegrity(dbPath)
		_, _, calls, _ := rec.stats()
		ok := endSt.Status == "completed" && calls == 16 && integ == "ok"
		results = append(results, Phase6Result{
			ExperimentID: "P6-REPEATED-RESTART-16-STEPS",
			Passed:       ok,
			Expected:     "16-step workflow completes across 16 consecutive restarts with exactly 16 step executions",
			Observed:     fmt.Sprintf("status=%s restarts=%d calls=%d total=%.2fms integrity=%s", endSt.Status, restarts, calls, totalMS, integ),
			RecoveryMS:   totalMS,
			DBIntegrity:  integ,
		})
	}

	_ = lf.Close()
	payload := map[string]any{
		"phase":            "Phase 6 - Persistence, Crash and Restart Recovery",
		"stderr_log_bytes": fileSize(logFile),
		"results":          results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase6_recovery.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 6 done (%d experiments) -> %s\n", len(results), outPath)
	for _, r := range results {
		fmt.Fprintf(os.Stdout, "  %-38s pass=%-5v %s\n", r.ExperimentID, r.Passed, r.Observed)
	}
	return nil
}
