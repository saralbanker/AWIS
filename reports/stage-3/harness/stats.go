package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

type Summary struct {
	Count        int     `json:"count"`
	Min          float64 `json:"min"`
	P50          float64 `json:"p50"`
	P95          float64 `json:"p95"`
	P99          float64 `json:"p99"`
	Max          float64 `json:"max"`
	Mean         float64 `json:"mean"`
	StdDev       float64 `json:"stddev"`
	CV           float64 `json:"cv"`
	P95Reliable  bool    `json:"p95_sufficient_samples"` // >= 20
	P99Reliable  bool    `json:"p99_sufficient_samples"` // >= 100
}

func summarize(vals []float64) Summary {
	if len(vals) == 0 {
		return Summary{}
	}
	s := slices.Clone(vals)
	slices.Sort(s)
	sum := 0.0
	for _, v := range s {
		sum += v
	}
	mean := sum / float64(len(s))
	var sq float64
	for _, v := range s {
		d := v - mean
		sq += d * d
	}
	stddev := 0.0
	if len(s) > 1 {
		stddev = math.Sqrt(sq / float64(len(s)-1))
	}
	cv := 0.0
	if mean > 0 {
		cv = stddev / mean
	}
	pct := func(p float64) float64 {
		idx := int(math.Ceil(p*float64(len(s)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(s) {
			idx = len(s) - 1
		}
		return round3(s[idx])
	}
	return Summary{
		Count:       len(s),
		Min:         round3(s[0]),
		P50:         pct(0.50),
		P95:         pct(0.95),
		P99:         pct(0.99),
		Max:         round3(s[len(s)-1]),
		Mean:        round3(mean),
		StdDev:      round3(stddev),
		CV:          round3(cv),
		P95Reliable: len(s) >= 20,
		P99Reliable: len(s) >= 100,
	}
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

type ResourceSnap struct {
	RSSBytes      int64  `json:"rss_bytes"`
	HeapAlloc     uint64 `json:"heap_alloc_bytes"`
	HeapInuse     uint64 `json:"heap_inuse_bytes"`
	NumGoroutine  int    `json:"num_goroutine"`
	OpenFDs       int    `json:"open_fds"`
	UserCPUMS     float64 `json:"user_cpu_ms"`
	SysCPUMS      float64 `json:"sys_cpu_ms"`
	DBBytes       int64  `json:"db_bytes"`
	WALBytes      int64  `json:"wal_bytes"`
	SHMBytes      int64  `json:"shm_bytes"`
}

func readRSSBytes() int64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.ParseInt(fields[1], 10, 64)
				if err == nil {
					return kb * 1024
				}
			}
		}
	}
	return -1
}

func readOpenFDs() int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func takeResourceSnap(dbPath string) ResourceSnap {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	snap := ResourceSnap{
		RSSBytes:     readRSSBytes(),
		HeapAlloc:    ms.HeapAlloc,
		HeapInuse:    ms.HeapInuse,
		NumGoroutine: runtime.NumGoroutine(),
		OpenFDs:      readOpenFDs(),
		UserCPUMS:    round3(float64(ru.Utime.Sec)*1000 + float64(ru.Utime.Usec)/1000),
		SysCPUMS:     round3(float64(ru.Stime.Sec)*1000 + float64(ru.Stime.Usec)/1000),
	}
	if dbPath != "" && dbPath != ":memory:" {
		snap.DBBytes = fileSize(dbPath)
		snap.WALBytes = fileSize(dbPath + "-wal")
		snap.SHMBytes = fileSize(dbPath + "-shm")
	}
	return snap
}

func durMS(ns int64) float64 {
	return round3(float64(ns) / 1e6)
}

func stepID(i int) string {
	return fmt.Sprintf("s%04d", i)
}
