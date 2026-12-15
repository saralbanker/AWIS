// This command demonstrates an application-owned host for the internal prototype.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/foundation"
)

const usage = `Usage: foundation [-workspace DIR] COMMAND
  discover MANIFEST
  list MANIFEST
  inspect MANIFEST EXACT-REF
  drift MANIFEST BUNDLE
  build MANIFEST PLAN NEW-BUNDLE
  qualify MANIFEST PLAN BUNDLE SUITE
  verify MANIFEST PLAN BUNDLE SUITE RECEIPT

Use paths relative to the workspace. Only the compiled synthetic fixture
bindings are eligible for execution. Results and diagnostics are JSON.`

var errUsage = errors.New("see foundation -help")

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	cancel()
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		code := foundation.ErrorCode(err)
		if d, ok := errors.AsType[pilotDiagnostic](err); ok {
			code = d.code
		}
		if errors.Is(err, errUsage) {
			code = "usage"
		}
		_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"code": code, "message": err.Error()})
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("foundation", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() { _, _ = fmt.Fprintln(out, usage) }
	root := flags.String("workspace", ".", "workspace directory")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	argv := flags.Args()
	if len(argv) == 0 {
		return errUsage
	}
	counts := map[string]int{"discover": 2, "list": 2, "inspect": 3, "drift": 3, "build": 4, "qualify": 5, "verify": 6}
	if counts[argv[0]] != len(argv) {
		return errUsage
	}
	ws, err := workspace.Open(*root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, ws.Close()) }()
	manifest, err := ws.Read(argv[1])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	catalog, err := foundation.Discover(manifest)
	if err != nil {
		return err
	}
	switch argv[0] {
	case "discover":
		return enc.Encode(catalog)
	case "list":
		return listOperations(enc, catalog)
	case "inspect":
		return inspectOperation(enc, catalog, argv[2])
	case "drift":
		return reportDrift(enc, catalog, ws, argv[2])
	}

	plan, err := ws.Read(argv[2])
	if err != nil {
		return err
	}
	implementation, err := executableDigest()
	if err != nil {
		return err
	}
	pkg, err := foundation.Build(manifest, plan, fixtureTrust(catalog.Namespace, implementation))
	if err != nil {
		return err
	}
	if argv[0] == "build" {
		if err := pkg.Publish(ctx, ws, argv[3]); err != nil {
			return err
		}
		return enc.Encode(pkg.Info())
	}
	suite, err := ws.Read(argv[4])
	if err != nil {
		return err
	}
	if argv[0] == "qualify" {
		receipt, err := pkg.Qualify(ctx, ws, argv[3], suite)
		if err != nil {
			return err
		}
		return enc.Encode(receipt)
	}
	claimed, err := ws.Read(argv[5])
	if err != nil {
		return err
	}
	receipt, err := pkg.VerifyReceipt(ctx, ws, argv[3], suite, claimed)
	if err != nil {
		return err
	}
	return enc.Encode(receipt)
}

// The trusted launcher owns the executable and its directory.
func executableDigest() (_ string, err error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
