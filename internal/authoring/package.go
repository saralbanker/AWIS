// Package authoring creates validated V1 workflow packages and qualifies them
// with local fixtures. The runtime does not import this package.
package authoring

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/dsl"
	"github.com/awis/awis/internal/validate"
	"gopkg.in/yaml.v3"
)

const (
	maxDocument  = workspace.MaxFileBytes
	maxWait      = time.Minute
	namespace    = "author-fixture"
	intentFile   = "intent.yaml"
	workflowFile = "workflow.yaml"
	lockFile     = "awis.lock.json"
)

var (
	identifier = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
	fieldName  = regexp.MustCompile("^[a-z][a-z0-9_]{0,47}$")
)

type operationError struct {
	code string
	err  error
}

func (e *operationError) Error() string { return e.err.Error() }
func (e *operationError) Unwrap() error { return e.err }

func problem(code, message string, args ...any) error {
	return &operationError{code: code, err: fmt.Errorf(message, args...)}
}

// ErrorCode gives both transports the same stable error code.
func ErrorCode(err error) string {
	var op *operationError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &op):
		return op.code
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, workspace.ErrInvalidPath):
		return "invalid_path"
	case errors.Is(err, workspace.ErrExists):
		return "already_exists"
	case errors.Is(err, workspace.ErrTooLarge):
		return "input_too_large"
	case errors.Is(err, fs.ErrNotExist):
		return "not_found"
	default:
		return "operation_failed"
	}
}

type intent struct {
	SchemaVersion int        `yaml:"schema_version"`
	Kind          string     `yaml:"kind"`
	ID            string     `yaml:"id"`
	Version       string     `yaml:"version"`
	Name          string     `yaml:"name"`
	WaitTimeout   string     `yaml:"wait_timeout,omitempty"`
	Graph         *graphSpec `yaml:"graph,omitempty"`
}

// PackageInfo identifies the exact artifact bytes accepted for fixture execution.
type PackageInfo struct {
	ID             string   `json:"id"`
	Version        string   `json:"version"`
	IntentSHA256   string   `json:"intent_sha256"`
	WorkflowSHA256 string   `json:"workflow_sha256"`
	Components     []string `json:"components"`
}

type lock struct {
	SchemaVersion int `json:"schema_version"`
	PackageInfo
}

type bundle struct {
	info     PackageInfo
	files    map[string][]byte
	def      *core.WorkflowDefinition
	inputs   map[string]string
	signals  map[string]map[string]string
	handlers []core.StepHandler
}

// Create reads a workspace-relative intent and publishes a new package.
func Create(ctx context.Context, ws *workspace.Workspace, intentPath, out string) (PackageInfo, error) {
	raw, err := ws.Read(intentPath)
	if err != nil {
		return PackageInfo{}, err
	}
	return CreateBytes(ctx, ws, raw, out)
}

// CreateBytes is the same creation operation with an inline intent.
func CreateBytes(ctx context.Context, ws *workspace.Workspace, raw []byte, out string) (PackageInfo, error) {
	if err := ctx.Err(); err != nil {
		return PackageInfo{}, err
	}
	b, err := build(raw)
	if err != nil {
		return PackageInfo{}, err
	}
	if err := ws.Publish(ctx, out, b.files); err != nil {
		return PackageInfo{}, err
	}
	return b.info, nil
}

// Render validates a fixture intent and returns its canonical package in memory.
func Render(raw []byte) (map[string][]byte, error) {
	b, err := build(raw)
	return b.files, err
}

// Validate checks the published bytes against the trusted generator. A matching
// digest in the lock alone cannot authorize a modified workflow.
func Validate(ctx context.Context, ws *workspace.Workspace, directory string) (PackageInfo, error) {
	b, err := load(ctx, ws, directory)
	if err != nil {
		return PackageInfo{}, err
	}
	return b.info, nil
}

func load(ctx context.Context, ws *workspace.Workspace, directory string) (bundle, error) {
	if err := ctx.Err(); err != nil {
		return bundle{}, err
	}
	// Do not clean untrusted directory input before the workspace checks it.
	raw, err := ws.Read(directory + "/" + intentFile)
	if err != nil {
		return bundle{}, err
	}
	b, err := build(raw)
	if err != nil {
		return bundle{}, problem("invalid_package", "package intent failed validation")
	}
	for _, name := range []string{intentFile, workflowFile, lockFile} {
		actual, err := ws.Read(directory + "/" + name)
		if err != nil {
			return bundle{}, err
		}
		if !bytes.Equal(actual, b.files[name]) {
			return bundle{}, problem("invalid_package", "%s does not match the generated package", name)
		}
	}
	return b, ctx.Err()
}

func build(raw []byte) (bundle, error) {
	return buildWithCatalog(raw, namespace, func(ref string, _ int) (componentBinding, error) { return resolveComponent(ref) })
}

func buildWithCatalog(raw []byte, ns string, resolve func(string, int) (componentBinding, error)) (bundle, error) {
	if len(raw) > maxDocument {
		return bundle{}, problem("input_too_large", "intent exceeds %d bytes", maxDocument)
	}
	var in intent
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&in); err != nil {
		return bundle{}, problem("invalid_intent", "intent must be valid YAML and contain only supported fields")
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		return bundle{}, problem("invalid_intent", "intent must contain one YAML document")
	}
	// Version 2 is reserved for application graphs. Never expose host
	// bindings, retries or parallelism to the bounded fixture interpreter.
	extended := in.SchemaVersion == 2 && ns != namespace && in.Kind == "graph"
	if in.SchemaVersion != 1 && !extended {
		return bundle{}, problem("invalid_intent", "unsupported intent schema for the selected authoring profile")
	}
	if !identifier.MatchString(in.ID) || len(in.Version) > 32 || len(in.Name) == 0 || len(in.Name) > 100 {
		return bundle{}, problem("invalid_intent", "provide a valid id, a semantic version and a name of up to 100 bytes")
	}

	b, source, err := compile(in, func(ref string) (componentBinding, error) { return resolve(ref, in.SchemaVersion) })
	if err != nil {
		return bundle{}, err
	}
	source.Namespace = ns
	intentBytes, err := yaml.Marshal(in)
	if err != nil {
		return bundle{}, err
	}
	workflowBytes, err := yaml.Marshal(source)
	if err != nil {
		return bundle{}, err
	}
	def, err := dsl.Parse(bytes.NewReader(workflowBytes), workflowFile)
	if err != nil {
		return bundle{}, problem("invalid_workflow", "generated workflow failed V1 parsing: %v", err)
	}
	if issues := validate.Validate(*def); len(issues) > 0 {
		return bundle{}, problem("invalid_workflow", "V1 validation failed: %s (%s)", issues[0].Message, issues[0].Field)
	}

	b.def = def
	b.info.ID = def.ID
	b.info.Version = string(def.Version)
	b.info.IntentSHA256 = sum(intentBytes)
	b.info.WorkflowSHA256 = sum(workflowBytes)
	lockBytes, err := json.MarshalIndent(lock{SchemaVersion: 1, PackageInfo: b.info}, "", "  ")
	if err != nil {
		return bundle{}, err
	}
	b.files = map[string][]byte{
		intentFile:   intentBytes,
		workflowFile: workflowBytes,
		lockFile:     append(lockBytes, '\n'),
	}
	return b, nil
}

func sum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

type workflowSource struct {
	SchemaVersion int                 `yaml:"schema_version"`
	ID            string              `yaml:"id"`
	Version       string              `yaml:"version"`
	Namespace     string              `yaml:"namespace"`
	Name          string              `yaml:"name"`
	Triggers      []map[string]string `yaml:"triggers"`
	Initial       string              `yaml:"initial_step"`
	Steps         []stepSource        `yaml:"steps"`
	Transitions   []edgeSource        `yaml:"transitions"`
	Finals        []string            `yaml:"final_steps"`
	Compensation  *compensationSource `yaml:"compensation,omitempty"`
}

type compensationSource struct {
	Steps []undoSource `yaml:"steps"`
}

type undoSource struct {
	StepID  string `yaml:"step_id"`
	Handler string `yaml:"undo_handler"`
}

type stepSource struct {
	ID      string                       `yaml:"id"`
	Name    string                       `yaml:"name"`
	Type    string                       `yaml:"type"`
	Handler string                       `yaml:"handler,omitempty"`
	Inputs  map[string]string            `yaml:"inputs,omitempty"`
	Outputs map[string]map[string]string `yaml:"outputs,omitempty"`
	Timeout string                       `yaml:"timeout,omitempty"`
	Retry   *retrySource                 `yaml:"retry,omitempty"`
	Wait    map[string]string            `yaml:"wait_signal,omitempty"`
}

type retrySource struct {
	Attempts        int      `yaml:"attempts"`
	Backoff         string   `yaml:"backoff"`
	RetryableErrors []string `yaml:"retryable_errors"`
}

type edgeSource struct {
	From      string `yaml:"from"`
	To        string `yaml:"to"`
	Condition string `yaml:"condition,omitempty"`
	OnError   bool   `yaml:"on_error,omitempty"`
}

func workflowHeader(in intent) workflowSource {
	return workflowSource{
		SchemaVersion: 1, ID: in.ID, Version: in.Version, Name: in.Name, Namespace: namespace,
		Triggers: []map[string]string{{"type": "manual"}},
	}
}

func outputDeclarations(fields map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(fields))
	for key, typ := range fields {
		out[key] = map[string]string{"type": typ}
	}
	return out
}

func normalizeTimeout(raw string) (time.Duration, error) {
	if raw == "" {
		return 3 * time.Second, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Second || d > maxWait {
		return 0, problem("invalid_intent", "signal wait timeout must be between 1s and %s", maxWait)
	}
	return d, nil
}
