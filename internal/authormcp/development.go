package authormcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"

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
	bundle := argument{"bundle", "Simple workspace bundle name using lowercase letters, digits and hyphens.", 64}
	spec := argument{"specification", "Inline fixture intent YAML or experimental Go requirements JSON.", workspace.MaxFileBytes}
	format := argument{"format", "Either fixture-intent or go-requirements.", 16}
	fixture := argument{"fixture_json", "Declarative fixture cases with inputs, signals and expected terminal results.", workspace.MaxFileBytes}
	digest := argument{"workflow_sha256", "Exact workflow SHA-256 from create or validate for this bundle.", 64}
	tools := authoringTools(ws)
	// Reuse component inspection, fixture creation and published validation.
	return []tool{
		authoringTool("discover", "Report AWIS version, workflow formats, qualification support and trusted components.", true, nil,
			func(_ context.Context, _ map[string]string) (any, error) {
				return map[string]any{
					"version": buildinfo.Version, "mode": "development", "transport": "stdio",
					"formats":       []string{"fixture-intent", "go-requirements"},
					"qualification": "V1 fixture suites with built-in components and isolated in-memory storage",
					"components":    authoring.Discover(),
				}, nil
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
		authoringTool("awis_validate", "Validate an inline workflow specification in memory and return artifact names and digests.", true,
			[]argument{format, spec},
			func(_ context.Context, args map[string]string) (any, error) {
				files, err := renderSpecification(args["format"], args["specification"])
				return artifactIndex("", files), err
			}),
		authoringTool("awis_generate", "Render experimental Go workflow requirements and publish source and contracts to a fresh bundle.", false,
			[]argument{bundle, spec},
			func(ctx context.Context, args map[string]string) (any, error) {
				files, err := renderSpecification("go-requirements", args["specification"])
				if err != nil {
					return nil, err
				}
				name := args["bundle"]
				return artifactIndex(name, files), ws.Publish(ctx, name, files)
			}),
		authoringTool("awis_inspect", "Inspect one generated artifact. Supply the original specification to verify the artifact before returning a preview.", true,
			[]argument{bundle, format, spec, {"artifact", "Exact artifact name from validation or generation.", 64}},
			func(_ context.Context, args map[string]string) (any, error) {
				files, err := renderSpecification(args["format"], args["specification"])
				if err != nil {
					return nil, err
				}
				expected, ok := files[args["artifact"]]
				if !ok {
					return nil, developmentError("unknown_artifact")
				}
				ref := args["bundle"] + "/" + args["artifact"]
				actual, err := ws.Read(ref)
				if err != nil {
					return nil, err
				}
				if !bytes.Equal(actual, expected) {
					return nil, developmentError("evidence_mismatch")
				}
				const previewLimit = 8 << 10
				preview := strings.ToValidUTF8(string(actual[:min(len(actual), previewLimit)]), "")
				return map[string]any{
					"artifact": ref, "sha256": fmt.Sprintf("%x", sha256.Sum256(actual)),
					"bytes": len(actual), "preview": preview, "truncated": len(actual) > previewLimit,
				}, nil
			}),
	}
}

type developmentError string

func (e developmentError) Error() string { return string(e) }

func renderSpecification(format, spec string) (map[string][]byte, error) {
	switch format {
	case "fixture-intent":
		return authoring.Render([]byte(spec))
	case "go-requirements":
		files, err := workflowgen.Render([]byte(spec))
		if err != nil && !errors.Is(err, workspace.ErrTooLarge) {
			return nil, developmentError("invalid_requirements")
		}
		return files, err
	default:
		return nil, developmentError("unsupported_format")
	}
}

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
