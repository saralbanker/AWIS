package authormcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sync"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
)

const (
	jobLimit    = 64
	outputLimit = 8192
	jobTimeout  = 90 * time.Second
)

type approvedCheck struct {
	binary string
	args   []string
}

var approvedChecks = map[string]approvedCheck{
	"workflow":          {"reservation.test", []string{"-test.run=^TestWorkshopReservation$"}},
	"concurrency":       {"engine.test", []string{"-test.run=^TestLA_C4b_ConcurrentTicksAreSerialized$"}},
	"concurrency-bench": {"engine.test", []string{"-test.run=^$", "-test.bench=^BenchmarkQualificationConcurrentTicks$", "-test.benchtime=1x"}},
	"performance":       {"engine.test", []string{"-test.run=^$", "-test.bench=^BenchmarkNFRP02NativeDispatch$", "-test.benchtime=1x"}},
	"recovery":          {"engine.test", []string{"-test.run=^TestRestart_InFlightStepCrashRecovery_WithRetry$"}},
}

// The managed installer sets this from the source checkout used for the build.
var qualificationRevision string

var jobID = regexp.MustCompile(`^job-[0-9]{1,10}$`)

type Qualification struct {
	dir, bin, revision string
	lock               *os.File
	mu                 sync.Mutex
	active             string
	worker             sync.WaitGroup
}

type qualificationResult struct {
	ID        string    `json:"id"`
	Check     string    `json:"check"`
	Revision  string    `json:"revision"`
	Status    string    `json:"status"`
	Started   time.Time `json:"started"`
	ElapsedMS int64     `json:"elapsed_ms"`
	Output    string    `json:"output,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
}

func OpenQualification(dir string) (*Qualification, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("qualification directory must exist with mode 0700")
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	bin := filepath.Dir(self)
	for _, name := range []string{"reservation.test", "engine.test"} {
		info, err := os.Lstat(filepath.Join(bin, name))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return nil, fmt.Errorf("missing approved executable %s", name)
		}
	}
	revision := qualificationRevision
	if revision == "" {
		revision = "unknown"
		if build, ok := debug.ReadBuildInfo(); ok {
			for _, setting := range build.Settings {
				if setting.Key == "vcs.revision" {
					revision = setting.Value
				}
			}
		}
	}
	lock, err := lockQualification(dir)
	if err != nil {
		return nil, err
	}
	return &Qualification{dir: dir, bin: bin, revision: revision, lock: lock}, nil
}

func (q *Qualification) Close() error {
	q.worker.Wait()
	return q.lock.Close()
}

func (q *Qualification) Serve(ctx context.Context, in io.ReadCloser, out io.WriteCloser, ws *workspace.Workspace) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return serve(ctx, in, out, append(developmentTools(ws),
		authoringTool("qualification_start", "Run an installed AWIS check. Select workflow, concurrency, concurrency-bench, performance, or recovery. Returns a persistent job ID. One job runs at a time.",
			false, []argument{{"check", "workflow, concurrency, concurrency-bench, performance, or recovery", 24}},
			func(_ context.Context, args map[string]string) (any, error) { return q.start(ctx, args["check"]) }),
		authoringTool("qualification_result", "Retrieve status and bounded output for an approved job.",
			true, []argument{{"id", "Job ID returned by qualification_start", 14}},
			func(_ context.Context, args map[string]string) (any, error) { return q.result(args["id"]) }),
	), frameWriteLimit)
}

func (q *Qualification) start(ctx context.Context, name string) (any, error) {
	check, ok := approvedChecks[name]
	if !ok {
		return nil, developmentError("unknown_check")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active != "" {
		return nil, developmentError("qualification_busy")
	}
	entries, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, developmentError("qualification_unavailable")
	}
	// The directory also contains the process lock. This cap requires explicit
	// operator archival and avoids silently deleting qualification evidence.
	if len(entries) >= jobLimit+1 {
		return nil, developmentError("qualification_archive_required")
	}
	dir, err := os.MkdirTemp(q.dir, "job-")
	if err != nil {
		return nil, developmentError("qualification_unavailable")
	}
	result := qualificationResult{
		ID: filepath.Base(dir), Check: name, Revision: q.revision, Status: "running", Started: time.Now().UTC(),
	}
	if err := saveQualification(dir, result); err != nil {
		_ = os.RemoveAll(dir)
		return nil, developmentError("qualification_unavailable")
	}
	q.active = result.ID
	q.worker.Add(1)
	go func() {
		defer q.worker.Done()
		q.run(ctx, dir, check, result)
	}()
	return result, nil
}

func (q *Qualification) run(ctx context.Context, dir string, check approvedCheck, result qualificationResult) {
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	args := append([]string{"-test.v", "-test.timeout=80s"}, check.args...)
	cmd := exec.CommandContext(ctx, filepath.Join(q.bin, check.binary), args...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LANG=C", "GOMAXPROCS=4"}
	configureQualificationProcess(cmd)
	output := &boundedOutput{}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	result.ElapsedMS = time.Since(result.Started).Milliseconds()
	result.Output, result.Truncated = string(output.data), output.truncated
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.Status = "timed_out"
	case ctx.Err() != nil:
		result.Status = "interrupted"
	case err != nil:
		result.Status = "failed"
		if output.data == nil {
			result.Output = "The approved check could not start."
		}
	default:
		result.Status = "passed"
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := saveQualification(dir, result); err != nil {
		fmt.Fprintln(os.Stderr, "AWIS could not persist qualification result")
	}
	q.active = ""
}

func (q *Qualification) result(id string) (any, error) {
	if !jobID.MatchString(id) {
		return nil, developmentError("invalid_job_id")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(q.dir, id, "result.json"))
	if err != nil {
		return nil, developmentError("unknown_job")
	}
	var result qualificationResult
	if json.Unmarshal(data, &result) != nil {
		return nil, developmentError("qualification_unavailable")
	}
	if result.Status == "running" && q.active != id {
		result.Status = "interrupted"
	}
	return result, nil
}

func saveQualification(dir string, result qualificationResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".result")
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "result.json"))
}

type boundedOutput struct {
	data      []byte
	truncated bool
}

func (w *boundedOutput) Write(p []byte) (int, error) {
	limit := min(len(p), outputLimit-len(w.data))
	w.data = append(w.data, p[:limit]...)
	w.truncated = w.truncated || limit != len(p)
	return len(p), nil
}
