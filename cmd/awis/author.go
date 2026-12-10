package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
)

const authorUsage = `Usage:
  awis author discover
  awis author inspect <component@version>
  awis author create --intent <file> --out <bundle> [--check]
  awis author validate <bundle>
  awis author test <bundle> --fixture <file>
  awis author execute <bundle> --profile fixture --inputs <file> --request-key <key>

Package commands accept --workspace <directory> (default: current directory).
File and bundle paths are relative to the workspace. Create requires an existing
output parent directory and a new destination. Validation is always enabled.`

var errAuthorUsage = errors.New("bad author command arguments")

func init() {
	commands["author"] = command{fn: runAuthor, summary: "Discover components and qualify workflow packages"}
}

func runAuthor(args []string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	out, err := callAuthor(ctx, args)
	stop()
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Println(authorUsage)
	case err != nil:
		code := authoring.ErrorCode(err)
		if errors.Is(err, errAuthorUsage) {
			code = "usage"
		}
		if globalJSON {
			failure := authorFailure{Code: code, Message: err.Error()}
			if code == "fixture_mismatch" {
				failure.Evidence = out
			}
			emitJSON(map[string]authorFailure{"error": failure})
		} else {
			cliErr(err.Error(), "", "run awis author --help for usage")
			if code == "fixture_mismatch" {
				printAuthorResult(out)
			}
		}
		os.Exit(authorExitCode(code))
	case globalJSON:
		emitJSON(out)
	default:
		printAuthorResult(out)
	}
}

type authorFailure struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Evidence any    `json:"evidence,omitempty"`
}

func authorExitCode(code string) int {
	switch code {
	case "usage", "unsupported_profile":
		return 2
	default:
		return 1
	}
}

func printAuthorResult(out any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fail(1, "encode authoring result: "+err.Error(), "", "")
	}
}

func callAuthor(ctx context.Context, args []string) (any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: expected discover, inspect, create, validate, test, or execute", errAuthorUsage)
	}
	name := args[0]
	if name == "--help" || name == "-h" || name == "help" {
		return nil, flag.ErrHelp
	}

	fs := flag.NewFlagSet("author "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	if name != "discover" && name != "inspect" {
		fs.StringVar(&root, "workspace", ".", "Workspace directory")
	}
	var intent, out, fixture, inputs, profile, requestKey string
	check := true
	switch name {
	case "create":
		fs.StringVar(&intent, "intent", "", "Intent YAML path")
		fs.StringVar(&out, "out", "", "New package directory")
		fs.BoolVar(&check, "check", true, "Validate generated workflow")
	case "validate", "discover", "inspect":
	case "test":
		fs.StringVar(&fixture, "fixture", "", "Fixture cases JSON path")
	case "execute":
		fs.StringVar(&inputs, "inputs", "", "Fixture inputs JSON path")
		fs.StringVar(&profile, "profile", "", "Execution profile")
		fs.StringVar(&requestKey, "request-key", "", "Evidence correlation key")
	default:
		return nil, fmt.Errorf("%w: unknown author command %q", errAuthorUsage, name)
	}
	if err := fs.Parse(permuteArgs(fs, args[1:])); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, flag.ErrHelp
		}
		return nil, fmt.Errorf("%w: %v", errAuthorUsage, err)
	}
	switch name {
	case "discover":
		if fs.NArg() != 0 {
			return nil, fmt.Errorf("%w: discover takes no arguments", errAuthorUsage)
		}
		return authoring.Discover(), nil
	case "inspect":
		if fs.NArg() != 1 {
			return nil, fmt.Errorf("%w: inspect requires one component@version", errAuthorUsage)
		}
		return authoring.Inspect(fs.Arg(0))
	}
	if name == "create" {
		if fs.NArg() != 0 || intent == "" || out == "" || !check {
			return nil, fmt.Errorf("%w: create requires --intent, --out, and validation enabled", errAuthorUsage)
		}
	} else if fs.NArg() != 1 {
		return nil, fmt.Errorf("%w: %s requires one bundle path", errAuthorUsage, name)
	}
	if name == "test" && fixture == "" {
		return nil, fmt.Errorf("%w: test requires --fixture", errAuthorUsage)
	}
	if name == "execute" && (profile == "" || inputs == "" || requestKey == "") {
		return nil, fmt.Errorf("%w: execute requires --profile, --inputs, and --request-key", errAuthorUsage)
	}

	ws, err := workspace.Open(root)
	if err != nil {
		return nil, fmt.Errorf("open authoring workspace: %w", err)
	}
	defer func() { _ = ws.Close() }()
	bundle := fs.Arg(0)
	switch name {
	case "create":
		return authoring.Create(ctx, ws, intent, out)
	case "validate":
		return authoring.Validate(ctx, ws, bundle)
	case "test":
		return authoring.Test(ctx, ws, bundle, fixture)
	case "execute":
		return authoring.Execute(ctx, ws, bundle, inputs, profile, requestKey)
	}
	return nil, fmt.Errorf("%w: unknown author command %q", errAuthorUsage, name)
}
