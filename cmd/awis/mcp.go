package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/authormcp"
)

const mcpUsage = `Usage:
  awis mcp serve --stdio --workspace <directory> [--development]

Use a dedicated workspace directory for generated fixture bundles.
`

func init() {
	commands["mcp"] = command{fn: runMCP, summary: "Serve authoring tools over stdio"}
}

func runMCP(args []string) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Print(mcpUsage)
		return
	}
	if len(args) == 0 || args[0] != "serve" {
		fail(2, "expected mcp serve", "", "run awis mcp --help for usage")
	}
	flags := flag.NewFlagSet("mcp serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	stdio := flags.Bool("stdio", true, "serve over standard input and output")
	root := flags.String("workspace", "", "dedicated workspace directory")
	development := flags.Bool("development", false, "enable isolated workflow engineering tools")
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(mcpUsage)
		return
	}
	if err != nil || flags.NArg() != 0 || !*stdio || *root == "" {
		fail(2, "expected stdio transport and an explicit workspace directory", "", "run awis mcp --help for usage")
	}
	ws, err := workspace.Open(*root)
	if err != nil {
		fail(1, "could not open the MCP workspace", "", "choose an existing dedicated directory")
	}
	in, out, restore, err := openMCPStdio()
	if err != nil {
		_ = ws.Close()
		fail(1, "could not prepare MCP standard streams", "", "")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	serve := authormcp.Serve
	if *development {
		serve = authormcp.ServeDevelopment
	}
	serveErr := serve(ctx, in, out, ws)
	stop()
	restore()
	if err := errors.Join(serveErr, ws.Close()); err != nil {
		fail(1, err.Error(), "", "")
	}
}
