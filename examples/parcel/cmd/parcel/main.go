// Command parcel is a trusted local application with synthetic providers.
// Its command line simulates an authorized operator, not authentication.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/awis/awis/examples/parcel"
	dispatch "github.com/awis/awis/examples/parcel/dispatch"
	member "github.com/awis/awis/examples/parcel/member/generated"
	quote "github.com/awis/awis/examples/parcel/quote"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type request struct {
	workflow, version, ref, grams, decision, reviewer string
	express, member, trace                            bool
}

type receipt struct {
	Workflow string                 `json:"workflow"`
	Version  sdk.SemVer             `json:"version"`
	Instance sdk.InstanceID         `json:"instance"`
	Status   sdk.InstanceStatus     `json:"status"`
	Result   any                    `json:"result,omitempty"`
	Failures []workflowhost.Failure `json:"failures,omitempty"`
	Events   []sdk.ExecutionEvent   `json:"events,omitempty"`
}

func main() {
	var r request
	flag.StringVar(&r.workflow, "workflow", "dispatch", "dispatch or quote")
	flag.StringVar(&r.version, "version", "1.0.0", "exact version (quote also supports 2.0.0)")
	flag.StringVar(&r.ref, "ref", "P1", "P1 local, P2 remote, P3 blocked")
	flag.StringVar(&r.grams, "grams", "500", "decimal grams, 1–20000")
	flag.BoolVar(&r.express, "express", false, "select express service")
	flag.BoolVar(&r.member, "member", false, "apply membership to quote 2.0.0")
	flag.StringVar(&r.decision, "decision", "", "simulate approve, decline or cancel at a dispatch wait")
	flag.StringVar(&r.reviewer, "reviewer", "", "operator for approve or decline")
	flag.BoolVar(&r.trace, "trace", false, "include full synthetic event history in the receipt")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	result, err := r.execute(ctx)
	cancel()
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "parcel:", err)
		os.Exit(1)
	}
	if result.Status == sdk.InstanceStatusFailed {
		os.Exit(1)
	}
}

func (r request) execute(ctx context.Context) (receipt, error) {
	if r.member && (r.workflow != "quote" || r.version != "2.0.0") {
		return receipt{}, errors.New("-member requires quote 2.0.0")
	}
	if r.decision != "" && (r.workflow != "dispatch" || (r.decision != "approve" && r.decision != "decline" && r.decision != "cancel")) {
		return receipt{}, errors.New("use approve, decline or cancel for dispatch")
	}
	switch r.workflow + "@" + r.version {
	case "quote@1.0.0":
		s, err := quote.Open(ctx, parcel.Quote{})
		if err != nil {
			return receipt{}, err
		}
		return run(ctx, s, quote.Inputs{Reference: r.ref, Grams: r.grams, Express: r.express}, quote.ReadResult, r.trace, nil)
	case "quote@2.0.0":
		s, err := member.Open(ctx, parcel.MemberQuote{})
		if err != nil {
			return receipt{}, err
		}
		return run(ctx, s, member.Inputs{Reference: r.ref, Grams: r.grams, Express: r.express, Member: r.member}, member.ReadResult, r.trace, nil)
	case "dispatch@1.0.0":
		s, err := dispatch.Open(ctx, parcel.Dispatch{})
		if err != nil {
			return receipt{}, err
		}
		var decide func(sdk.InstanceID) error
		if r.decision != "" {
			decide = func(id sdk.InstanceID) error {
				if r.decision == "cancel" {
					return s.Cancel(ctx, id, "operator cancelled")
				}
				return s.SignalReview(ctx, id, dispatch.ReviewOutput{Approved: r.decision == "approve", Reviewer: r.reviewer})
			}
		}
		return run(ctx, s, dispatch.Inputs{Reference: r.ref, Grams: r.grams, Express: r.express}, dispatch.ReadResult, r.trace, decide)
	default:
		return receipt{}, fmt.Errorf("unknown workflow %s@%s; choose dispatch 1.0.0 or quote 1.0.0 / 2.0.0", r.workflow, r.version)
	}
}

type session[T any] interface {
	Submit(context.Context, string, T) (sdk.InstanceID, error)
	Drive(context.Context, sdk.InstanceID) (sdk.WorkflowInstance, error)
	Events(context.Context, sdk.InstanceID) ([]sdk.ExecutionEvent, error)
	Close() error
}

func run[T, R any](ctx context.Context, s session[T], input T, read func(sdk.WorkflowInstance) (R, error), trace bool, decide func(sdk.InstanceID) error) (out receipt, err error) {
	defer func() { err = errors.Join(err, s.Close()) }()
	id, err := s.Submit(ctx, "parcel-demo", input)
	if err != nil {
		return out, err
	}
	state, err := s.Drive(ctx, id)
	if err != nil {
		return out, err
	}
	if state.Status == sdk.InstanceStatusWaiting && decide != nil {
		if err = decide(id); err != nil {
			return out, err
		}
		state, err = s.Drive(ctx, id)
		if err != nil {
			return out, err
		}
	}
	out = receipt{Workflow: state.DefinitionID, Version: state.DefinitionVersion, Instance: id, Status: state.Status}
	if state.Status == sdk.InstanceStatusCompleted {
		out.Result, err = read(state)
		if err != nil {
			return out, err
		}
	}
	events, err := s.Events(ctx, id)
	if err != nil {
		return out, err
	}
	out.Failures, err = workflowhost.Failures(events)
	if trace {
		out.Events = events
	}
	return out, err
}
