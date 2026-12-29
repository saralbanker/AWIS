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
	SchemaVersion int      `json:"schema_version"`
	ID            string   `json:"id"`
	Version       string   `json:"version"`
	Name          string   `json:"name"`
	Namespace     string   `json:"namespace"`
	Inputs        []string `json:"inputs"`
	Steps         []step   `json:"steps"`
	Routes        []route  `json:"routes,omitempty"`
}

type step struct {
	ID      string            `json:"id"`
	Effect  string            `json:"effect"`
	Inputs  map[string]string `json:"inputs,omitempty"`
	Outputs map[string]string `json:"outputs,omitempty"`
}

type route struct {
	From string     `json:"from"`
	To   string     `json:"to"`
	When *condition `json:"when,omitempty"`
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
	if !utf8.Valid(raw) || !scanValue(tokens, 0) {
		return fmt.Errorf("requirements must be one bounded JSON object with unique lowercase keys and no nulls")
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

func scanValue(dec *json.Decoder, depth int) bool {
	if depth > 12 {
		return false
	}
	value, err := dec.Token()
	if err != nil || (depth == 0 && value != json.Delim('{')) {
		return false
	}
	switch value {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for dec.More() {
			key, err := dec.Token()
			name, ok := key.(string)
			if err != nil || !ok || !keyPattern.MatchString(name) || seen[name] || !scanValue(dec, depth+1) {
				return false
			}
			seen[name] = true
		}
	case json.Delim('['):
		for dec.More() {
			if !scanValue(dec, depth+1) {
				return false
			}
		}
	default:
		return value != nil
	}
	_, err = dec.Token()
	return err == nil
}

func (s spec) validate() error {
	if s.SchemaVersion != 1 || !idPattern.MatchString(s.Namespace) || !idPattern.MatchString(s.ID) ||
		len(s.Steps) == 0 || len(s.Steps) > maxItems {
		return fmt.Errorf("provide schema_version 1, portable workflow and namespace IDs, and 1–16 steps")
	}
	if !validVersion(s.Version) {
		return fmt.Errorf("version must be a complete semantic version of at most 32 bytes, got %q", s.Version)
	}
	if err := validateNames(s.Inputs, portPattern); err != nil {
		return fmt.Errorf("workflow inputs: %w", err)
	}
	ids := make([]string, 0, len(s.Steps))
	for _, step := range s.Steps {
		ids = append(ids, step.ID)
	}
	if err := validateNames(ids, idPattern); err != nil {
		return fmt.Errorf("steps: %w", err)
	}
	for _, step := range s.Steps {
		switch step.Effect {
		case "pure", "simulated", "extension":
		default:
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
