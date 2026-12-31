package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: harness <phase2|phase3|phase4|phase5|phase6|phase6-worker|phase7|phase8> [outDir] [args...]\n")
		os.Exit(2)
	}
	cmd := os.Args[1]
	var err error
	switch cmd {
	case "phase2":
		err = runPhase2(os.Args[2])
	case "phase3":
		err = runPhase3(os.Args[2])
	case "phase4":
		err = runPhase4(os.Args[2])
	case "phase5":
		err = runPhase5(os.Args[2])
	case "phase6":
		err = runPhase6(os.Args[2])
	case "phase6-worker":
		err = runPhase6Worker(os.Args[2], os.Args[3], os.Args[4])
	case "phase7":
		err = runPhase7(os.Args[2])
	case "phase8":
		dur := "60"
		if len(os.Args) > 3 {
			dur = os.Args[3]
		}
		err = runPhase8(os.Args[2], dur)
	default:
		err = fmt.Errorf("unknown command: %s", cmd)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}
