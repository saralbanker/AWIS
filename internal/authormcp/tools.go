package authormcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
)

const bundlePattern = "^[a-z][a-z0-9-]{0,63}$"

var bundleName = regexp.MustCompile(bundlePattern)

// Serve exposes the same authoring operations as the CLI. Its workspace is
// set by the launcher. The server owns both streams and closes them on shutdown.
func Serve(ctx context.Context, input io.ReadCloser, output io.WriteCloser, ws *workspace.Workspace) error {
	return serve(ctx, input, output, authoringTools(ws), frameWriteLimit)
}

type inputSchema struct {
	Type                 string              `json:"type"`
	Properties           map[string]property `json:"properties"`
	Required             []string            `json:"required,omitempty"`
	AdditionalProperties bool                `json:"additionalProperties"`
}

type property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	MinLength   int    `json:"minLength"`
	MaxLength   int    `json:"maxLength"`
	Pattern     string `json:"pattern,omitempty"`
}

type argument struct {
	name        string
	description string
	maxBytes    int
}

func authoringTools(ws *workspace.Workspace) []tool {
	bundle := argument{"bundle", "Bundle name in the launcher's workspace. Use lowercase letters, digits and hyphens.", 64}
	intent := argument{"intent_yaml", "Inline AWIS intent YAML.", workspace.MaxFileBytes}
	fixture := argument{"fixture_json", "Inline fixture suite JSON with cases and expected results.", workspace.MaxFileBytes}
	return []tool{
		authoringTool("discover", "List trusted local components and exact versions.", true, nil,
			func(_ context.Context, _ map[string]string) (any, error) {
				return map[string]any{"components": authoring.Discover()}, nil
			}),
		authoringTool("inspect", "Describe a trusted component selected by exact name and version.", true,
			[]argument{{"ref", "Exact component reference, such as prepare-request@1.0.0.", 128}},
			func(_ context.Context, args map[string]string) (any, error) {
				return authoring.Inspect(args["ref"])
			}),
		authoringTool("create", "Generate and publish a validated V1 package in a new bundle directory.", false,
			[]argument{bundle, intent},
			func(ctx context.Context, args map[string]string) (any, error) {
				return authoring.CreateBytes(ctx, ws, []byte(args["intent_yaml"]), args["bundle"])
			}),
		authoringTool("validate", "Check a workspace bundle against its validated generated package.", true,
			[]argument{bundle},
			func(ctx context.Context, args map[string]string) (any, error) {
				return authoring.Validate(ctx, ws, args["bundle"])
			}),
		authoringTool("test", "Run isolated fixture cases and return assertions, terminal results and ordered trace evidence.", true,
			[]argument{bundle, fixture},
			func(ctx context.Context, args map[string]string) (any, error) {
				return authoring.TestBytes(ctx, ws, args["bundle"], []byte(args["fixture_json"]))
			}),
	}
}

func authoringTool(name, description string, readOnly bool, fields []argument, operation func(context.Context, map[string]string) (any, error)) tool {
	schema := inputSchema{Type: "object", Properties: make(map[string]property, len(fields))}
	for _, field := range fields {
		prop := property{Type: "string", Description: field.description, MinLength: 1, MaxLength: field.maxBytes}
		if field.name == "bundle" {
			prop.Pattern = bundlePattern
		}
		schema.Properties[field.name] = prop
		schema.Required = append(schema.Required, field.name)
	}
	return tool{
		definition: toolDefinition{
			Name: name, Description: description, InputSchema: schema,
			Annotations: map[string]bool{"readOnlyHint": readOnly, "destructiveHint": false, "openWorldHint": false},
		},
		invoke: func(ctx context.Context, raw json.RawMessage) toolResult {
			var args map[string]string
			if decodeObject(raw, &args) != nil || len(args) != len(fields) {
				return toolFailure("invalid_arguments", "Provide only the required tool arguments.", nil)
			}
			for _, field := range fields {
				if args[field.name] == "" {
					return toolFailure("invalid_arguments", "Provide all required tool arguments.", nil)
				}
				if field.name == "bundle" && !bundleName.MatchString(args[field.name]) {
					return toolFailure("invalid_path", "Use a simple bundle name in the workspace.", nil)
				}
				if len(args[field.name]) > field.maxBytes {
					return toolFailure("input_too_large", "The tool argument exceeds its byte limit.", nil)
				}
			}
			result, err := operation(ctx, args)
			if err == nil {
				return encodeToolResult(result, false)
			}
			code := authoring.ErrorCode(err)
			var devErr developmentError
			if errors.As(err, &devErr) {
				code = string(devErr)
			}
			var evidence any
			if code == "fixture_mismatch" {
				evidence = result
			}
			// Backend diagnostics can include local paths or untrusted file
			// content. Return the stable code and a fixed message over MCP.
			return toolFailure(code, diagnostic(code), evidence)
		},
	}
}

func toolFailure(code, message string, evidence any) toolResult {
	failure := struct {
		Code     string `json:"code"`
		Message  string `json:"message"`
		Evidence any    `json:"evidence,omitempty"`
	}{Code: code, Message: message, Evidence: evidence}
	return encodeToolResult(map[string]any{"error": failure}, true)
}

func encodeToolResult(value any, failed bool) toolResult {
	data, err := json.Marshal(value)
	if err != nil {
		data = []byte(`{"error":{"code":"operation_failed","message":"Could not encode authoring evidence."}}`)
		failed = true
	}
	return toolResult{
		Content:           []textContent{{Type: "text", Text: string(data)}},
		StructuredContent: data,
		IsError:           failed,
	}
}

func diagnostic(code string) string {
	switch code {
	case "invalid_intent", "invalid_workflow":
		return "Check the V1 intent schema, component references, and graph connections."
	case "invalid_requirements":
		return "Use schema 1 or 2 Go requirements with valid IDs, ports, effects and routes. For details run awis-gen validate locally."
	case "reference_unavailable":
		return "Resend inline Go requirements. References expire on eviction or reconnection."
	case "unknown_step":
		return "Use step:<exact step id> from these Go requirements."
	case "invalid_offset":
		return "Use the exact next_artifact value from the previous preview."
	case "unsupported_format":
		return "Select fixture-intent or go-requirements."
	case "already_exists":
		return "Choose a fresh bundle name."
	case "invalid_package", "evidence_mismatch":
		return "Check the bundle and its expected digest. Regenerate in a fresh bundle if the artifacts changed."
	case "invalid_path", "not_found":
		return "Check the simple bundle name and the generated artifact name."
	case "unknown_artifact":
		return "Choose an artifact listed by validation for this specification."
	case "invalid_fixture", "fixture_mismatch":
		return "Check fixture input and signal declarations and the expected terminal results."
	default:
		return "The AWIS authoring operation failed."
	}
}
