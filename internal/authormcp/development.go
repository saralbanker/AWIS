package authormcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/buildinfo"
	"github.com/awis/awis/internal/workflowgen"
)

// ServeDevelopment gives a trusted stdio launcher access to both authoring
// profiles. The launcher owns authentication and chooses a private workspace.
func ServeDevelopment(ctx context.Context, input io.ReadCloser, output io.WriteCloser, ws *workspace.Workspace) error {
	return serve(ctx, input, output, developmentTools(ws), frameWriteLimit)
}

func developmentTools(ws *workspace.Workspace) []tool {
	return developmentToolsWithQualification(ws, nil)
}

func developmentToolsWithQualification(ws *workspace.Workspace, q *Qualification) []tool {
	refs := &references{}
	bundle := argument{"bundle", "Simple workspace bundle name using lowercase letters, digits and hyphens.", 64}
	spec := argument{"specification", "Inline fixture YAML, Go requirements JSON or a Go specification_ref from this development connection.", workspace.MaxFileBytes}
	format := argument{"format", "Either fixture-intent or go-requirements.", 16}
	fixture := argument{"fixture_json", "Declarative fixture cases with inputs, signals and expected terminal results.", workspace.MaxFileBytes}
	digest := argument{"workflow_sha256", "Exact workflow SHA-256 from create or validate for this bundle.", 64}
	tools := authoringTools(ws)
	// Reuse component inspection, fixture creation and published validation.
	return []tool{
		authoringTool("discover", "Report AWIS version, workflow formats, qualification support and trusted components.", true, nil,
			func(_ context.Context, _ map[string]string) (any, error) {
				result := map[string]any{
					"version": buildinfo.Version, "mode": "development", "transport": "stdio",
					"formats":         []string{"fixture-intent", "go-requirements"},
					"qualification":   "V1 fixture suites with built-in components and isolated in-memory storage. Go operations render only.",
					"go_requirements": map[string]any{"schema_versions": []int{1, 2}, "reference_limit": referenceLimit, "scope": "this stdio connection", "inspect": "artifact name, next_artifact or step:<id>"},
					"components":      authoring.Discover(),
					"revision":        sourceRevision(),
				}
				if q != nil {
					result["qualification"] = q.discovery()
				}
				return result, nil
			}),
		tools[1], tools[2], tools[3],
		authoringTool("test", "Qualify a V1 fixture bundle against bounded declarative cases. Supply the exact workflow digest.", true,
			[]argument{bundle, fixture, digest},
			func(ctx context.Context, args map[string]string) (any, error) {
				hash := args["workflow_sha256"]
				result, err := authoring.TestBoundBytes(ctx, ws, args["bundle"], []byte(args["fixture_json"]), hash)
				type assertion struct {
					Name      string         `json:"name"`
					Passed    bool           `json:"passed"`
					Status    string         `json:"status"`
					ErrorCode string         `json:"error_code,omitempty"`
					Outputs   map[string]any `json:"outputs,omitempty"`
				}
				cases := make([]assertion, 0, len(result.Cases))
				for _, c := range result.Cases {
					cases = append(cases, assertion{c.Name, c.Passed, string(c.Evidence.Status), c.Evidence.ErrorCode, c.Evidence.Outputs})
				}
				return map[string]any{"bundle": args["bundle"], "workflow_sha256": hash, "status": result.Status, "cases": cases}, err
			}),
		authoringTool("awis_validate", "Validate requirements and return the inventory. Go responses include a temporary specification_ref.", true,
			[]argument{format, spec},
			func(_ context.Context, args map[string]string) (any, error) {
				if args["format"] == "fixture-intent" {
					files, err := authoring.Render([]byte(args["specification"]))
					return artifactIndex("", files), err
				}
				if args["format"] != "go-requirements" {
					return nil, developmentError("unsupported_format")
				}
				return refs.render(args["specification"], "", nil)
			}),
		authoringTool("awis_generate", "Validate and publish Go source to a fresh bundle. Returns inspection references. Never executes Go code.", false,
			[]argument{bundle, spec},
			func(ctx context.Context, args map[string]string) (any, error) {
				return refs.render(args["specification"], args["bundle"], func(files map[string][]byte) error {
					return ws.Publish(ctx, args["bundle"], files)
				})
			}),
		authoringTool("awis_inspect", "Verify and preview one artifact, continue a truncated preview, or inspect the obligations of a Go step.", true,
			[]argument{bundle, format, spec, {"artifact", "Exact listed artifact name, returned next_artifact or step:<id>.", 64}},
			func(ctx context.Context, args map[string]string) (any, error) { return refs.inspect(ctx, ws, args) }),
	}
}

type developmentError string

func (e developmentError) Error() string { return string(e) }

func artifactIndex(bundle string, files map[string][]byte) map[string]any {
	digests := make(map[string]string, len(files))
	for name, content := range files {
		ref := name
		if bundle != "" {
			ref = bundle + "/" + name
		}
		digests[ref] = fmt.Sprintf("%x", sha256.Sum256(content))
	}
	return map[string]any{"bundle": bundle, "artifact_sha256": digests}
}

// References hold only previously submitted Go JSON. They are local to one
// private stdio server, never filesystem paths, approvals or durable state.
const referenceLimit = 8

type references struct {
	mu      sync.Mutex
	next    int
	entries [referenceLimit]struct{ key, raw string }
}

func (r *references) resolve(input string) (string, error) {
	if !strings.HasPrefix(input, "ref:") {
		return input, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, entry := range r.entries {
		if entry.key == input {
			return entry.raw, nil
		}
	}
	return "", developmentError("reference_unavailable")
}

func (r *references) remember(raw string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, entry := range r.entries {
		if entry.raw == raw {
			return entry.key
		}
	}
	token := "ref:" + rand.Text()
	r.entries[r.next].key = token
	r.entries[r.next].raw = raw
	r.next = (r.next + 1) % referenceLimit
	return token
}

func (r *references) build(input string) (*workflowgen.Package, string, error) {
	raw, err := r.resolve(input)
	if err != nil {
		return nil, "", err
	}
	pkg, err := workflowgen.Build([]byte(raw))
	if err != nil && !errors.Is(err, workspace.ErrTooLarge) {
		err = inputDiagnostic{"invalid_requirements", err.Error()}
	}
	return pkg, raw, err
}

func (r *references) render(input, bundle string, publish func(map[string][]byte) error) (any, error) {
	pkg, raw, err := r.build(input)
	if err != nil {
		return nil, err
	}
	if publish != nil {
		if err = publish(pkg.Files); err != nil {
			return nil, err
		}
	}
	index := artifactIndex(bundle, pkg.Files)
	index["specification_ref"] = r.remember(raw)
	index["workflow"] = pkg.Identity
	index["status"] = pkg.Report("").Status
	return index, nil
}

func (r *references) inspect(ctx context.Context, ws *workspace.Workspace, args map[string]string) (any, error) {
	subject, bundle := args["artifact"], args["bundle"]
	var files map[string][]byte
	switch args["format"] {
	case "go-requirements":
		pkg, _, err := r.build(args["specification"])
		if err != nil {
			return nil, err
		}
		if id, ok := strings.CutPrefix(subject, "step:"); ok {
			if id == "" {
				return nil, developmentError("unknown_step")
			}
			view, err := pkg.Inspect(id)
			if err != nil {
				return nil, developmentError("unknown_step")
			}
			report, err := pkg.Verify(ctx, ws, bundle)
			if errors.Is(err, workflowgen.ErrInventory) {
				return nil, developmentError("evidence_mismatch")
			}
			if err != nil {
				return nil, err
			}
			view.Status = report.Status
			view.Directory = bundle
			return view, nil
		}
		files = pkg.Files
	case "fixture-intent":
		var err error
		files, err = authoring.Render([]byte(args["specification"]))
		if err != nil {
			return nil, err
		}
	default:
		return nil, developmentError("unsupported_format")
	}
	name, position, paged := strings.Cut(subject, "@")
	expected, ok := files[name]
	if !ok {
		return nil, developmentError("unknown_artifact")
	}
	offset := 0
	if paged {
		n, err := strconv.Atoi(position)
		if err != nil || n <= 0 || n >= len(expected) || strconv.Itoa(n) != position || !utf8.RuneStart(expected[n]) {
			return nil, developmentError("invalid_offset")
		}
		offset = n
	}
	ref := bundle + "/" + name
	actual, err := ws.Read(ref)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(actual, expected) {
		return nil, developmentError("evidence_mismatch")
	}
	const previewLimit = 8 << 10
	end := min(offset+previewLimit, len(actual))
	for end < len(actual) && !utf8.RuneStart(actual[end]) {
		end--
	}
	result := map[string]any{
		"artifact": ref, "sha256": fmt.Sprintf("%x", sha256.Sum256(actual)), "offset": offset,
		"bytes": len(actual), "preview": string(actual[offset:end]), "truncated": end < len(actual),
	}
	if end < len(actual) {
		result["next_artifact"] = name + "@" + strconv.Itoa(end)
	}
	return result, nil
}
