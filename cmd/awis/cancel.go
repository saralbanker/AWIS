package main

// cancel.go — 'awis cancel' command (TDS-07 §4; M14-C3 T7).
//
// Cancels a running or waiting instance. With --compensate, transitions the
// instance to the compensating state instead of cancelled (M06 path).

import (
	"context"
	"fmt"

	"github.com/awis/awis/internal/core"
)

// cancellationSetter records a request for the dispatcher that owns execution.
type cancellationSetter interface {
	TrySetCancellationIntent(ctx context.Context, instanceID core.InstanceID, reason string, compensate bool) (bool, error)
	CancellationIntent(ctx context.Context, instanceID core.InstanceID) (reason string, compensate bool, requested bool, err error)
}

func init() {
	commands["cancel"] = command{fn: runCancel, summary: "Cancel a running or waiting instance"}
}

// cancelOutput is the JSON schema for 'awis cancel --json' (TDS-07 §4).
type cancelOutput struct {
	InstanceID string  `json:"instance_id"`
	Requested  bool    `json:"requested"`
	Compensate bool    `json:"compensate"`
	Reason     *string `json:"reason"`
}

func runCancel(args []string) {
	fs := newFlagSet("cancel")
	var reason string
	var compensate bool
	fs.StringVar(&reason, "reason", "", "Cancellation reason")
	fs.BoolVar(&compensate, "compensate", false, "Run compensation handlers")
	mustParse(fs, args)

	rest := fs.Args()
	if len(rest) < 1 {
		fail(2, "cancel requires an <instance-id> argument", "", "awis cancel <instance-id>")
	}
	instanceID := core.InstanceID(rest[0])

	store, err := OpenStorage(globalDataDir)
	if err != nil {
		fail(1, fmt.Sprintf("cancel: cannot open storage: %s", err), globalDataDir+"/runtime.db", "check file permissions")
	}

	ctx := context.Background()

	// Verify instance exists.
	inst, serr := store.GetInstance(ctx, instanceID)
	if serr != nil {
		fail(1, fmt.Sprintf("instance %q not found", instanceID),
			"--data-dir "+globalDataDir,
			"awis status")
	}

	// Check not already in terminal state.
	switch inst.Status {
	case core.InstanceStatusCompleted, core.InstanceStatusFailed,
		core.InstanceStatusCancelled, core.InstanceStatusCompensated,
		core.InstanceStatusCompensationFailed:
		fail(1, fmt.Sprintf("instance %q is already in terminal state: %s", instanceID, inst.Status),
			string(instanceID),
			"awis trace "+string(instanceID))
	}

	cs, ok := store.(cancellationSetter)
	if !ok {
		fail(1, "cancel: storage does not support durable cancellation intent", string(instanceID), "")
	}
	first, err := cs.TrySetCancellationIntent(ctx, instanceID, reason, compensate)
	if err != nil {
		fail(1, fmt.Sprintf("cancel: %s", err), string(instanceID), "awis trace "+string(instanceID))
	}
	if !first {
		var requested bool
		reason, compensate, requested, err = cs.CancellationIntent(ctx, instanceID)
		if err != nil || !requested {
			fail(1, fmt.Sprintf("instance %q already has a workflow decision", instanceID),
				string(instanceID), "awis trace "+string(instanceID))
		}
	}

	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}

	if globalJSON {
		out := cancelOutput{
			InstanceID: string(instanceID),
			Requested:  true,
			Compensate: compensate,
			Reason:     reasonPtr,
		}
		emitJSON(out)
		return
	}

	// TDS-07 §4 human output:
	// Cancellation requested: i-a1b2c3
	// In-flight steps will complete; no new steps will start.
	fmt.Printf("Cancellation requested: %s\n", instanceID)
	fmt.Printf("In-flight steps will complete; no new steps will start.\n")
	if compensate {
		// TDS-07 §4 --compensate output:
		// → Instance transitions to 'compensating'; compensation plan runs
		// → Final status: compensated
		fmt.Printf("→ Instance transitions to 'compensating'; compensation plan runs\n")
		fmt.Printf("→ Final status: compensated\n")
	}
}
