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
	"strings"
	"sync"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/qualification"
	"github.com/awis/awis/internal/workflowgen"
)

const (
	jobLimit    = 128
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
	cancel             context.CancelCauseFunc
	worker             sync.WaitGroup
}

type qualificationResult struct {
	ID           string                     `json:"id"`
	Check        string                     `json:"check"`
	Revision     string                     `json:"revision"`
	Status       string                     `json:"status"`
	Started      time.Time                  `json:"started"`
	ElapsedMS    int64                      `json:"elapsed_ms"`
	Output       string                     `json:"output,omitempty"`
	Truncated    bool                       `json:"truncated,omitempty"`
	Bundle       string                     `json:"bundle,omitempty"`
	Workflow     *workflowgen.Identity      `json:"workflow,omitempty"`
	SuiteSHA256  string                     `json:"suite_sha256,omitempty"`
	Build        string                     `json:"build,omitempty"`
	BinarySHA256 string                     `json:"binary_sha256,omitempty"`
	Execution    *processMetrics            `json:"execution,omitempty"`
	Cases        []qualification.CaseResult `json:"cases,omitempty"`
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
	lock, err := lockQualification(dir)
	if err != nil {
		return nil, err
	}
	return &Qualification{dir: dir, bin: bin, revision: sourceRevision(), lock: lock}, nil
}

func sourceRevision() string {
	if qualificationRevision != "" {
		return qualificationRevision
	}
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	revision, modified := "unknown", false
	for _, setting := range build.Settings {
		if setting.Key == "vcs.revision" {
			revision = setting.Value
		}
		if setting.Key == "vcs.modified" {
			modified = setting.Value == "true"
		}
	}
	if modified {
		return "unknown"
	}
	return revision
}

func (q *Qualification) Close() error {
	q.worker.Wait()
	return q.lock.Close()
}

func (q *Qualification) Serve(ctx context.Context, in io.ReadCloser, out io.WriteCloser, ws *workspace.Workspace) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return serve(ctx, in, out, append(developmentToolsWithQualification(ws, q),
		authoringToolOptional("qualification_start", "Start an installed check or compile and run a generated bundle with a declarative suite. Returns a persistent job ID. One active job.",
			false, []argument{{"check", "generated, workflow, concurrency, concurrency-bench, performance, or recovery", 24}},
			[]argument{{"bundle", "Published Go bundle (generated only).", 64},
				{"specification", "Original inline Go requirements (generated only).", workspace.MaxFileBytes},
				{"suite_json", "Declarative JSON suite described by discover (generated only).", workspace.MaxFileBytes}},
			func(call context.Context, args map[string]string) (any, error) {
				if args["check"] == "generated" {
					result, run, err := q.prepare(call, ws, args)
					if err != nil {
						return nil, err
					}
					return q.startJob(ctx, result, generatedJobTimeout, run)
				}
				if len(args) != 1 {
					return nil, developmentError("invalid_check_arguments")
				}
				return q.start(ctx, args["check"])
			}),
		authoringTool("qualification_result", "Retrieve persistent job status, assertions, and machine-readable metrics.",
			true, []argument{{"id", "Job ID returned by qualification_start", 14}},
			func(_ context.Context, args map[string]string) (any, error) { return q.result(args["id"]) }),
		authoringTool("qualification_cancel", "Request cancellation of the active job.",
			false, []argument{{"id", "Active job ID returned by qualification_start", 14}},
			func(_ context.Context, args map[string]string) (any, error) { return q.cancelJob(args["id"]) }),
		authoringTool("qualification_list", "List persistent campaign job IDs and summaries.",
			true, nil, func(_ context.Context, _ map[string]string) (any, error) { return q.list() }),
	), frameWriteLimit)
}

func (q *Qualification) start(ctx context.Context, name string) (any, error) {
	check, ok := approvedChecks[name]
	if !ok {
		return nil, developmentError("unknown_check")
	}
	return q.startJob(ctx, qualificationResult{Check: name}, jobTimeout, func(ctx context.Context, dir string, result *qualificationResult) error {
		args := append([]string{"-test.v", "-test.timeout=80s"}, check.args...)
		cmd := exec.CommandContext(ctx, filepath.Join(q.bin, check.binary), args...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LANG=C", "GOMAXPROCS=4"}
		configureQualificationProcess(cmd)
		output := &boundedOutput{}
		cmd.Stdout, cmd.Stderr = output, output
		err := cmd.Run()
		result.Output, result.Truncated = strings.ToValidUTF8(string(output.data), "�"), output.truncated
		if err != nil && output.data == nil {
			result.Output = "The approved check could not start."
		}
		return err
	})
}

type jobRunner func(context.Context, string, *qualificationResult) error

var errJobCanceled = errors.New("qualification canceled")

func (q *Qualification) startJob(ctx context.Context, result qualificationResult, timeout time.Duration, run jobRunner) (any, error) {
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
	result.ID, result.Revision, result.Status, result.Started = filepath.Base(dir), q.revision, "running", time.Now().UTC()
	if err := saveQualification(dir, result); err != nil {
		_ = os.RemoveAll(dir)
		return nil, developmentError("qualification_unavailable")
	}
	ctx, q.cancel = context.WithCancelCause(ctx)
	q.active = result.ID
	q.worker.Add(1)
	go func(result qualificationResult) {
		defer q.worker.Done()
		q.run(ctx, dir, timeout, run, result)
	}(result)
	return result, nil
}

func (q *Qualification) run(parent context.Context, dir string, timeout time.Duration, run jobRunner, result qualificationResult) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	err := run(ctx, dir, &result)
	q.mu.Lock()
	defer q.mu.Unlock()
	result.ElapsedMS = time.Since(result.Started).Milliseconds()
	switch {
	case errors.Is(context.Cause(parent), errJobCanceled):
		result.Status = "cancelled"
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		result.Status = "timed_out"
	case ctx.Err() != nil:
		result.Status = "interrupted"
	case err != nil:
		result.Status = "failed"
	default:
		result.Status = "passed"
	}
	q.cancel(nil)
	q.cancel = nil
	if err := saveQualification(dir, result); err != nil {
		fmt.Fprintln(os.Stderr, "AWIS could not persist qualification result")
	}
	q.active = ""
}

func (q *Qualification) result(id string) (any, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.readResult(id)
}

func (q *Qualification) readResult(id string) (qualificationResult, error) {
	if !jobID.MatchString(id) {
		return qualificationResult{}, developmentError("invalid_job_id")
	}
	data, err := os.ReadFile(filepath.Join(q.dir, id, "result.json"))
	if err != nil {
		return qualificationResult{}, developmentError("unknown_job")
	}
	var result qualificationResult
	if json.Unmarshal(data, &result) != nil {
		return qualificationResult{}, developmentError("qualification_unavailable")
	}
	if result.Status == "running" && q.active != id {
		result.Status = "interrupted"
	}
	return result, nil
}

func (q *Qualification) cancelJob(id string) (any, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	result, err := q.readResult(id)
	if err != nil {
		return nil, err
	}
	if q.active != id || q.cancel == nil {
		return result, nil
	}
	q.cancel(errJobCanceled)
	return map[string]string{"id": id, "status": "cancelling"}, nil
}

func (q *Qualification) list() (any, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	entries, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, developmentError("qualification_unavailable")
	}
	results := make([]qualificationResult, 0, min(len(entries), jobLimit))
	for _, entry := range entries {
		if !jobID.MatchString(entry.Name()) {
			continue
		}
		result, err := q.readResult(entry.Name())
		if err != nil {
			return nil, err
		}
		result.Cases, result.Output = nil, ""
		results = append(results, result)
	}
	return map[string]any{"jobs": results, "limit": jobLimit}, nil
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
	maxBytes  int
	data      []byte
	truncated bool
}

func (w *boundedOutput) Write(p []byte) (int, error) {
	capacity := w.maxBytes
	if capacity == 0 {
		capacity = outputLimit
	}
	limit := min(len(p), capacity-len(w.data))
	w.data = append(w.data, p[:limit]...)
	w.truncated = w.truncated || limit != len(p)
	return len(p), nil
}
