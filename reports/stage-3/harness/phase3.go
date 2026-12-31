package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type Phase3ScaleRow struct {
	ExperimentID     string       `json:"experiment_id"`
	Kind             string       `json:"kind"`
	Concurrency      int          `json:"concurrency"`
	Width            int          `json:"width,omitempty"`
	Completed        int          `json:"completed"`
	Failed           int          `json:"failed"`
	Ticks            int          `json:"ticks"`
	WallMS           float64      `json:"wall_ms"`
	ThroughputIPS    float64      `json:"throughput_instances_per_sec"`
	PeakActiveOps    int          `json:"peak_active_ops"`
	PeakPerInstance  int          `json:"peak_active_per_instance"`
	LatencyMS        Summary      `json:"instance_latency_ms"`
	TickLatencyMS    Summary      `json:"tick_latency_ms"`
	SubmitTotalMS    float64      `json:"submit_total_ms"`
	ResourceBefore   ResourceSnap `json:"resource_before"`
	ResourceAfter    ResourceSnap `json:"resource_after"`
	FirstError       string       `json:"first_error,omitempty"`
	SampleOverlap    []OpSpan     `json:"sample_overlap_spans,omitempty"`
	Notes            string       `json:"notes,omitempty"`
}

func runPhase3(outDir string) error {
	ctx := context.Background()
	logFile := filepath.Join(outDir, "phase3_stderr.log")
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

	var rows []Phase3ScaleRow

	// 3A. Intra-instance parallel execution overlap (width 1, 2, 4, 8 with 50ms delay per arm step)
	for _, w := range []int{1, 2, 4, 8} {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p3_intra_w%d.db", w))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p3.delay50", rec, 50*time.Millisecond, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildParallelForkDef(fmt.Sprintf("p3.fork.w%d", w), "1.0.0", w, 1, "p3.delay50")
		if err := host.Register(ctx, def); err != nil {
			_ = host.Close()
			return err
		}
		resBefore := takeResourceSnap(dbPath)
		t0 := time.Now()
		id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
		admMS := durMS(time.Since(t0).Nanoseconds())
		if err != nil {
			_ = host.Close()
			return err
		}
		var tickVals []float64
		ticks := 0
		for ticks < 50 {
			tt := time.Now()
			if err := host.Tick(ctx); err != nil {
				break
			}
			tickVals = append(tickVals, durMS(time.Since(tt).Nanoseconds()))
			ticks++
			st, _ := host.Instance(ctx, id)
			if st.Status == "completed" {
				break
			}
		}
		wallMS := durMS(time.Since(t0).Nanoseconds())
		resAfter := takeResourceSnap(dbPath)
		st, _ := host.Instance(ctx, id)
		peak, peakInst, _, spans := rec.stats()
		_ = host.Close()
		done, fail := 0, 1
		if st.Status == "completed" {
			done, fail = 1, 0
		}
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    fmt.Sprintf("P3-INTRA-W%d", w),
			Kind:            "intra_instance_parallel",
			Concurrency:     1,
			Width:           w,
			Completed:       done,
			Failed:          fail,
			Ticks:           ticks,
			WallMS:          wallMS,
			ThroughputIPS:   round3(float64(done) * 1000 / max(wallMS, 0.001)),
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			LatencyMS:       summarize([]float64{wallMS}),
			TickLatencyMS:   summarize(tickVals),
			SubmitTotalMS:   admMS,
			ResourceBefore:  resBefore,
			ResourceAfter:   resAfter,
			SampleOverlap:   spans,
			Notes:           fmt.Sprintf("50ms delay per step; defaultMaxParallel=4 caps concurrent dispatch per tick (expect peak=%d)", min(w, 4)),
		})
	}

	// 3B. Inter-instance concurrency scaling (1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024)
	// Using a 4-step sequential workflow (no artificial delay) to measure true runtime throughput & latency scaling.
	// Cap total wall time per level safely at 90s.
	for _, n := range []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024} {
		dbPath := filepath.Join(outDir, fmt.Sprintf("p3_inter_%d.db", n))
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p3.fast", rec, 0, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef("p3.seq4", "1.0.0", 4, "p3.fast")
		if err := host.Register(ctx, def); err != nil {
			_ = host.Close()
			return err
		}
		resBefore := takeResourceSnap(dbPath)
		tAll := time.Now()
		ids := make([]sdk.InstanceID, n)
		startTimes := make([]time.Time, n)
		doneFlags := make([]bool, n)
		var lats []float64
		firstErr := ""
		failed := 0

		tSub := time.Now()
		for i := 0; i < n; i++ {
			startTimes[i] = time.Now()
			id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"i": i})
			if err != nil {
				failed++
				if firstErr == "" {
					firstErr = err.Error()
				}
				doneFlags[i] = true
				continue
			}
			ids[i] = id
		}
		subTotalMS := durMS(time.Since(tSub).Nanoseconds())

		var tickVals []float64
		ticks := 0
		completed := 0
		deadline := time.Now().Add(90 * time.Second)
		for completed+failed < n && time.Now().Before(deadline) {
			tt := time.Now()
			if err := host.Tick(ctx); err != nil {
				if firstErr == "" {
					firstErr = err.Error()
				}
			}
			tickVals = append(tickVals, durMS(time.Since(tt).Nanoseconds()))
			ticks++
			for i := 0; i < n; i++ {
				if doneFlags[i] {
					continue
				}
				st, err := host.Instance(ctx, ids[i])
				if err != nil {
					failed++
					doneFlags[i] = true
					if firstErr == "" {
						firstErr = err.Error()
					}
					continue
				}
				if st.Status == "completed" {
					completed++
					doneFlags[i] = true
					lats = append(lats, durMS(time.Since(startTimes[i]).Nanoseconds()))
				} else if st.Status == "failed" || st.Status == "cancelled" {
					failed++
					doneFlags[i] = true
					if firstErr == "" {
						firstErr = fmt.Sprintf("instance %d ended %s", i, st.Status)
					}
				}
			}
		}
		if completed+failed < n && firstErr == "" {
			firstErr = fmt.Sprintf("timeout after 90s (%d/%d completed)", completed, n)
		}
		wallMS := durMS(time.Since(tAll).Nanoseconds())
		resAfter := takeResourceSnap(dbPath)
		peak, peakInst, _, _ := rec.stats()
		_ = host.Close()

		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    fmt.Sprintf("P3-INTER-%d", n),
			Kind:            "inter_instance_scaling_seq4",
			Concurrency:     n,
			Completed:       completed,
			Failed:          n - completed,
			Ticks:           ticks,
			WallMS:          wallMS,
			ThroughputIPS:   round3(float64(completed) * 1000 / max(wallMS, 0.001)),
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			LatencyMS:       summarize(lats),
			TickLatencyMS:   summarize(tickVals),
			SubmitTotalMS:   subTotalMS,
			ResourceBefore:  resBefore,
			ResourceAfter:   resAfter,
			FirstError:      firstErr,
			Notes:           "4-step sequential, zero handler delay, single-host Tick() tight loop",
		})
		if completed < n {
			break // stop scaling on saturation/timeout
		}
	}

	// 3C. Inter-instance overlap test with controlled 40ms delay (8 instances, 1-step each)
	{
		dbPath := filepath.Join(outDir, "p3_inter_overlap.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p3.d40", rec, 40*time.Millisecond, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef("p3.single", "1.0.0", 1, "p3.d40")
		_ = host.Register(ctx, def)
		t0 := time.Now()
		for i := 0; i < 8; i++ {
			_, _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"i": i})
		}
		tt := time.Now()
		_ = host.Tick(ctx)
		tickMS := durMS(time.Since(tt).Nanoseconds())
		wallMS := durMS(time.Since(t0).Nanoseconds())
		peak, peakInst, _, spans := rec.stats()
		_ = host.Close()
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    "P3-INTER-OVERLAP-8",
			Kind:            "inter_instance_overlap",
			Concurrency:     8,
			Completed:       8,
			Failed:          0,
			Ticks:           1,
			WallMS:          wallMS,
			ThroughputIPS:   round3(8000.0 / max(wallMS, 0.001)),
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			LatencyMS:       summarize([]float64{wallMS}),
			TickLatencyMS:   summarize([]float64{tickMS}),
			SampleOverlap:   spans,
			Notes:           "8 instances x 40ms step: proves whether engine overlaps across instances (expect peak=1, wall>=320ms due to serial instance loop)",
		})
	}

	// 3D. Head-of-line blocking: 1 slow workflow (500ms step) + 5 fast workflows (1ms step)
	{
		dbPath := filepath.Join(outDir, "p3_hol_blocking.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		hSlow := makeRecordedHandler("p3.slow500", rec, 500*time.Millisecond, nil)
		hFast := makeRecordedHandler("p3.fast1", rec, 1*time.Millisecond, nil)
		host, err := workflowhost.Open(dbPath, hSlow, hFast)
		if err != nil {
			return err
		}
		defSlow := buildSequentialDef("p3.slow", "1.0.0", 1, "p3.slow500")
		defFast := buildSequentialDef("p3.fast", "1.0.0", 1, "p3.fast1")
		_ = host.Register(ctx, defSlow)
		_ = host.Register(ctx, defFast)

		// Isolated fast baseline (5 instances, no slow)
		var baseLats []float64
		for i := 0; i < 5; i++ {
			ts := time.Now()
			id, _ := host.Submit(ctx, defFast.Namespace, defFast.ID, defFast.Version, nil)
			_ = host.Tick(ctx)
			st, _ := host.Instance(ctx, id)
			if st.Status == "completed" {
				baseLats = append(baseLats, durMS(time.Since(ts).Nanoseconds()))
			}
		}

		// Mixed: submit 1 slow FIRST, then 5 fast
		rec.reset()
		tMix := time.Now()
		slowID, _ := host.Submit(ctx, defSlow.Namespace, defSlow.ID, defSlow.Version, nil)
		fastIDs := make([]sdk.InstanceID, 5)
		fastStart := make([]time.Time, 5)
		for i := 0; i < 5; i++ {
			fastStart[i] = time.Now()
			fastIDs[i], _ = host.Submit(ctx, defFast.Namespace, defFast.ID, defFast.Version, nil)
		}
		tt := time.Now()
		_ = host.Tick(ctx)
		tickMS := durMS(time.Since(tt).Nanoseconds())
		var mixFastLats []float64
		for i, fid := range fastIDs {
			st, _ := host.Instance(ctx, fid)
			if st.Status == "completed" {
				mixFastLats = append(mixFastLats, durMS(time.Since(fastStart[i]).Nanoseconds()))
			}
		}
		slowSt, _ := host.Instance(ctx, slowID)
		peak, peakInst, _, spans := rec.stats()
		_ = host.Close()
		done := 0
		if slowSt.Status == "completed" {
			done++
		}
		done += len(mixFastLats)
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    "P3-HOL-BLOCKING",
			Kind:            "head_of_line_blocking",
			Concurrency:     6,
			Completed:       done,
			Failed:          6 - done,
			Ticks:           1,
			WallMS:          durMS(time.Since(tMix).Nanoseconds()),
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			LatencyMS:       summarize(mixFastLats),
			TickLatencyMS:   summarize([]float64{tickMS}),
			SampleOverlap:   spans,
			Notes:           fmt.Sprintf("isolated fast p50=%.2fms vs mixed-behind-500ms-slow fast p50=%.2fms", summarize(baseLats).P50, summarize(mixFastLats).P50),
		})
	}

	// 3E. Concurrent Tick() callers serialization test (8 goroutines calling Tick simultaneously on 1 slow instance)
	{
		dbPath := filepath.Join(outDir, "p3_concurrent_tick.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p3.d150", rec, 150*time.Millisecond, nil)
		host, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef("p3.tickser", "1.0.0", 1, "p3.d150")
		_ = host.Register(ctx, def)
		_, _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)

		var wg sync.WaitGroup
		errs := 0
		var emu sync.Mutex
		var callerLats []float64
		t0 := time.Now()
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ts := time.Now()
				err := host.Tick(ctx)
				d := durMS(time.Since(ts).Nanoseconds())
				emu.Lock()
				callerLats = append(callerLats, d)
				if err != nil {
					errs++
				}
				emu.Unlock()
			}()
		}
		wg.Wait()
		wallMS := durMS(time.Since(t0).Nanoseconds())
		peak, peakInst, calls, spans := rec.stats()
		_ = host.Close()
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    "P3-CONCURRENT-TICK-8",
			Kind:            "concurrent_tick_callers",
			Concurrency:     8,
			Completed:       calls,
			Failed:          errs,
			Ticks:           8,
			WallMS:          wallMS,
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			LatencyMS:       summarize(callerLats),
			SampleOverlap:   spans,
			Notes:           "8 goroutines call Tick() simultaneously; tickMu serializes them so min caller waits ~150ms and handler executes exactly once",
		})
	}

	// 3F. Multiple independent hosts on separate SQLite DBs (4 hosts running concurrently in parallel)
	{
		nHosts := 4
		instPerHost := 16
		var wg sync.WaitGroup
		var mu sync.Mutex
		totalCompleted, totalFailed := 0, 0
		var hostLats []float64
		peakSum := 0
		t0 := time.Now()
		for hi := 0; hi < nHosts; hi++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				dbPath := filepath.Join(outDir, fmt.Sprintf("p3_multihost_sep_%d.db", idx))
				_ = os.Remove(dbPath)
				_ = os.Remove(dbPath + "-wal")
				_ = os.Remove(dbPath + "-shm")
				rec := newSpanRecorder()
				h := makeRecordedHandler("p3.mh20", rec, 20*time.Millisecond, nil)
				host, err := workflowhost.Open(dbPath, h)
				if err != nil {
					mu.Lock()
					totalFailed += instPerHost
					mu.Unlock()
					return
				}
				def := buildSequentialDef("p3.mh", "1.0.0", 2, "p3.mh20")
				_ = host.Register(ctx, def)
				th := time.Now()
				ids := make([]sdk.InstanceID, instPerHost)
				for i := 0; i < instPerHost; i++ {
					ids[i], _ = host.Submit(ctx, def.Namespace, def.ID, def.Version, nil)
				}
				done := 0
				for ticks := 0; ticks < 40 && done < instPerHost; ticks++ {
					_ = host.Tick(ctx)
					done = 0
					for _, id := range ids {
						if st, err := host.Instance(ctx, id); err == nil && st.Status == "completed" {
							done++
						}
					}
				}
				d := durMS(time.Since(th).Nanoseconds())
				p, _, _, _ := rec.stats()
				_ = host.Close()
				mu.Lock()
				totalCompleted += done
				totalFailed += instPerHost - done
				hostLats = append(hostLats, d)
				peakSum += p
				mu.Unlock()
			}(hi)
		}
		wg.Wait()
		wallMS := durMS(time.Since(t0).Nanoseconds())
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:   "P3-MULTIHOST-SEPARATE-4x16",
			Kind:           "multi_host_separate_db",
			Concurrency:    nHosts * instPerHost,
			Completed:      totalCompleted,
			Failed:         totalFailed,
			WallMS:         wallMS,
			ThroughputIPS:  round3(float64(totalCompleted) * 1000 / max(wallMS, 0.001)),
			PeakActiveOps:  peakSum,
			LatencyMS:      summarize(hostLats),
			Notes:          "4 independent workflowhost instances with separate SQLite DBs execute truly concurrently across OS threads",
		})
	}

	// 3G. Two independent hosts contending on the SAME SQLite DB (testing SQLite WAL contention & claim safety)
	{
		dbPath := filepath.Join(outDir, "p3_multihost_shared.db")
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		rec := newSpanRecorder()
		h := makeRecordedHandler("p3.shared5", rec, 5*time.Millisecond, nil)
		h0, err := workflowhost.Open(dbPath, h)
		if err != nil {
			return err
		}
		def := buildSequentialDef("p3.shared", "1.0.0", 2, "p3.shared5")
		_ = h0.Register(ctx, def)
		nInst := 20
		ids := make([]sdk.InstanceID, nInst)
		for i := 0; i < nInst; i++ {
			ids[i], _ = h0.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{"i": i})
		}
		h1, err := workflowhost.Open(dbPath, h)
		if err != nil {
			_ = h0.Close()
			return err
		}
		var wg sync.WaitGroup
		var emu sync.Mutex
		tickErrs := 0
		firstErr := ""
		t0 := time.Now()
		for hi, host := range []*workflowhost.Host{h0, h1} {
			wg.Add(1)
			go func(idx int, hh *workflowhost.Host) {
				defer wg.Done()
				for ticks := 0; ticks < 40; ticks++ {
					if err := hh.Tick(ctx); err != nil {
						emu.Lock()
						tickErrs++
						if firstErr == "" {
							firstErr = fmt.Sprintf("host%d: %v", idx, err)
						}
						emu.Unlock()
					}
					time.Sleep(2 * time.Millisecond)
				}
			}(hi, host)
		}
		wg.Wait()
		wallMS := durMS(time.Since(t0).Nanoseconds())
		done := 0
		for _, id := range ids {
			if st, err := h0.Instance(ctx, id); err == nil && st.Status == "completed" {
				done++
			}
		}
		peak, peakInst, calls, _ := rec.stats()
		_ = h0.Close()
		_ = h1.Close()
		rows = append(rows, Phase3ScaleRow{
			ExperimentID:    "P3-MULTIHOST-SHARED-DB-2",
			Kind:            "multi_host_shared_db_contention",
			Concurrency:     nInst,
			Completed:       done,
			Failed:          nInst - done,
			WallMS:          wallMS,
			ThroughputIPS:   round3(float64(done) * 1000 / max(wallMS, 0.001)),
			PeakActiveOps:   peak,
			PeakPerInstance: peakInst,
			FirstError:      firstErr,
			Notes:           fmt.Sprintf("UNSUPPORTED topology probe (host doc says 1 worker/DB): 2 hosts on 1 DB; tick_errors=%d total_handler_calls=%d (expected 40)", tickErrs, calls),
		})
	}

	_ = lf.Close()
	payload := map[string]any{
		"phase":            "Phase 3 - Concurrent Execution and Blocking",
		"stderr_log_bytes": fileSize(logFile),
		"results":          rows,
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	outPath := filepath.Join(outDir, "phase3_concurrency.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	os.Stderr = origStderr
	fmt.Fprintf(os.Stdout, "Phase 3 done (%d experiments) -> %s\n", len(rows), outPath)
	for _, r := range rows {
		fmt.Fprintf(os.Stdout, "  %-28s conc=%4d ok=%4d fail=%2d peak=%2d/inst=%d wall=%8.1fms tput=%7.1f/s tick_p50=%6.2fms lat_p50=%7.1fms %s\n",
			r.ExperimentID, r.Concurrency, r.Completed, r.Failed, r.PeakActiveOps, r.PeakPerInstance, r.WallMS, r.ThroughputIPS, r.TickLatencyMS.P50, r.LatencyMS.P50, r.FirstError)
	}
	return nil
}
