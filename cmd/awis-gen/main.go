// awis-gen is the experimental source generation CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/awis/awis/internal/workflowgen"
)

func main() {
	root := flag.String("workspace", ".", "existing workspace directory")
	spec := flag.String("spec", "", "requirements JSON relative to the workspace")
	out := flag.String("out", "", "new output directory relative to the workspace")
	flag.Parse()
	if *spec == "" || *out == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := workflowgen.Generate(ctx, *root, *spec, *out)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "awis-gen:", err)
		os.Exit(1)
	}
	fmt.Println(*out)
}
