// awis-gen validates, reviews and publishes Go workflow packages.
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
	"strings"
	"syscall"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/workflowgen"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

const usage = `Usage: awis-gen [command] -spec FILE [-workspace DIR] [options]

  validate                Check requirements, graph and in-memory render
  inspect  [-step ID]     Show typed obligations and graph connections
  generate -out DIR       Publish seven files in a fresh directory
  verify   -out DIR       Check the exact inventory against a fresh render

Commands return JSON. Omitting the command keeps legacy generation and
prints only the destination. Paths are relative to the trusted workspace.
These operations never build or execute application code.

  awis-gen inspect -spec examples/generation/specs/release.json -step screen
  awis-gen generate -spec examples/generation/specs/release.json -out release
  awis-gen verify -spec examples/generation/specs/release.json -out release
`

type options struct {
	command, root, spec, out, step string
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var o options
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		o.command, args = args[0], args[1:]
	}
	if o.command == "help" {
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	}
	f := flag.NewFlagSet("awis-gen", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { _, _ = fmt.Fprint(stderr, usage) }
	f.StringVar(&o.root, "workspace", ".", "existing workspace directory")
	f.StringVar(&o.spec, "spec", "", "requirements JSON")
	f.StringVar(&o.out, "out", "", "generated directory")
	f.StringVar(&o.step, "step", "", "exact step ID")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	valid := o.spec != "" && f.NArg() == 0 && (o.step == "" || o.command == "inspect")
	switch o.command {
	case "", "generate", "verify":
		valid = valid && o.out != ""
	case "inspect", "validate":
		valid = valid && o.out == ""
	default:
		_, _ = fmt.Fprintf(stderr, "awis-gen: unknown command %q\n", o.command)
		valid = false
	}
	if !valid {
		f.Usage()
		return 2
	}
	result, err := o.execute(ctx)
	if err != nil {
		code := workflowgen.ErrorCode(err)
		_, _ = fmt.Fprintf(stderr, "awis-gen: [%s] %s: %v\n", code, o.spec, err)
		return 1
	}
	if o.command == "" {
		_, err = fmt.Fprintln(stdout, o.out)
	} else {
		err = json.NewEncoder(stdout).Encode(result)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "awis-gen:", err)
		return 1
	}
	return 0
}

func (o options) execute(ctx context.Context) (any, error) {
	ws, err := workspace.Open(o.root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ws.Close() }()
	raw, err := ws.Read(o.spec)
	if err != nil {
		return nil, fmt.Errorf("read requirements: %w", err)
	}
	pkg, err := workflowgen.Build(raw)
	if err != nil {
		return nil, err
	}
	switch o.command {
	case "validate":
		return pkg.Report(""), nil
	case "inspect":
		return pkg.Inspect(o.step)
	case "verify":
		return pkg.Verify(ctx, ws, o.out)
	default:
		if err := ws.Publish(ctx, o.out, pkg.Files); err != nil {
			return nil, fmt.Errorf("publish %q in a fresh destination with an existing parent: %w", o.out, err)
		}
		return pkg.Report(o.out), nil
	}
}
