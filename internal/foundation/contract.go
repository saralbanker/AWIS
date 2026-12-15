// Package foundation composes synthetic application fixtures over AWIS authoring.
package foundation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
)

const Profile = "native-pure-fixture-v1"
const maxSteps = 16

var (
	nameRE    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	portRE    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
	meaningRE = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,78}[a-z0-9]$`)
	versionRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	digestRE  = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type diagnostic struct{ code, message string }

func (e *diagnostic) Error() string { return e.message }

func problem(code, message string, args ...any) error {
	return &diagnostic{code, fmt.Sprintf(message, args...)}
}

func ErrorCode(err error) string {
	var e *diagnostic
	if errors.As(err, &e) {
		return e.code
	}
	return authoring.ErrorCode(err)
}

type Port struct {
	Type    string `json:"type"`
	Meaning string `json:"meaning"`
}

type Contract struct {
	ID       string          `json:"id"`
	Version  string          `json:"version"`
	Inputs   map[string]Port `json:"inputs"`
	Outputs  map[string]Port `json:"outputs"`
	Effect   string          `json:"effect"`
	Attempts int             `json:"attempts"`
	Timeout  string          `json:"timeout"`
}

type Operation struct {
	Ref    string `json:"ref"`
	SHA256 string `json:"sha256"`
	Contract
}

type Catalog struct {
	SchemaVersion int         `json:"schema_version"`
	Namespace     string      `json:"namespace"`
	Profile       string      `json:"profile"`
	Admission     string      `json:"admission"`
	Operations    []Operation `json:"operations"`
}

// Discover reads declarations. Admission requires independent host approval.
func Discover(raw []byte) (Catalog, error) {
	var doc struct {
		SchemaVersion int        `json:"schema_version"`
		Namespace     string     `json:"namespace"`
		Operations    []Contract `json:"operations"`
	}
	if err := decode(raw, &doc, "invalid_manifest"); err != nil {
		return Catalog{}, err
	}
	if doc.SchemaVersion != 1 || !nameRE.MatchString(doc.Namespace) ||
		doc.Namespace == "author-fixture" || len(doc.Operations) == 0 || len(doc.Operations) > 64 {
		return Catalog{}, problem("invalid_manifest", "provide schema version 1, a distinct namespace and 1–64 operations")
	}
	entries := make(map[string]Operation, len(doc.Operations))
	for i, c := range doc.Operations {
		ref := c.ID + "@" + c.Version
		switch {
		case !nameRE.MatchString(c.ID) || !validVersion(c.Version) ||
			!validPorts(c.Inputs, false) || !validPorts(c.Outputs, true) || len(c.Outputs) == 0:
			return Catalog{}, problem("invalid_contract", "operation %d requires an exact ID/version and valid ports", i+1)
		case c.Effect != "none":
			return Catalog{}, problem("effect_not_allowed", "%s requires effect none", ref)
		case c.Attempts != 1:
			return Catalog{}, problem("unsupported_retry", "%s requires exactly one configured attempt", ref)
		}
		d, err := time.ParseDuration(c.Timeout)
		if err != nil || d < time.Second || d > 5*time.Second || d.String() != c.Timeout {
			return Catalog{}, problem("invalid_contract", "%s requires a canonical duration of 1s–5s", ref)
		}
		if _, found := entries[ref]; found {
			return Catalog{}, problem("ambiguous_component", "duplicate exact reference %s", ref)
		}
		canonical, err := json.Marshal(c)
		if err != nil {
			return Catalog{}, err
		}
		entries[ref] = Operation{ref, digest(canonical), c}
	}
	result := Catalog{1, doc.Namespace, Profile, "declaration-only", nil}
	for _, ref := range slices.Sorted(maps.Keys(entries)) {
		result.Operations = append(result.Operations, entries[ref])
	}
	return result, nil
}

func validVersion(v string) bool { return len(v) <= 32 && versionRE.MatchString(v) }

func validPorts(ports map[string]Port, allowBoolean bool) bool {
	if ports == nil || len(ports) > maxSteps {
		return false
	}
	for key, port := range ports {
		validType := port.Type == "string" || (allowBoolean && port.Type == "boolean")
		if !portRE.MatchString(key) || !meaningRE.MatchString(port.Meaning) || !validType {
			return false
		}
	}
	return true
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func decode(raw []byte, into any, code string) error {
	if len(raw) > workspace.MaxFileBytes {
		return workspace.ErrTooLarge
	}
	// The default decoder accepts duplicate keys and case-insensitive field aliases.
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !utf8.Valid(raw) || !uniqueValue(dec, 0) {
		return problem(code, "provide one bounded JSON object with unique lower-case keys")
	}
	if _, err := dec.Token(); err != io.EOF {
		return problem(code, "provide exactly one JSON document")
	}
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return problem(code, "document contains invalid values or unsupported fields")
	}
	return nil
}

func uniqueValue(dec *json.Decoder, depth int) bool {
	if depth > 12 {
		return false
	}
	token, err := dec.Token()
	if err != nil {
		return false
	}
	switch token {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for dec.More() {
			key, err := dec.Token()
			name, ok := key.(string)
			if err != nil || !ok || name != strings.ToLower(name) || seen[name] || !uniqueValue(dec, depth+1) {
				return false
			}
			seen[name] = true
		}
	case json.Delim('['):
		if depth == 0 {
			return false
		}
		for dec.More() {
			if !uniqueValue(dec, depth+1) {
				return false
			}
		}
	default:
		return depth > 0 && token != nil
	}
	_, err = dec.Token()
	return err == nil
}
