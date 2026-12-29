package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/workflowgen"
)

// Only this explicit local command invokes Go. Neither workflowgen nor the
// MCP transports can execute workspace code. Treat the module, dependencies,
// environment, tests and Go toolchain as trusted.
var (
	packagePath      = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)
	errQualification = errors.New("qualification failed")
)

const smokeTest = "TestGeneratedDefinitionCompiles"

type qualification struct {
	workflowgen.Report
	App                string            `json:"application"`
	Test               string            `json:"test"`
	Evidence           string            `json:"evidence_directory"`
	Go                 string            `json:"toolchain,omitempty"`
	Contract           string            `json:"contract_test"`
	WorkflowDependency bool              `json:"workflow_in_application_build"`
	SetupChecked       bool              `json:"setup_control_passed"`
	HandlerExecuted    bool              `json:"handler_executed"`
	TestsPassed        int               `json:"tests_and_subtests_passed"`
	BinarySHA256       map[string]string `json:"binary_sha256"`
	Failure            string            `json:"failure,omitempty"`
}

func goPackage(path string) string {
	if path == "." {
		return path
	}
	return "./" + path
}

// Match Go's test discovery while keeping -run a single anchored identifier.
func validTestName(name string) bool {
	suffix, ok := strings.CutPrefix(name, "Test")
	first, _ := utf8.DecodeRuneInString(suffix)
	return ok && len(name) <= 128 && token.IsIdentifier(name) && !unicode.IsLower(first) && name != smokeTest
}

func (o options) qualify(ctx context.Context, ws *workspace.Workspace, p *workflowgen.Package, raw []byte) (any, error) {
	if !validTestName(o.test) {
		return nil, fmt.Errorf("%w: -test requires one exact top-level application TestName, distinct from the generated smoke check", errQualification)
	}
	if o.app == o.out || (o.app != "." && !packagePath.MatchString(o.app)) || !packagePath.MatchString(o.out) || strings.Contains(o.out, "...") || strings.Contains(o.app, "...") {
		return nil, fmt.Errorf("%w: use distinct workspace package directories for -app and -out; patterns are not allowed", errQualification)
	}
	if o.app != "." {
		if _, err := ws.Names(o.app, 1); err != nil {
			return nil, fmt.Errorf("open application %q: %w", o.app, err)
		}
	}
	report, err := p.Verify(ctx, ws, o.out)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "awis-go-qualification-")
	if err != nil {
		return nil, err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	q := &qualification{Report: report, App: o.app, Test: o.test, Evidence: dir, Contract: "not_run", BinarySHA256: map[string]string{}}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	err = q.run(ctx, o)
	if err == nil {
		current, readErr := ws.Read(o.spec)
		switch {
		case readErr != nil:
			err = readErr
		case !bytes.Equal(raw, current):
			err = errors.New("requirements changed during qualification")
		default:
			_, err = p.Verify(ctx, ws, o.out)
		}
		if err != nil {
			q.Status.Integrity = "changed"
		}
	}
	if err != nil {
		q.Failure = err.Error()
		if q.Status.Application == "running" {
			q.Status.Application = "failed"
		}
	} else if !q.WorkflowDependency {
		q.Status.Application = "fixture_test_passed"
	} else {
		q.Status.Application = "declared_test_passed"
	}
	b, writeErr := json.MarshalIndent(q, "", "  ")
	if writeErr == nil {
		writeErr = os.WriteFile(filepath.Join(dir, "report.json"), append(b, '\n'), 0600)
	}
	if fail := errors.Join(err, writeErr); fail != nil {
		return nil, fmt.Errorf("%w: %w; see %s", errQualification, fail, dir)
	}
	return q, nil
}

func (q *qualification) run(ctx context.Context, o options) error {
	// Name each operation so a failed build never looks like a failed test.
	command := func(label string, args ...string) error {
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = o.root
		cmd.Env = append(cmd.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GONOPROXY=none")
		cmd.WaitDelay = 5 * time.Second
		out, err := os.OpenFile(q.path(label), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()
		diag, err := os.OpenFile(q.path(label+".stderr"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer func() { _ = diag.Close() }()
		cmd.Stdout, cmd.Stderr = out, diag
		if err = cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w%s", label, err, q.detail(label))
		}
		return nil
	}
	if err := command("version", "version"); err != nil {
		return err
	}
	version, err := os.ReadFile(q.path("version"))
	if err != nil {
		return err
	}
	q.Go = strings.TrimSpace(string(version))
	generated, app := goPackage(o.out), goPackage(o.app)
	if err = command("package", "list", "-mod=readonly", "-f", "{{.ImportPath}}", generated); err != nil {
		return err
	}
	name, err := os.ReadFile(q.path("package"))
	if err != nil {
		return err
	}
	pkg := strings.TrimSpace(string(name))
	if pkg == "" || strings.ContainsAny(pkg, ",\n\r ") || strings.Contains(pkg, "...") {
		return fmt.Errorf("expected one generated Go import path, got %q", pkg)
	}
	q.Contract = "failed"
	if err = command("contract.jsonl", "test", "-mod=readonly", "-trimpath", "-count=1", "-timeout=2m", "-json", "-o", q.path("contract.test"), "-run", "^"+smokeTest+"$", generated); err != nil {
		return err
	}
	if _, err = q.checkLog("contract.jsonl", smokeTest); err != nil {
		return err
	}
	q.BinarySHA256["contract.test"], err = fileDigest(q.path("contract.test"))
	if err != nil {
		return err
	}
	q.Contract = "passed"
	q.Status.Build = "failed"
	if err = command("consumer", "list", "-mod=readonly", "-json=GoFiles,CgoFiles,Deps", app); err != nil {
		return err
	}
	info, err := os.ReadFile(q.path("consumer"))
	if err != nil {
		return err
	}
	var consumer struct{ GoFiles, CgoFiles, Deps []string }
	if err = json.Unmarshal(info, &consumer); err != nil {
		return err
	}
	q.WorkflowDependency = slices.Contains(consumer.Deps, pkg)
	if len(consumer.GoFiles)+len(consumer.CgoFiles) == 0 {
		q.Status.Build = "not_applicable_test_only"
	} else {
		if err = command("build", "build", "-mod=readonly", "-trimpath", "-o", os.DevNull, app); err != nil {
			return err
		}
		q.Status.Build = "passed"
	}
	q.Status.Application = "running"
	return q.runConsumer(command, app, o.test, pkg)
}

// Run the same test binary without selecting a test. Activity from init
// or TestMain would otherwise qualify an unrelated test. This assumes a
// trusted suite with deterministic setup. There is no per-test coverage
// guarantee for conditional hooks or background goroutines.
type goCommand func(string, ...string) error

func (q *qualification) runConsumer(command goCommand, app, test, pkg string) error {
	flags := []string{"test", "-mod=readonly", "-trimpath", "-covermode=atomic", "-coverpkg=" + pkg}
	for _, pass := range []struct{ label, selected, profile, functions string }{
		{"control", "", "control.out", "control-functions"},
		{"application", test, "cover.out", "functions"},
	} {
		log, binary := pass.label+".jsonl", pass.label+".test"
		if err := command(log, append(flags, "-count=1", "-json", "-timeout=2m", "-o", q.path(binary), "-coverprofile="+q.path(pass.profile), "-run", "^"+pass.selected+"$", app)...); err != nil {
			return err
		}
		n, err := q.checkLog(log, pass.selected)
		if err != nil {
			return err
		}
		sum, err := fileDigest(q.path(binary))
		if err != nil {
			return err
		}
		q.BinarySHA256[binary] = sum
		if err = command(pass.functions, "tool", "cover", "-func="+q.path(pass.profile)); err != nil {
			return err
		}
		coverage, err := os.ReadFile(q.path(pass.functions))
		if err != nil {
			return err
		}
		hit, err := handlerCoverage(string(coverage), pkg)
		if err != nil {
			return err
		}
		if pass.label == "control" {
			if hit {
				return fmt.Errorf("setup executed a generated handler from %s with no test selected; keep workflow execution inside %s", pkg, test)
			}
			q.SetupChecked = true
			continue
		}
		if sum != q.BinarySHA256["control.test"] {
			return errors.New("application test binary changed between setup control and selected test")
		}
		if !hit {
			return fmt.Errorf("%s did not execute a generated handler from %s; select an application test that drives this workflow", test, pkg)
		}
		q.TestsPassed = n
		q.HandlerExecuted = true
	}
	if err := os.Remove(q.path("control.test")); err != nil {
		return err
	}
	// Compare the build after the selected test even if its workspace
	// changes would still satisfy the same generated Go signatures.
	if err := command("rebuild", append(flags, "-c", "-o", q.path("after.test"), app)...); err != nil {
		return err
	}
	after, err := fileDigest(q.path("after.test"))
	if err != nil {
		return err
	}
	if after != q.BinarySHA256["application.test"] {
		return errors.New("application test binary changed during qualification; check source and build inputs")
	}
	return os.Remove(q.path("after.test"))
}

// The generated Execute method is a single statement. Require the record
// for the exact selected package, in both the control and named test.
func handlerCoverage(coverage, pkg string) (bool, error) {
	for line := range strings.SplitSeq(coverage, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && strings.HasPrefix(fields[0], pkg+"/bindings_gen.go:") && fields[1] == "Execute" {
			switch fields[2] {
			case "100.0%":
				return true, nil
			case "0.0%":
				return false, nil
			}
		}
	}
	return false, fmt.Errorf("missing generated handler coverage for %s; check that this consumer imports the selected package", pkg)
}

func (q *qualification) path(name string) string { return filepath.Join(q.Evidence, name) }

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (q *qualification) checkLog(label, name string) (int, error) {
	f, err := os.Open(q.path(label))
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	return checkTestEvents(f, name)
}

// An empty name denotes the package setup control. Normal tests need
// exactly one matching root. Internal and external Go test packages can
// both declare the same name and go test will happily run both.
func checkTestEvents(r io.Reader, name string) (int, error) {
	dec := json.NewDecoder(r)
	var started, passed, pkgPassed bool
	count := 0
	for {
		var e struct{ Action, Test string }
		err := dec.Decode(&e)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, err
		}
		if e.Test != "" && (name == "" || e.Test != name && !strings.HasPrefix(e.Test, name+"/")) {
			return 0, fmt.Errorf("unexpected test %q while selecting %q", e.Test, name)
		}
		switch e.Action {
		case "run":
			if e.Test == name {
				if started {
					return 0, fmt.Errorf("more than one test named %q; use a unique top-level name", name)
				}
				started = true
			}
		case "pass":
			if e.Test == "" {
				pkgPassed = true
				continue
			}
			if !started || passed {
				return 0, fmt.Errorf("unexpected test result for %q", e.Test)
			}
			count++
			if e.Test == name {
				passed = true
			}
		case "fail", "skip":
			return 0, fmt.Errorf("unaccepted test outcome %s for %q; run the complete named test", e.Action, e.Test)
		}
	}
	if !pkgPassed || name != "" && !passed {
		return 0, fmt.Errorf("missing execution of %q; use an exact top-level Go test name", name)
	}
	return count, nil
}

func (q *qualification) detail(label string) string {
	f, err := os.Open(q.path(label + ".stderr"))
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	b, _ := io.ReadAll(io.LimitReader(f, 1024))
	if msg := strings.TrimSpace(string(b)); msg != "" {
		return ": " + msg
	}
	if !strings.HasSuffix(label, ".jsonl") {
		return ""
	}
	log, err := os.Open(q.path(label))
	if err != nil {
		return ""
	}
	defer func() { _ = log.Close() }()
	scan := bufio.NewScanner(log)
	for scan.Scan() {
		var e struct{ Action, Test string }
		if json.Unmarshal(scan.Bytes(), &e) == nil && e.Action == "fail" && e.Test != "" {
			return ": " + e.Test + " failed"
		}
	}
	return ""
}
