package authormcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/qualification"
	"github.com/awis/awis/internal/workflowgen"
)

const (
	compileTimeout      = 120 * time.Second
	executionTimeout    = 75 * time.Second
	generatedJobTimeout = compileTimeout + executionTimeout + 5*time.Second
	suiteOutputLimit    = 96 << 10
)

type processMetrics struct {
	WallMS       int64 `json:"wall_ms"`
	UserCPUMS    int64 `json:"user_cpu_ms"`
	SystemCPUMS  int64 `json:"system_cpu_ms"`
	PeakRSSBytes int64 `json:"peak_rss_bytes"`
}

//go:embed qualification_suite_test.go.txt
var suiteHarness []byte

func (q *Qualification) prepare(ctx context.Context, ws *workspace.Workspace, args map[string]string) (qualificationResult, jobRunner, error) {
	failure := qualificationResult{}
	if len(args) != 4 {
		return failure, nil, developmentError("invalid_check_arguments")
	}
	if !q.generatedConfigured() {
		return failure, nil, developmentError("sandbox_unavailable")
	}
	pkg, err := workflowgen.Build([]byte(args["specification"]))
	if err != nil {
		return failure, nil, inputDiagnostic{"invalid_requirements", err.Error()}
	}
	if _, err := pkg.Verify(ctx, ws, args["bundle"]); err != nil {
		return failure, nil, developmentError("evidence_mismatch")
	}
	view, err := pkg.Inspect("")
	if err != nil {
		return failure, nil, err
	}
	suite, err := qualification.Parse(args["suite_json"], view)
	if err != nil {
		return failure, nil, inputDiagnostic{"invalid_suite", err.Error()}
	}
	payload, err := json.Marshal(suite)
	if err != nil {
		return failure, nil, err
	}
	result := qualificationResult{
		Check: "generated", Bundle: args["bundle"], Workflow: &pkg.Identity,
		SuiteSHA256: fmt.Sprintf("%x", sha256.Sum256(payload)), Build: "pending",
	}
	return result, func(ctx context.Context, dir string, result *qualificationResult) error {
		return q.runGenerated(ctx, dir, result, pkg, payload, args["specification"])
	}, nil
}

func (q *Qualification) runGenerated(ctx context.Context, dir string, r *qualificationResult, pkg *workflowgen.Package, suite []byte, specification string) error {
	r.Build = "failed"
	build := filepath.Join(dir, "build")
	if err := os.Mkdir(build, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(build)
	for name, data := range pkg.Files {
		if err := os.WriteFile(filepath.Join(build, name), data, 0600); err != nil {
			return err
		}
	}
	for name, data := range map[string][]byte{
		"simulation_test.go": pkg.SimulationAdapter(),
		"suite_test.go":      suiteHarness,
	} {
		if err := os.WriteFile(filepath.Join(build, name), data, 0600); err != nil {
			return err
		}
	}
	// Persist the exact normalized declarative input, never a caller file path.
	if err := os.WriteFile(filepath.Join(dir, "suite.json"), suite, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "requirements.json"), []byte(specification), 0600); err != nil {
		return err
	}

	compileCtx, cancelCompile := context.WithTimeout(ctx, compileTimeout)
	err := q.compileGenerated(compileCtx, build, r)
	if errors.Is(compileCtx.Err(), context.DeadlineExceeded) {
		err = compileCtx.Err()
	}
	cancelCompile()
	if err != nil {
		return err
	}
	binary := filepath.Join(build, "suite.test")
	data, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	r.BinarySHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	r.Build = "compiled"

	runCtx, cancelRun := context.WithTimeout(ctx, executionTimeout)
	defer cancelRun()
	input := pkg.WorkflowSHA256 + "\n" + string(suite)
	out, err := q.executeGenerated(runCtx, binary, input, r)
	if strings.Contains(out, "\n--- PASS: TestGeneratedDefinitionCompiles ") {
		r.Build = "contract_passed"
	}
	if err == nil && r.Build != "contract_passed" {
		err = errors.New("generated contract did not pass")
	}
	for _, line := range strings.Split(out, "\n") {
		if raw, found := strings.CutPrefix(line, "AWIS_SUITE_RESULT "); found {
			var receipt struct {
				processMetrics
				Cases []qualification.CaseResult `json:"cases"`
			}
			if json.Unmarshal([]byte(raw), &receipt) != nil || receipt.PeakRSSBytes <= 0 {
				return errors.New("invalid suite receipt")
			}
			receipt.WallMS = r.Execution.WallMS
			r.Cases, r.Execution = receipt.Cases, &receipt.processMetrics
			break
		}
	}
	if len(r.Cases) == 0 && err == nil {
		return errors.New("missing suite receipt")
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return runCtx.Err()
	}
	return err
}

// Stage diagnostics are emitted by tools running inside the minimal mounts.
func captureStage(r *qualificationResult, prefix string, output *boundedOutput) {
	r.Output = prefix + strings.ToValidUTF8(string(bytes.TrimSpace(output.data)), "�")
	r.Truncated = output.truncated
}

func (q *Qualification) discovery() map[string]any {
	return map[string]any{
		"mode": "managed", "revision": q.revision,
		"operations":           []string{"qualification_start", "qualification_result", "qualification_cancel", "qualification_list"},
		"checks":               []string{"generated", "workflow", "concurrency", "concurrency-bench", "performance", "recovery"},
		"generated_configured": q.generatedConfigured(),
		"input_policy":         "Go requirements and declarative suite JSON only. Application-supplied Go source, commands, paths and external effects are disabled.",
		"limits": map[string]any{
			"active_jobs": 1, "retained_jobs": jobLimit, "approved_job_seconds": int(jobTimeout.Seconds()),
			"compile_seconds": int(compileTimeout.Seconds()), "execution_seconds": int(executionTimeout.Seconds()),
			"input_bytes_per_field": workspace.MaxFileBytes, "cases": qualification.MaxCases,
			"instances_per_case": qualification.MaxInstances, "adapter_delay_ms": qualification.MaxDelayMS,
			"compile_cpu_seconds_per_process": 75, "compile_address_space_bytes_per_process": 4 << 30,
			"compile_scratch_bytes": 512 << 20, "compile_file_bytes": 64 << 20,
			"value_bytes": qualification.MaxValue, "execution_cpu_seconds": 35, "execution_address_space_bytes": 2 << 30,
			"execution_scratch_bytes": 48 << 20, "execution_file_bytes": 12 << 20, "execution_open_files": 128,
		},
		"requirements_example": json.RawMessage(`{"schema_version":2,"namespace":"campaign","id":"echo","version":"1.0.0","name":"Echo","inputs":["value"],"steps":[{"id":"echo","effect":"pure","inputs":{"value":"workflow.inputs.value"},"outputs":{"value":"string"}}]}`),
		"requirements_schema": map[string]string{
			"workflow": "schema_version 1 or 2, namespace/id lowercase hyphens, semantic version, name, inputs (string ports), optional input_types (v2 string|boolean), 1–16 steps, optional routes (defaults to sequential).",
			"native":   "id, effect pure|simulated|extension, inputs (local port to workflow.inputs.PORT or steps.ID.outputs.PORT), outputs (port to string|boolean), v2 timeout, max_attempts 1–5, compensate:true for eligible simulated steps.",
			"signal":   "v2 id, wait_timeout and outputs only.",
			"route":    "from, to, optional on_error:true or when:{output,equals:boolean}. Validate topology before generation.",
		},
		"suite_example": json.RawMessage(`{"cases":[{"name":"passes","inputs":{"value":"example"},"adapters":{"echo":{"copy":{"value":"value"}}},"expect":{"status":"completed","outputs":{"echo":{"value":"example"}},"events":[{"type":"StepCompleted","step":"echo","attempt":1}]}},{"name":"fails","inputs":{"value":"example"},"adapters":{"echo":{"fail_attempts":1}},"expect":{"status":"failed","events":[{"type":"StepFailed","step":"echo","code":"handler_error"}]}}]}`),
		"suite_schema": map[string]string{
			"case":     "name, inputs, adapters, expect. Optional instances (default 1; sets concurrent admissions on one host), signals (step ID to typed payload), restart_at_wait (single instance; closes and reopens SQLite at that wait before signalling).",
			"adapters": "Map native IDs and undo-STEP IDs to optional inputs (assertions), outputs (constants), copy (output port to typed input port), delay_ms, fail_attempts (fail the first N attempts). Provide all output ports on any possibly successful operation.",
			"expect":   "status and optional outputs (step to expected port values), events (ordered subsequence; type and optional step, code, attempt), undo (ordered forward step IDs), min_parallel (within one instance).",
		},
	}
}
