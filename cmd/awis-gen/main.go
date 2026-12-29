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
  qualify  -out DIR -app DIR -test TestName
                          Verify, build and run one trusted Go acceptance test
  diff     -base FILE     Compare a full new specification to an old one
  evolve   -change FILE -out DIR
                          Apply a guarded change to -spec, publish a fresh
                          requirements.json and generated/ directory

Commands return JSON. Omitting the command keeps legacy generation and
prints only the destination. Paths are relative to the trusted workspace.
Only qualify runs Go tools and tests. Use a trusted, prepared local module.
It runs application setup twice (empty control, then the unique named test).

  awis-gen inspect -spec examples/generation/specs/release.json -step screen
  awis-gen generate -spec examples/generation/specs/release.json -out release
  awis-gen verify -spec examples/generation/specs/release.json -out release
`

type options struct {
	command, root, spec, out, step, base, change, app, test string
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
	f.StringVar(&o.base, "base", "", "prior requirements JSON")
	f.StringVar(&o.change, "change", "", "guarded requirements change JSON")
	f.StringVar(&o.app, "app", "", "trusted Go application package")
	f.StringVar(&o.test, "test", "", "one named Go acceptance test")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	valid := o.spec != "" && f.NArg() == 0 && (o.step == "" || o.command == "inspect")
	valid = valid && (o.base == "" || o.command == "diff") && (o.change == "" || o.command == "evolve")
	valid = valid && (o.app == "" && o.test == "" || o.command == "qualify")
	switch o.command {
	case "qualify":
		valid = valid && o.app != "" && o.test != "" && o.out != ""
	case "evolve":
		valid = valid && o.out != "" && o.change != ""
	case "diff":
		valid = valid && o.out == "" && o.base != ""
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
		if errors.Is(err, errQualification) {
			code = "qualification_failed"
		}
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
	case "qualify":
		return o.qualify(ctx, ws, pkg, raw)
	case "diff":
		base, err := ws.Read(o.base)
		if err != nil {
			return nil, fmt.Errorf("read base %q: %w", o.base, err)
		}
		previous, err := workflowgen.Build(base)
		if err != nil {
			return nil, fmt.Errorf("compile base %q: %w", o.base, err)
		}
		return previous.Compare(pkg, "")
	case "evolve":
		change, err := ws.Read(o.change)
		if err != nil {
			return nil, fmt.Errorf("read change %q: %w", o.change, err)
		}
		requirements, next, err := pkg.Evolve(change)
		if err != nil {
			return nil, fmt.Errorf("apply %q: %w", o.change, err)
		}
		result, err := pkg.Compare(next, o.out+"/generated")
		if err != nil {
			return nil, err
		}
		if err := ws.PublishRevision(ctx, o.out, requirements, next.Files); err != nil {
			return nil, fmt.Errorf("publish revision %q in a fresh directory: %w", o.out, err)
		}
		return result, nil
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
