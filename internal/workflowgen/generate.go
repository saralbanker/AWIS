// Package workflowgen renders experimental Go source packages for AWIS.
package workflowgen

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"go/format"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

//go:embed templates/*
var templates embed.FS

var sources = template.Must(template.New("").Funcs(template.FuncMap{
	"name": goName, "quote": strconv.Quote, "heading": markdownHeading,
	"goType": goType,
}).ParseFS(templates, "templates/*"))

func goType(kind string) string {
	if kind == "boolean" {
		return "bool"
	}
	return "string"
}

const (
	timeout = "2s"
	profile = "experimental-go-fixture-v1"
)

// Generate reads requirements and publishes a fresh package inside an existing
// workspace. For regeneration use a new destination and review the differences.
func Generate(ctx context.Context, root, requirements, destination string) error {
	ws, err := workspace.Open(root)
	if err != nil {
		return err
	}
	defer func() { _ = ws.Close() }()

	raw, err := ws.Read(requirements)
	if err != nil {
		return fmt.Errorf("read requirements: %w", err)
	}
	files, err := Render(raw)
	if err != nil {
		return err
	}
	return ws.Publish(ctx, destination, files)
}

// Render validates requirements against the existing host compiler and returns
// independent source artifacts. It has no filesystem or provider dependencies.
func Render(raw []byte) (map[string][]byte, error) {
	pkg, err := Build(raw)
	if err != nil {
		return nil, err
	}
	return pkg.Files, nil
}

// Build runs the same compiler and renderer for every engineering operation.
func Build(raw []byte) (*Package, error) {
	s, err := parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRequirements, err)
	}
	intent, definition, hash, err := compile(s)
	if err != nil {
		return nil, fmt.Errorf("compile %q: %w", s.ID, err)
	}
	files, err := render(s, intent, definition, hash)
	if err != nil {
		return nil, err
	}
	return &Package{Files: files, spec: s, definition: definition, Identity: Identity{
		Profile: s.Profile(), Namespace: s.Namespace, ID: s.ID, Version: s.Version,
		RequirementsSHA256: digest(raw), WorkflowSHA256: hash,
	}}, nil
}

func render(s spec, intent []byte, definition *sdk.WorkflowDefinition, hash string) (map[string][]byte, error) {
	files := map[string][]byte{"workflow.intent.yaml": intent}
	data := struct {
		spec
		Definition *sdk.WorkflowDefinition
		Finals     []step
		Hash       string
	}{spec: s, Definition: definition, Hash: hash}
	for _, st := range s.Steps {
		if slices.Contains(definition.FinalSteps, st.ID) {
			data.Finals = append(data.Finals, st)
		}
	}
	for _, name := range []string{"contracts_gen.go", "bindings_gen.go", "host_gen.go", "compile_gen_test.go", "README.md"} {
		var buf bytes.Buffer
		if err := sources.ExecuteTemplate(&buf, name+".tmpl", data); err != nil {
			return nil, err
		}
		content := buf.Bytes()
		if name != "README.md" {
			var err error
			content, err = format.Source(content)
			if err != nil {
				return nil, fmt.Errorf("format %s: %w", name, err)
			}
		}
		files[name] = content
	}
	manifest := struct {
		Profile        string            `json:"profile"`
		WorkflowSHA256 string            `json:"workflow_sha256"`
		FileSHA256     map[string]string `json:"file_sha256"`
		Steps          []step            `json:"steps"`
	}{s.Profile(), hash, nil, s.Steps}
	manifest.FileSHA256 = make(map[string]string, len(files))
	for name, content := range files {
		if len(content) > workspace.MaxFileBytes {
			return nil, fmt.Errorf("%s: %w", name, workspace.ErrTooLarge)
		}
		manifest.FileSHA256[name] = digest(content)
	}
	qualification, err := document(manifest)
	if err != nil {
		return nil, err
	}
	if len(qualification) > workspace.MaxFileBytes {
		return nil, fmt.Errorf("qualification.json: %w", workspace.ErrTooLarge)
	}
	files["qualification.json"] = qualification
	return files, nil
}

type intentNode struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Component string            `json:"component"`
	Inputs    map[string]string `json:"inputs,omitempty"`
	Config    map[string]string `json:"config,omitempty"`
}

type intentGraph struct {
	Inputs      map[string]string `json:"inputs,omitempty"`
	Initial     string            `json:"initial"`
	Steps       []intentNode      `json:"steps"`
	Transitions []route           `json:"transitions,omitempty"`
}

func compile(s spec) ([]byte, *sdk.WorkflowDefinition, string, error) {
	graph := intentGraph{Inputs: map[string]string{}, Initial: s.Steps[0].ID, Transitions: s.Routes}
	for _, port := range s.Inputs {
		graph.Inputs[port] = s.WorkflowType(port)
	}
	catalog := make(map[string]workflowhost.Binding, len(s.Steps))
	for _, step := range s.Steps {
		ref := step.ID + "@" + s.Version
		node := intentNode{ID: step.ID, Name: step.ID, Component: ref, Inputs: step.Inputs}
		contract := workflowhost.Component{ID: step.ID, Version: s.Version, Outputs: step.Outputs, MaxAttempts: step.Attempts()}
		var handler sdk.StepHandler
		if step.WaitTimeout != nil {
			contract.Kind, contract.Effect = "signal", "none"
			node.Config = map[string]string{"wait_timeout": *step.WaitTimeout}
		} else {
			contract.Kind, contract.Effect = "native", step.Effect
			contract.Handler = s.ID + "/" + ref
			contract.Inputs, contract.Timeout = step.inputKinds, step.NativeTimeout()
			handler = handlerID(contract.Handler)
		}
		if step.Compensate != nil {
			undoRef := step.UndoID() + "@" + s.Version
			undoID := s.ID + "/" + undoRef
			node.Config = map[string]string{"undo_component": undoRef}
			catalog[undoRef] = workflowhost.Binding{
				Contract: workflowhost.Component{ID: step.UndoID(), Version: s.Version, Kind: "native", Effect: "simulated",
					Handler: undoID, Timeout: "30s", MaxAttempts: 1, Inputs: step.Outputs},
				Handler: handlerID(undoID),
			}
		}
		graph.Steps = append(graph.Steps, node)
		catalog[ref] = workflowhost.Binding{Contract: contract, Handler: handler}
	}
	// JSON is a subset of YAML. Stable JSON map ordering keeps this authoring
	// document independent of YAML library formatting.
	intent, err := document(struct {
		SchemaVersion int         `json:"schema_version"`
		Kind          string      `json:"kind"`
		ID            string      `json:"id"`
		Version       string      `json:"version"`
		Name          string      `json:"name"`
		Graph         intentGraph `json:"graph"`
	}{s.SchemaVersion, "graph", s.ID, s.Version, s.Name, graph})
	if err != nil {
		return nil, nil, "", err
	}
	definition, _, info, err := workflowhost.Compile(intent, s.Namespace, catalog)
	return intent, definition, info.WorkflowSHA256, err
}

// markdownHeading keeps the display name on one line as literal Markdown text.
func markdownHeading(name string) string {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(name), " ") {
		if r <= unicode.MaxASCII && (unicode.IsPunct(r) || unicode.IsSymbol(r)) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func document(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// The compiler checks handler identities without executing the handlers.
type handlerID string

func (h handlerID) ID() string { return string(h) }
func (h handlerID) Execute(sdk.StepContext) (sdk.StepResult, error) {
	return sdk.StepResult{}, fmt.Errorf("generation only validates bindings")
}
