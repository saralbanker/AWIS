package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type Phase4Result struct {
	ExperimentID   string         `json:"experiment_id"`
	Passed         bool           `json:"passed"`
	Expected       string         `json:"expected"`
	Observed       string         `json:"observed"`
	Metrics        map[string]any `json:"metrics,omitempty"`
	ResourceBefore ResourceSnap   `json:"resource_before"`
	ResourceAfter  ResourceSnap   `json:"resource_after"`
}

func runPhase4(outDir string) error {
	ctx := context.Background()
	logFile := filepath.Join(outDir, "phase4_stderr.log")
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

	var results []Phase4Result

	// 4A. Impact of 0, 1, 100, 500 waiting instances on active workflow latency & idle tick cost
	for _, wCount := range []int{0, 1, 100, 500} {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p4_wait_impact_%d.db", wCount))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p4.noop", rec, 0, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		wDef := buildSignalWorkflowDef("p4.wait", "1.0.0", "approve", "10m", "fail", "p4.noop")
		aDef := buildSequentialDef("p4.active", "1.0.0", 4, "p4.noop")
		_ = host.Register(ctx, wDef)
		_ = host.Register(ctx, aDef)

		rb := takeResourceSnap(dbPath)
		// Park wCount instances in waiting state
		for i := 0; i < wCount; i++ {
			_, _ = host.Submit(ctx, wDef.Namespace, wDef.ID, wDef.Version, map[string]any{"w": i})
		}
		for t := 0; t < 3 && wCount > 0; t++ {
			_ = host.Tick(ctx)
		}
		rParked := takeResourceSnap(dbPath)

		// Measure 30 idle ticks with wCount parked
		var idleTicks []float64
		for i := 0; i < 30; i++ {
			tt := time.Now()
			_ = host.Tick(ctx)
			idleTicks = append(idleTicks, durMS(time.Since(tt).Nanoseconds()))
		}

		// Measure 30 active 4-step workflows while wCount stay parked
		var activeLats []float64
		activeOK := 0
		for i := 0; i < 30; i++ {
			ts := time.Now()
			id, err := host.Submit(ctx, aDef.Namespace, aDef.ID, aDef.Version, map[string]any{"a": i})
			if err != nil {
				continue
			}
			for k := 0; k < 10; k++ {
				_ = host.Tick(ctx)
				if st, err := host.Instance(ctx, id); err == nil && st.Status == "completed" {
					activeOK++
					activeLats = append(activeLats, durMS(time.Since(ts).Nanoseconds()))
					break
				}
			}
		}
		ra := takeResourceSnap(dbPath)
		_ = host.Close()

		results = append(results, Phase4Result{
			ExperimentID: fmt.Sprintf("P4-WAIT-IMPACT-%d", wCount),
			Passed:       activeOK == 30,
			Expected:     "30/30 active workflows complete cleanly without being blocked by waiting instances",
			Observed:     fmt.Sprintf("%d/30 completed; idle tick p50=%.3fms p95=%.3fms; active e2e p50=%.3fms p95=%.3fms", activeOK, summarize(idleTicks).P50, summarize(idleTicks).P95, summarize(activeLats).P50, summarize(activeLats).P95),
			Metrics: map[string]any{
				"waiting_instances": wCount,
				"idle_tick_ms":      summarize(idleTicks),
				"active_e2e_ms":     summarize(activeLats),
				"db_bytes_parked":   rParked.DBBytes,
				"wal_bytes_parked":  rParked.WALBytes,
				"rss_delta_bytes":   ra.RSSBytes - rb.RSSBytes,
			},
			ResourceBefore: rb,
			ResourceAfter:  ra,
		})
	}

	// 4B. Signal delivery burst (100 waiting instances signaled back-to-back)
	{
		dbPath := filepath.Join(outDir, "p4_signal_burst.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		host, err := workflowhost.Open(dbPath, makeRecordedHandler("p4.noop", rec, 0, nil))
		if err != nil {
			return err
		}
		wDef := buildSignalWorkflowDef("p4.burst", "1.0.0", "go", "5m", "fail", "p4.noop")
		_ = host.Register(ctx, wDef)
		n := 100
		ids := make([]sdk.InstanceID, n)
		for i := 0; i < n; i++ {
			ids[i], _ = host.Submit(ctx, wDef.Namespace, wDef.ID, wDef.Version, nil)
		}
		_ = host.Tick(ctx)
		_ = host.Tick(ctx)
		waiting := 0
		for _, id := range ids {
			if st, _ := host.Instance(ctx, id); st.Status == "waiting" {
				waiting++
			}
		}
		tBurst := time.Now()
		for _, id := range ids {
			_ = host.Signal(ctx, id, "go", map[string]any{"approved": true})
		}
		sigIntakeMS := durMS(time.Since(tBurst).Nanoseconds())
		tSettle := time.Now()
		done := 0
		ticks := 0
		for ticks < 10 && done < n {
			_ = host.Tick(ctx)
			ticks++
			done = 0
			for _, id := range ids {
				if st, _ := host.Instance(ctx, id); st.Status == "completed" {
					done++
				}
			}
		}
		settleMS := durMS(time.Since(tSettle).Nanoseconds())
		ra := takeResourceSnap(dbPath)
		_ = host.Close()
		results = append(results, Phase4Result{
			ExperimentID: "P4-SIGNAL-BURST-100",
			Passed:       waiting == n && done == n,
			Expected:     "100 waiting instances absorb burst signals and all 100 complete cleanly",
			Observed:     fmt.Sprintf("waiting=%d/%d completed=%d/%d intake=%.2fms settle=%.2fms ticks=%d", waiting, n, done, n, sigIntakeMS, settleMS, ticks),
			Metrics: map[string]any{
				"count":          n,
				"intake_ms":      sigIntakeMS,
				"settle_ms":      settleMS,
				"settle_ticks":   ticks,
				"throughput_ips": round3(float64(done) * 1000 / max(settleMS, 0.001)),
			},
			ResourceAfter: ra,
		})
	}

	// 4C. Duplicate signals + Post-terminal signal + Cancel during wait + Restart while waiting + Restart + deliver
	{
		dbPath := filepath.Join(outDir, "p4_edge_cases.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p4.noop", rec, 0, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		wDef := buildSignalWorkflowDef("p4.edge", "1.0.0", "approve", "5s", "fail", "p4.noop")
		_ = host.Register(ctx, wDef)

		// Duplicate signals
		dupID, _ := host.Submit(ctx, wDef.Namespace, wDef.ID, wDef.Version, nil)
		_ = host.Tick(ctx)
		_ = host.Tick(ctx)
		e1 := host.Signal(ctx, dupID, "approve", map[string]any{"n": "first"})
		e2 := host.Signal(ctx, dupID, "approve", map[string]any{"n": "second"})
		for k := 0; k < 5; k++ {
			_ = host.Tick(ctx)
		}
		dupSt, _ := host.Instance(ctx, dupID)
		dupEvs, _ := host.Events(ctx, dupID)
		sigRecvCount, wfCompCount := 0, 0
		for _, ev := range dupEvs {
			if ev.EventType == "SignalReceived" {
				sigRecvCount++
			}
			if ev.EventType == "WorkflowCompleted" {
				wfCompCount++
			}
		}
		// Post-terminal signal
		postErr := host.Signal(ctx, dupID, "approve", map[string]any{"n": "after_terminal"})
		_ = host.Tick(ctx)
		dupEvsAfter, _ := host.Events(ctx, dupID)
		postCompCount := 0
		for _, ev := range dupEvsAfter {
			if ev.EventType == "WorkflowCompleted" {
				postCompCount++
			}
		}
		results = append(results, Phase4Result{
			ExperimentID: "P4-DUPLICATE-AND-POST-TERMINAL-SIGNAL",
			Passed:       dupSt.Status == "completed" && sigRecvCount == 1 && wfCompCount == 1 && postCompCount == 1,
			Expected:     "exactly 1 SignalReceived and 1 WorkflowCompleted despite duplicate and post-terminal signals",
			Observed:     fmt.Sprintf("status=%s sig_err=(%v,%v) post_err=%v sig_received=%d wf_completed=%d after_post=%d events_after=%d", dupSt.Status, e1, e2, postErr, sigRecvCount, wfCompCount, postCompCount, len(dupEvsAfter)),
		})

		// Cancel during wait
		canID, _ := host.Submit(ctx, wDef.Namespace, wDef.ID, wDef.Version, nil)
		_ = host.Tick(ctx)
		_ = host.Tick(ctx)
		cErr := host.Cancel(ctx, canID, "user aborted wait", false)
		for k := 0; k < 5; k++ {
			_ = host.Tick(ctx)
		}
		canSt, _ := host.Instance(ctx, canID)
		results = append(results, Phase4Result{
			ExperimentID: "P4-CANCEL-WHILE-WAITING",
			Passed:       cErr == nil && canSt.Status == "cancelled",
			Expected:     "waiting instance transitions cleanly to cancelled",
			Observed:     fmt.Sprintf("cancel_err=%v status=%s", cErr, canSt.Status),
		})

		// Restart while waiting + deliver after reopen
		rstID, _ := host.Submit(ctx, wDef.Namespace, wDef.ID, wDef.Version, nil)
		_ = host.Tick(ctx)
		_ = host.Tick(ctx)
		beforeSt, _ := host.Instance(ctx, rstID)
		_ = host.Close()

		tRec := time.Now()
		host, err = workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		afterOpenSt, _ := host.Instance(ctx, rstID)
		_ = host.Signal(ctx, rstID, "approve", map[string]any{"resumed": "yes"})
		for k := 0; k < 5; k++ {
			_ = host.Tick(ctx)
		}
		resumedSt, _ := host.Instance(ctx, rstID)
		recMS := durMS(time.Since(tRec).Nanoseconds())
		results = append(results, Phase4Result{
			ExperimentID: "P4-RESTART-WAIT-AND-DELIVER",
			Passed:       beforeSt.Status == "waiting" && afterOpenSt.Status == "waiting" && resumedSt.Status == "completed",
			Expected:     "wait state persists across close/reopen and signal resumes to completed",
			Observed:     fmt.Sprintf("before=%s reopened=%s final=%s recovery_and_complete_ms=%.2f", beforeSt.Status, afterOpenSt.Status, resumedSt.Status, recMS),
		})
		_ = host.Close()
	}

	// 4D. Real elapsed-time timeout settlement (fail & continue) + near-timeout boundary
	{
		dbPath := filepath.Join(outDir, "p4_timeout.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		host, err := workflowhost.Open(dbPath, makeRecordedHandler("p4.noop", rec, 0, nil))
		if err != nil {
			return err
		}
		defFail := buildSignalWorkflowDef("p4.to_fail", "1.0.0", "sig", "300ms", "fail", "p4.noop")
		defCont := buildSignalWorkflowDef("p4.to_cont", "1.0.0", "sig", "300ms", "continue", "p4.noop")
		_ = host.Register(ctx, defFail)
		_ = host.Register(ctx, defCont)

		idF, _ := host.Submit(ctx, defFail.Namespace, defFail.ID, defFail.Version, nil)
		idC, _ := host.Submit(ctx, defCont.Namespace, defCont.ID, defCont.Version, nil)
		idNear, _ := host.Submit(ctx, defFail.Namespace, defFail.ID, defFail.Version, nil)
		for k := 0; k < 3; k++ {
			_ = host.Tick(ctx)
		}
		// Signal idNear ~150ms in (before 300ms timeout)
		time.Sleep(150 * time.Millisecond)
		_ = host.Signal(ctx, idNear, "sig", map[string]any{"just_in_time": true})
		_ = host.Tick(ctx)
		// Wait past 300ms for idF and idC
		time.Sleep(250 * time.Millisecond)
		for k := 0; k < 5; k++ {
			_ = host.Tick(ctx)
		}
		stF, _ := host.Instance(ctx, idF)
		stC, _ := host.Instance(ctx, idC)
		stN, _ := host.Instance(ctx, idNear)
		_ = host.Close()
		results = append(results, Phase4Result{
			ExperimentID: "P4-REAL-TIMEOUT-FAIL-CONTINUE-BOUNDARY",
			Passed:       stF.Status == "failed" && stC.Status == "completed" && stN.Status == "completed",
			Expected:     "fail->failed, continue->completed, near-timeout signal->completed (real elapsed time)",
			Observed:     fmt.Sprintf("timeout_fail=%s timeout_continue=%s near_timeout_signal=%s", stF.Status, stC.Status, stN.Status),
		})
	}

	// 4E. Undelivered orphan/post-terminal signal impact on tick latency!
	{
		dbPath := filepath.Join(outDir, "p4_orphan_signals.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		host, err := workflowhost.Open(dbPath, makeRecordedHandler("p4.noop", rec, 0, nil))
		if err != nil {
			return err
		}
		def := buildSequentialDef("p4.seq1", "1.0.0", 1, "p4.noop")
		_ = host.Register(ctx, def)
		id, _ := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		_ = host.Tick(ctx)
		// Inject 500 post-terminal/orphan signals
		for i := 0; i < 500; i++ {
			_ = host.Signal(ctx, id, fmt.Sprintf("orphan_%d", i), map[string]any{"i": i})
		}
		var tickLats []float64
		for k := 0; k < 30; k++ {
			tt := time.Now()
			_ = host.Tick(ctx)
			tickLats = append(tickLats, durMS(time.Since(tt).Nanoseconds()))
		}
		_ = host.Close()
		results = append(results, Phase4Result{
			ExperimentID: "P4-ORPHAN-SIGNALS-500-TICK-COST",
			Passed:       true,
			Expected:     "observe whether undelivered orphan/post-terminal signals stay in inbox and add per-tick scan cost",
			Observed:     fmt.Sprintf("500 undelivered signals -> tick p50=%.3fms p95=%.3fms max=%.3fms", summarize(tickLats).P50, summarize(tickLats).P95, summarize(tickLats).Max),
			Metrics:      map[string]any{"orphan_signals": 500, "tick_ms": summarize(tickLats)},
		})
	}

	_ = lf.Close()
	payload := map[string]any{
		"phase":            "Phase 4 - Signal Waiting and Long-Lived Workflows",
		"stderr_log_bytes": fileSize(logFile),
		"results":          results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase4_signals.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 4 done (%d experiments) -> %s\n", len(results), outPath)
	for _, r := range results {
		fmt.Fprintf(os.Stdout, "  %-38s pass=%-5v %s\n", r.ExperimentID, r.Passed, r.Observed)
	}
	return nil
}
