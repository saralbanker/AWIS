package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type SustainedSample struct {
	ElapsedSec   float64      `json:"elapsed_sec"`
	Completed    int          `json:"completed_cumulative"`
	Failed       int          `json:"failed_cumulative"`
	WindowDone   int          `json:"window_completed"`
	WindowTPS    float64      `json:"window_throughput_ips"`
	WindowLatMS  Summary      `json:"window_latency_ms"`
	WindowTickMS Summary      `json:"window_tick_ms"`
	Resources    ResourceSnap `json:"resources"`
}

func runPhase8(outDir, durSecStr string) error {
	durSec := 60
	if durSecStr != "" {
		if v, err := strconv.Atoi(durSecStr); err == nil && v > 0 {
			durSec = v
		}
	}
	ctx := context.Background()
	logFile := filepath.Join(outDir, fmt.Sprintf("phase8_%ds_stderr.log", durSec))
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

	dbPath := filepath.Join(outDir, fmt.Sprintf("p8_sustained_%ds.db", durSec))
	_ = os.Remove(dbPath)
	_ = os.Remove(dbPath + "-wal")
	_ = os.Remove(dbPath + "-shm")

	rec := newSpanRecorder()
	hOk := makeRecordedHandler("p8.ok", rec, 0, func(sc sdk.StepContext) (map[string]any, error) {
		if sc.StepID == "retry_s" && sc.Attempt == 1 {
			return nil, errors.New("transient")
		}
		return map[string]any{"ok": true}, nil
	})
	hUndo := &fnHandler{id: "p8.undo", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
		return sdk.StepResult{}, nil
	}}
	hFail := &fnHandler{id: "p8.fail", fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
		return sdk.StepResult{}, errors.New("intentional fail")
	}}

	host, err := workflowhost.Open(dbPath, hOk, hUndo, hFail)
	if err != nil {
		return err
	}
	defSeq := buildSequentialDef("p8.seq8", "1.0.0", 8, "p8.ok")
	defPar := buildParallelForkDef("p8.par4", "1.0.0", 4, 1, "p8.ok")
	defSig := buildSignalWorkflowDef("p8.sig", "1.0.0", "go", "5m", "fail", "p8.ok")
	defRetry := sdk.WorkflowDefinition{
		SchemaVersion: 1, ID: "p8.retry", Version: "1.0.0", Namespace: "stage3", Name: "retry",
		Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
		Steps: []sdk.Step{
			{ID: "retry_s", Name: "retry_s", Type: sdk.StepTypeNative, Handler: "p8.ok",
				Retry: &sdk.RetryPolicy{Attempts: 2, Backoff: "immediate"}},
		},
		InitialStep: "retry_s", FinalSteps: []string{"retry_s"}, Metadata: map[string]any{},
	}
	defComp := sdk.WorkflowDefinition{
		SchemaVersion: 1, ID: "p8.comp", Version: "1.0.0", Namespace: "stage3", Name: "comp",
		Triggers: []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
		Steps: []sdk.Step{
			{ID: "c1", Name: "c1", Type: sdk.StepTypeNative, Handler: "p8.ok"},
			{ID: "c2", Name: "c2", Type: sdk.StepTypeNative, Handler: "p8.fail"},
		},
		Transitions: []sdk.Transition{{From: "c1", To: "c2"}},
		Compensation: makeCompPlan("c1", "p8.undo"),
		InitialStep: "c1", FinalSteps: []string{"c2"}, Metadata: map[string]any{},
	}
	for _, d := range []sdk.WorkflowDefinition{defSeq, defPar, defSig, defRetry, defComp} {
		if err := host.Register(ctx, d); err != nil {
			_ = host.Close()
			return err
		}
	}

	baselineRes := takeResourceSnap(dbPath)
	start := time.Now()
	endTime := start.Add(time.Duration(durSec) * time.Second)
	windowDur := 10 * time.Second
	if durSec >= 180 {
		windowDur = 30 * time.Second
	}
	nextSample := start.Add(windowDur)

	totalCompleted, totalFailed, totalUnexpected := 0, 0, 0
	var allLats []float64
	var winLats, winTicks []float64
	winDone := 0
	winStart := start
	var samples []SustainedSample
	iter := 0

	// Abort guard: 4 GiB RSS
	const maxRSS = int64(4) * 1024 * 1024 * 1024
	aborted := ""

	for time.Now().Before(endTime) {
		// Submit one mixed workload batch of 5 instances (seq8, par4, sig, retry, comp)
		type tracked struct {
			id      sdk.InstanceID
			want    sdk.InstanceStatus
			started time.Time
			isSig   bool
			sigSent bool
			done    bool
		}
		batch := make([]tracked, 0, 5)
		nowB := time.Now()
		if id, err := host.Submit(ctx, defSeq.Namespace, defSeq.ID, defSeq.Version, nil); err == nil {
			batch = append(batch, tracked{id: id, want: "completed", started: nowB})
		}
		if id, err := host.Submit(ctx, defPar.Namespace, defPar.ID, defPar.Version, nil); err == nil {
			batch = append(batch, tracked{id: id, want: "completed", started: nowB})
		}
		if id, err := host.Submit(ctx, defSig.Namespace, defSig.ID, defSig.Version, nil); err == nil {
			batch = append(batch, tracked{id: id, want: "completed", started: nowB, isSig: true})
		}
		if id, err := host.Submit(ctx, defRetry.Namespace, defRetry.ID, defRetry.Version, nil); err == nil {
			batch = append(batch, tracked{id: id, want: "completed", started: nowB})
		}
		if id, err := host.Submit(ctx, defComp.Namespace, defComp.ID, defComp.Version, nil); err == nil {
			batch = append(batch, tracked{id: id, want: "compensated", started: nowB})
		}
		iter++

		remaining := len(batch)
		for ticks := 0; ticks < 20 && remaining > 0; ticks++ {
			tt := time.Now()
			_ = host.Tick(ctx)
			winTicks = append(winTicks, durMS(time.Since(tt).Nanoseconds()))
			for i := range batch {
				if batch[i].done {
					continue
				}
				st, err := host.Instance(ctx, batch[i].id)
				if err != nil {
					continue
				}
				if batch[i].isSig && !batch[i].sigSent && st.Status == "waiting" {
					_ = host.Signal(ctx, batch[i].id, "go", map[string]any{"ok": true})
					batch[i].sigSent = true
					continue
				}
				if st.Status == "completed" || st.Status == "failed" || st.Status == "compensated" || st.Status == "compensation_failed" || st.Status == "cancelled" {
					batch[i].done = true
					remaining--
					lat := durMS(time.Since(batch[i].started).Nanoseconds())
					if st.Status == batch[i].want {
						totalCompleted++
						winDone++
						winLats = append(winLats, lat)
						allLats = append(allLats, lat)
					} else {
						totalFailed++
						totalUnexpected++
					}
				}
			}
		}
		if remaining > 0 {
			totalFailed += remaining
			totalUnexpected += remaining
		}
		// Periodically reset recorder slice so the harness itself does NOT leak memory!
		if iter%20 == 0 {
			rec.reset()
		}

		if time.Now().After(nextSample) || !time.Now().Before(endTime) {
			runtime.GC()
			snap := takeResourceSnap(dbPath)
			wSec := time.Since(winStart).Seconds()
			samples = append(samples, SustainedSample{
				ElapsedSec:   round3(time.Since(start).Seconds()),
				Completed:    totalCompleted,
				Failed:       totalFailed,
				WindowDone:   winDone,
				WindowTPS:    round3(float64(winDone) / max(wSec, 0.001)),
				WindowLatMS:  summarize(winLats),
				WindowTickMS: summarize(winTicks),
				Resources:    snap,
			})
			winLats = nil
			winTicks = nil
			winDone = 0
			winStart = time.Now()
			nextSample = nextSample.Add(windowDur)
			if snap.RSSBytes > maxRSS {
				aborted = fmt.Sprintf("RSS limit exceeded: %d bytes", snap.RSSBytes)
				break
			}
		}
	}

	// Post-workload idle cleanup check
	runtime.GC()
	afterWork := takeResourceSnap(dbPath)
	_ = host.Close()
	afterClose := takeResourceSnap(dbPath)
	_ = lf.Close()

	totalWallS := time.Since(start).Seconds()
	payload := map[string]any{
		"phase":              fmt.Sprintf("Phase 8 - Sustained Mixed Workload (%ds)", durSec),
		"target_duration_s":  durSec,
		"actual_duration_s":  round3(totalWallS),
		"aborted":            aborted,
		"total_batches":      iter,
		"total_completed":    totalCompleted,
		"total_failed":       totalFailed,
		"total_unexpected":   totalUnexpected,
		"avg_throughput_ips": round3(float64(totalCompleted) / max(totalWallS, 0.001)),
		"overall_latency_ms": summarize(allLats),
		"stderr_log_bytes":   fileSize(logFile),
		"baseline_resources": baselineRes,
		"after_work":         afterWork,
		"after_close":        afterClose,
		"samples":            samples,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, fmt.Sprintf("phase8_sustained_%ds.json", durSec))
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 8 (%ds) done: completed=%d unexpected=%d avg_tps=%.2f dur=%.1fs rss_start=%dMB rss_end=%dMB db=%.2fMB wal=%.2fMB log=%.2fMB -> %s\n",
		durSec, totalCompleted, totalUnexpected, float64(totalCompleted)/max(totalWallS, 0.001), totalWallS,
		baselineRes.RSSBytes/(1024*1024), afterWork.RSSBytes/(1024*1024),
		float64(afterWork.DBBytes)/(1024*1024), float64(afterWork.WALBytes)/(1024*1024),
		float64(fileSize(logFile))/(1024*1024), outPath)
	return nil
}
