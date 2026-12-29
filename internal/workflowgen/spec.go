package workflowgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/awis/awis/internal/authoring/workspace"
)

const maxItems = 16

var (
	// The V1 DSL checks a version prefix. The generator also uses versions
	// in handler IDs, component references and Markdown, so match a full SemVer.
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	keyPattern     = regexp.MustCompile(`^[a-z0-9_-]+$`)
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	portPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
)

type spec struct {
	SchemaVersion int               `json:"schema_version"`
	ID            string            `json:"id"`
	Version       string            `json:"version"`
	Name          string            `json:"name"`
	Namespace     string            `json:"namespace"`
	Inputs        []string          `json:"inputs"`
	InputTypes    map[string]string `json:"input_types,omitempty"`
	Steps         []step            `json:"steps"`
	Routes        []route           `json:"routes,omitempty"`
}

type step struct {
	ID          string  `json:"id"`
	Effect      string  `json:"effect,omitempty"`
	Timeout     *string `json:"timeout,omitempty"`
	MaxAttempts *int    `json:"max_attempts,omitempty"`
	WaitTimeout *string `json:"wait_timeout,omitempty"`
	Compensate  *bool   `json:"compensate,omitempty"`
	inputKinds  map[string]string
	Inputs      map[string]string `json:"inputs,omitempty"`
	Outputs     map[string]string `json:"outputs,omitempty"`
}

type route struct {
	From    string     `json:"from"`
	To      string     `json:"to"`
	OnError *bool      `json:"on_error,omitempty"`
	When    *condition `json:"when,omitempty"`
}

type condition struct {
	Output string `json:"output"`
	Equals *bool  `json:"equals"`
}

func parse(raw []byte) (spec, error) {
	var s spec
	if err := decodeStrict(raw, &s); err != nil {
		return s, err
	}
	if err := s.validate(); err != nil {
		return s, err
	}
	if s.Routes == nil {
		for i := 1; i < len(s.Steps); i++ {
			s.Routes = append(s.Routes, route{From: s.Steps[i-1].ID, To: s.Steps[i].ID})
		}
	}
	s.resolveInputTypes()
	return s, nil
}

func decodeStrict(raw []byte, dst any) error {
	if len(raw) > workspace.MaxFileBytes {
		return workspace.ErrTooLarge
	}
	// Reject duplicate object keys, case aliases, nulls, and deep nesting
	// before decoding into Go types. These can otherwise hide requirements.
	tokens := json.NewDecoder(bytes.NewReader(raw))
	tokens.UseNumber()
	if !utf8.Valid(raw) {
		return fmt.Errorf("requirements must be UTF-8 JSON")
	}
	if err := scanValue(tokens, "$", 0); err != nil {
		return err
	}
	if _, err := tokens.Token(); err != io.EOF {
		return fmt.Errorf("requirements contain trailing data")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode requirements: %w", err)
	}
	return nil
}

func scanValue(dec *json.Decoder, path string, depth int) error {
	if depth > 12 {
		return fmt.Errorf("%s: nesting limit is 12", path)
	}
	value, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%s: expected a JSON value near byte %d: %w", path, dec.InputOffset(), err)
	}
	if depth == 0 && value != json.Delim('{') {
		return fmt.Errorf("requirements must be one JSON object")
	}
	switch value {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for dec.More() {
			key, err := dec.Token()
			name, ok := key.(string)
			if err != nil || !ok || len(name) > 128 || !keyPattern.MatchString(name) {
				return fmt.Errorf("%s: expected lowercase object keys near byte %d", path, dec.InputOffset())
			}
			here := path + "." + name
			if seen[name] {
				return fmt.Errorf("%s: duplicate field, use unique keys", here)
			}
			seen[name] = true
			if err := scanValue(dec, here, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for i := 0; dec.More(); i++ {
			if err := scanValue(dec, fmt.Sprintf("%s[%d]", path, i), depth+1); err != nil {
				return err
			}
		}
	case nil:
		return fmt.Errorf("%s: requirements allow no nulls, omit optional fields", path)
	default:
		// encoding/json replaces lone UTF-16 surrogates with U+FFFD. Do not
		// silently accept text with such a replacement as an exact requirement.
		if s, ok := value.(string); ok && strings.ContainsRune(s, utf8.RuneError) {
			return fmt.Errorf("%s: provide valid Unicode text without replacement characters", path)
		}
		return nil
	}
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("%s: expected end of JSON collection near byte %d: %w", path, dec.InputOffset(), err)
	}
	return nil
}

func (s spec) validate() error {
	if (s.SchemaVersion != 1 && s.SchemaVersion != 2) || !idPattern.MatchString(s.Namespace) || !idPattern.MatchString(s.ID) ||
		len(s.Steps) == 0 || len(s.Steps) > maxItems {
		return fmt.Errorf("provide schema_version 1 or 2, workflow and namespace IDs matching %s, and 1–16 steps", idPattern)
	}
	if !validVersion(s.Version) {
		return fmt.Errorf("version must be a complete semantic version of at most 32 bytes, got %q", s.Version)
	}
	if err := validateNames(s.Inputs, portPattern); err != nil {
		return fmt.Errorf("workflow inputs: %w", err)
	}
	if s.SchemaVersion == 1 && s.InputTypes != nil {
		return fmt.Errorf("input_types requires schema_version 2")
	}
	for _, k := range slices.Sorted(maps.Keys(s.InputTypes)) {
		kind := s.InputTypes[k]
		if !slices.Contains(s.Inputs, k) || (kind != "string" && kind != "boolean") {
			return fmt.Errorf("input_types requires an existing string or boolean workflow input, got %q of type %q", k, kind)
		}
	}
	ids := make([]string, 0, len(s.Steps))
	for _, step := range s.Steps {
		ids = append(ids, step.ID)
	}
	for _, st := range s.Steps {
		if st.Compensate == nil {
			continue
		}
		if s.SchemaVersion != 2 || !*st.Compensate || st.WaitTimeout != nil {
			return fmt.Errorf("step %q requires schema_version 2 and compensate: true on a native operation", st.ID)
		}
		// Undo methods and handler identities must not shadow forward ones.
		for _, id := range ids {
			if goName(id) == goName(st.UndoID()) {
				return fmt.Errorf("step %q conflicts with generated undo method %q", id, goName(st.UndoID()))
			}
		}
		if !idPattern.MatchString(st.UndoID()) {
			return fmt.Errorf("step %q is too long for its undo component; use at most 43 bytes", st.ID)
		}
	}
	if err := validateNames(ids, idPattern); err != nil {
		return fmt.Errorf("steps: %w", err)
	}
	if len(s.NativeSteps()) == 0 {
		return fmt.Errorf("provide at least one native application step")
	}
	for _, step := range s.Steps {
		if s.SchemaVersion == 1 && (step.Timeout != nil || step.MaxAttempts != nil || step.WaitTimeout != nil) {
			return fmt.Errorf("step %q timeout, max_attempts and wait_timeout require schema_version 2", step.ID)
		}
		if step.WaitTimeout != nil {
			if *step.WaitTimeout == "" || step.Effect != "" || step.Inputs != nil || step.Timeout != nil || step.MaxAttempts != nil || len(step.Outputs) == 0 {
				return fmt.Errorf("signal step %q requires wait_timeout and payload outputs only; omit native inputs, effect, timeout and max_attempts", step.ID)
			}
		} else if step.Effect != "pure" && step.Effect != "simulated" && step.Effect != "extension" {
			return fmt.Errorf("step %q requires effect pure, simulated, or extension, got %q", step.ID, step.Effect)
		}
		if err := validateNames(slices.Sorted(maps.Keys(step.Inputs)), portPattern); err != nil {
			return fmt.Errorf("step %q inputs: %w", step.ID, err)
		}
		if err := validateNames(slices.Sorted(maps.Keys(step.Outputs)), portPattern); err != nil {
			return fmt.Errorf("step %q outputs: %w", step.ID, err)
		}
		for _, name := range slices.Sorted(maps.Keys(step.Outputs)) {
			if kind := step.Outputs[name]; kind != "string" && kind != "boolean" {
				return fmt.Errorf("step %q output %q requires string or boolean, got %q", step.ID, name, kind)
			}
		}
	}
	return nil
}

func (s spec) Profile() string {
	if s.SchemaVersion == 2 {
		return "experimental-go-application-v2"
	}
	return profile
}

func (s spec) NativeSteps() []step {
	var native []step
	for _, st := range s.Steps {
		if st.WaitTimeout == nil {
			native = append(native, st)
		}
	}
	return native
}

func (s spec) UndoSteps() []step {
	var undos []step
	for _, st := range s.Steps {
		if st.Compensate != nil {
			undos = append(undos, st)
		}
	}
	return undos
}

func (s spec) HandlerCount() int { return len(s.NativeSteps()) + len(s.UndoSteps()) }
func (st step) UndoID() string   { return "undo-" + st.ID }

func (s spec) WorkflowType(port string) string {
	if s.InputTypes[port] == "boolean" {
		return "boolean"
	}
	return "string"
}

func (st step) InputType(port string) string { return st.inputKinds[port] }

func (st step) Attempts() int {
	if st.MaxAttempts != nil {
		return *st.MaxAttempts
	}
	return 1
}

func (st step) NativeTimeout() string {
	if st.Timeout != nil {
		return *st.Timeout
	}
	return timeout
}

// Infer declarations only. The shared compiler checks each selector's
// existence, type and availability on the selected path.
func (s spec) resolveInputTypes() {
	types := map[string]string{}
	if s.SchemaVersion == 2 {
		for _, k := range s.Inputs {
			types["workflow.inputs."+k] = s.WorkflowType(k)
		}
		for _, st := range s.Steps {
			for name, kind := range st.Outputs {
				types["steps."+st.ID+".outputs."+name] = kind
			}
		}
	}
	for i, st := range s.Steps {
		kinds := map[string]string{}
		for k, src := range st.Inputs {
			kind := types[src]
			if kind == "" {
				kind = "string"
			}
			kinds[k] = kind
		}
		s.Steps[i].inputKinds = kinds
	}
}

func validVersion(version string) bool {
	if len(version) > 32 {
		return false
	}
	m := versionPattern.FindStringSubmatch(version)
	if m == nil {
		return false
	}
	for part := range strings.SplitSeq(m[4], ".") {
		if len(part) > 1 && part[0] == '0' && strings.Trim(part, "0123456789") == "" {
			return false
		}
	}
	return true
}

func validateNames(names []string, pattern *regexp.Regexp) error {
	if len(names) > maxItems {
		return fmt.Errorf("at most %d names are supported", maxItems)
	}
	seen := make(map[string]bool)
	for _, name := range names {
		if !pattern.MatchString(name) || seen[goName(name)] {
			return fmt.Errorf("invalid, duplicate, or conflicting Go name %q; use %s and distinct exported Go names", name, pattern)
		}
		seen[goName(name)] = true
	}
	return nil
}

func goName(name string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' }) {
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}
