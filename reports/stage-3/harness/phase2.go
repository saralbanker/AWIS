package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/awis/awis/workflowhost"
)

type Phase2LengthResult struct {
	Length           int          `json:"length"`
	Mode             string       `json:"mode"` // "cold" or "warm"
	Samples          int          `json:"samples"`
	Passed           int          `json:"passed"`
	Failed           int          `json:"failed"`
	TicksPerInstance Summary      `json:"ticks_per_instance"`
	HostInitMS       Summary      `json:"host_init_ms"`
	RegisterMS       Summary      `json:"register_ms"`
	AdmissionMS      Summary      `json:"admission_ms"`
	ExecutionMS      Summary      `json:"execution_ms"`
	VerifyMS         Summary      `json:"terminal_persist_verify_ms"`
	EndToEndMS       Summary      `json:"end_to_end_ms"`
	DBBytesEnd       int64        `json:"db_bytes_end"`
	WALBytesEnd      int64        `json:"wal_bytes_end"`
	EventCountLast   int          `json:"event_count_per_instance"`
	ResourceBefore   ResourceSnap `json:"resource_before"`
	ResourceAfter    ResourceSnap `json:"resource_after"`
	FirstError       string       `json:"first_error,omitempty"`
}

func runPhase2(outDir string) error {
	ctx := context.Background()
	lengths := []int{2, 4, 8, 12, 16}
	coldSamples := 10
	warmSamples := 100 // enough for reliable P99

	// Redirect noisy engine JSON stderr logs to a counted file during measurement
	logFile := filepath.Join(outDir, "phase2_stderr.log")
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

	var results []Phase2LengthResult

	// Warm runs: one persistent SQLite DB per length, 100 sequential instances (after 3 warmup instances)
	for _, n := range lengths {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p2_warm_%d.db", n))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")

		rec := newSpanRecorder()
		h := makeRecordedHandler("p2.noop", rec, 0, nil)

		t0 := time.Now()
		host, err := workflowhost.Open(dbPath, h)
		initMS := durMS(time.Since(t0).Nanoseconds())
		if err != nil {
			return err
		}
		def := buildSequentialDef(fmt.Sprintf("p2.seq.%d", n), "1.0.0", n, "p2.noop")
		t1 := time.Now()
		if err := host.Register(ctx, def); err != nil {
			_ = host.Close()
			return err
		}
		regMS := durMS(time.Since(t1).Nanoseconds())

		// Warmup (untimed)
		for w := 0; w < 3; w++ {
			id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"k": "v"})
			if err != nil {
				_ = host.Close()
				return err
			}
			for i := 0; i < n+5; i++ {
				if err := host.Tick(ctx); err != nil {
					_ = host.Close()
					return err
				}
				st, _ := host.Instance(ctx, id)
				if st.Status == "completed" {
					break
				}
			}
		}

		resBefore := takeResourceSnap(dbPath)
		var initVals, regVals, admVals, execVals, verVals, e2eVals, tickVals []float64
		passed, failed, evCount := 0, 0, 0
		firstErr := ""
		initVals = append(initVals, initMS)
		regVals = append(regVals, regMS)

		for s := 0; s < warmSamples; s++ {
			ts := time.Now()
			id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"s": s})
			adm := durMS(time.Since(ts).Nanoseconds())
			if err != nil {
				failed++
				if firstErr == "" {
					firstErr = err.Error()
				}
				continue
			}
			te := time.Now()
			ticks := 0
			done := false
			for ticks < n+10 {
				if err := host.Tick(ctx); err != nil {
					failed++
					if firstErr == "" {
						firstErr = err.Error()
					}
					break
				}
				ticks++
				st, err := host.Instance(ctx, id)
				if err == nil && st.Status == "completed" {
					done = true
					break
				}
			}
			exec := durMS(time.Since(te).Nanoseconds())
			tv := time.Now()
			st, err := host.Instance(ctx, id)
			evs, evErr := host.Events(ctx, id)
			ver := durMS(time.Since(tv).Nanoseconds())
			e2e := durMS(time.Since(ts).Nanoseconds())

			if done && err == nil && evErr == nil && st.Status == "completed" {
				passed++
				evCount = len(evs)
			} else {
				failed++
				if firstErr == "" {
					firstErr = fmt.Sprintf("done=%v status=%s err=%v evErr=%v", done, st.Status, err, evErr)
				}
			}
			admVals = append(admVals, adm)
			execVals = append(execVals, exec)
			verVals = append(verVals, ver)
			e2eVals = append(e2eVals, e2e)
			tickVals = append(tickVals, float64(ticks))
		}
		resAfter := takeResourceSnap(dbPath)
		_ = host.Close()

		results = append(results, Phase2LengthResult{
			Length:           n,
			Mode:             "warm",
			Samples:          warmSamples,
			Passed:           passed,
			Failed:           failed,
			TicksPerInstance: summarize(tickVals),
			HostInitMS:       summarize(initVals),
			RegisterMS:       summarize(regVals),
			AdmissionMS:      summarize(admVals),
			ExecutionMS:      summarize(execVals),
			VerifyMS:         summarize(verVals),
			EndToEndMS:       summarize(e2eVals),
			DBBytesEnd:       resAfter.DBBytes,
			WALBytesEnd:      resAfter.WALBytes,
			EventCountLast:   evCount,
			ResourceBefore:   resBefore,
			ResourceAfter:    resAfter,
			FirstError:       firstErr,
		})
	}

	// Cold runs: fresh DB & fresh host per sample
	for _, n := range lengths {
		var initVals, regVals, admVals, execVals, verVals, e2eVals, tickVals []float64
		passed, failed, evCount := 0, 0, 0
		firstErr := ""
		resBefore := takeResourceSnap("")
		var lastDB string

		for s := 0; s < coldSamples; s++ {
			dbPath := filepath.Join(outDir, fmt.Sprintf("p2_cold_%d_%d.db", n, s))
			lastDB = dbPath
			_ = os.Remove(dbPath)
			_ = os.Remove(dbPath + "-wal")
			_ = os.Remove(dbPath + "-shm")

			rec := newSpanRecorder()
			h := makeRecordedHandler("p2.noop", rec, 0, nil)
			def := buildSequentialDef(fmt.Sprintf("p2.cold.%d", n), "1.0.0", n, "p2.noop")

			tStart := time.Now()
			t0 := time.Now()
			host, err := workflowhost.Open(dbPath, h)
			initMS := durMS(time.Since(t0).Nanoseconds())
			if err != nil {
				failed++
				if firstErr == "" {
					firstErr = err.Error()
				}
				continue
			}
			t1 := time.Now()
			err = host.Register(ctx, def)
			regMS := durMS(time.Since(t1).Nanoseconds())
			if err != nil {
				_ = host.Close()
				failed++
				if firstErr == "" {
					firstErr = err.Error()
				}
				continue
			}
			t2 := time.Now()
			id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"s": s})
			admMS := durMS(time.Since(t2).Nanoseconds())
			if err != nil {
				_ = host.Close()
				failed++
				if firstErr == "" {
					firstErr = err.Error()
				}
				continue
			}
			t3 := time.Now()
			ticks := 0
			done := false
			for ticks < n+10 {
				if err := host.Tick(ctx); err != nil {
					break
				}
				ticks++
				st, err := host.Instance(ctx, id)
				if err == nil && st.Status == "completed" {
					done = true
					break
				}
			}
			execMS := durMS(time.Since(t3).Nanoseconds())
			t4 := time.Now()
			st, err := host.Instance(ctx, id)
			evs, evErr := host.Events(ctx, id)
			verMS := durMS(time.Since(t4).Nanoseconds())
			e2eMS := durMS(time.Since(tStart).Nanoseconds())
			_ = host.Close()

			if done && err == nil && evErr == nil && st.Status == "completed" {
				passed++
				evCount = len(evs)
			} else {
				failed++
				if firstErr == "" {
					firstErr = fmt.Sprintf("done=%v status=%s err=%v evErr=%v", done, st.Status, err, evErr)
				}
			}
			initVals = append(initVals, initMS)
			regVals = append(regVals, regMS)
			admVals = append(admVals, admMS)
			execVals = append(execVals, execMS)
			verVals = append(verVals, verMS)
			e2eVals = append(e2eVals, e2eMS)
			tickVals = append(tickVals, float64(ticks))
		}
		resAfter := takeResourceSnap(lastDB)
		results = append(results, Phase2LengthResult{
			Length:           n,
			Mode:             "cold",
			Samples:          coldSamples,
			Passed:           passed,
			Failed:           failed,
			TicksPerInstance: summarize(tickVals),
			HostInitMS:       summarize(initVals),
			RegisterMS:       summarize(regVals),
			AdmissionMS:      summarize(admVals),
			ExecutionMS:      summarize(execVals),
			VerifyMS:         summarize(verVals),
			EndToEndMS:       summarize(e2eVals),
			DBBytesEnd:       resAfter.DBBytes,
			WALBytesEnd:      resAfter.WALBytes,
			EventCountLast:   evCount,
			ResourceBefore:   resBefore,
			ResourceAfter:    resAfter,
			FirstError:       firstErr,
		})
	}

	_ = lf.Close()
	logBytes := fileSize(logFile)
	payload := map[string]any{
		"phase":            "Phase 2 - Sequential Execution Capacity",
		"stderr_log_bytes": logBytes,
		"results":          results,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase2_sequential.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 2 done (%d configs, stderr_log=%d bytes) -> %s\n", len(results), logBytes, outPath)
	for _, r := range results {
		fmt.Fprintf(os.Stdout, "  len=%2d %-4s n=%3d pass=%d fail=%d init_p50=%.2fms adm_p50=%.2fms exec_p50=%.2fms exec_p95=%.2fms exec_p99=%.2fms e2e_p50=%.2fms ticks=%.1f events=%d\n",
			r.Length, r.Mode, r.Samples, r.Passed, r.Failed,
			r.HostInitMS.P50, r.AdmissionMS.P50, r.ExecutionMS.P50, r.ExecutionMS.P95, r.ExecutionMS.P99,
			r.EndToEndMS.P50, r.TicksPerInstance.P50, r.EventCountLast)
	}
	return nil
}
