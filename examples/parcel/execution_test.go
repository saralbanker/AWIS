package parcel_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/awis/awis/examples/parcel"
	dispatch "github.com/awis/awis/examples/parcel/dispatch"
	member "github.com/awis/awis/examples/parcel/member/generated"
	quote "github.com/awis/awis/examples/parcel/quote"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

func closeAfter(t *testing.T, c interface{ Close() error }) {
	t.Helper()
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
}

func startDispatch(t *testing.T, adapter dispatch.Adapter, in dispatch.Inputs) (*dispatch.Session, sdk.InstanceID) {
	t.Helper()
	s, err := dispatch.Open(t.Context(), adapter)
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, s)
	id, err := s.Submit(t.Context(), "request", in)
	if err != nil {
		t.Fatal(err)
	}
	return s, id
}

func drive(t *testing.T, s *dispatch.Session, id sdk.InstanceID, want sdk.InstanceStatus) sdk.WorkflowInstance {
	t.Helper()
	state, err := s.Drive(t.Context(), id)
	if err != nil || state.Status != want {
		t.Fatalf("Drive got %s, %v; want %s", state.Status, err, want)
	}
	return state
}

type parallelProbe struct {
	parcel.Dispatch
	rating, screening chan struct{}
}

func (p parallelProbe) Rate(sc sdk.StepContext, in dispatch.RateInput) (dispatch.RateOutput, error) {
	close(p.rating)
	select {
	case <-p.screening:
		return p.Dispatch.Rate(sc, in)
	case <-time.After(time.Second):
		return dispatch.RateOutput{}, errors.New("screen did not overlap rate")
	}
}

func (p parallelProbe) Screen(sc sdk.StepContext, in dispatch.ScreenInput) (dispatch.ScreenOutput, error) {
	close(p.screening)
	select {
	case <-p.rating:
		return p.Dispatch.Screen(sc, in)
	case <-time.After(time.Second):
		return dispatch.ScreenOutput{}, errors.New("rate did not overlap screen")
	}
}

func TestConcurrentJoinAndTypedResults(t *testing.T) {
	p := parallelProbe{rating: make(chan struct{}), screening: make(chan struct{})}
	s, id := startDispatch(t, p, dispatch.Inputs{Reference: "P2", Grams: "501", Express: true})
	inst := drive(t, s, id, sdk.InstanceStatusCompleted)
	result, err := dispatch.ReadResult(inst)
	if err != nil || result.Automatic == nil || result.Automatic.Label != "P2:825:auto" {
		t.Fatalf("result %+v %v", result, err)
	}
	events, err := s.Events(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	var finished []string
	for i, e := range events {
		if e.SequenceNum != i+1 {
			t.Fatalf("out-of-order rows %v", events)
		}
		if e.EventType == sdk.EventTypeStepCompleted {
			finished = append(finished, e.StepID)
		}
	}
	if !slices.Equal(finished, []string{"lookup", "rate", "screen", "combine", "decide", "automatic"}) {
		t.Fatalf("settlement order %v", finished)
	}
	inst.Variables["blocked"] = map[string]any{"reason": "bad"}
	if _, err = dispatch.ReadResult(inst); err == nil {
		t.Error("multiple terminal results accepted")
	}
	delete(inst.Variables, "blocked")
	inst.Variables["automatic"] = map[string]any{"label": true}
	if _, err = dispatch.ReadResult(inst); err == nil {
		t.Error("wrong terminal type accepted")
	}
}

type lookupProbe struct {
	parcel.Dispatch
	mode          string
	release, done chan struct{}
}

func (p lookupProbe) Lookup(sc sdk.StepContext, in dispatch.LookupInput) (dispatch.LookupOutput, error) {
	switch p.mode {
	case "temporary":
		if sc.Attempt == 1 {
			return dispatch.LookupOutput{}, errors.New("transient")
		}
	case "panic":
		panic("synthetic lookup failure")
	case "late":
		defer close(p.done)
		<-p.release
	}
	return p.Dispatch.Lookup(sc, in)
}

func TestRetryLimitsAndFailureRouting(t *testing.T) {
	for _, tc := range []struct {
		mode, ref, code string
		attempts        int
	}{
		{"temporary", "P1", "handler_error", 2}, {"missing", "unknown", "handler_error", 2},
		{"panic", "P1", "handler_panic", 1}, {"late", "P1", "timeout", 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			p := lookupProbe{mode: tc.mode, release: make(chan struct{}), done: make(chan struct{})}
			s, id := startDispatch(t, p, dispatch.Inputs{Reference: tc.ref, Grams: "1"})
			if tc.mode == "late" {
				// A timeout settles before this native goroutine exits.
				t.Cleanup(func() {
					close(p.release)
					select {
					case <-p.done:
					case <-time.After(2 * time.Second):
						t.Error("handler did not drain")
					}
				})
			}
			out, err := dispatch.ReadResult(drive(t, s, id, sdk.InstanceStatusCompleted))
			if err != nil {
				t.Fatal(err)
			}
			if tc.mode == "temporary" {
				if out.Automatic == nil || out.Automatic.Label != "P1:375:auto" {
					t.Fatalf("bad recovery: %+v", out)
				}
			} else if out.Unavailable == nil || out.Unavailable.Reason != "unavailable:"+tc.ref {
				t.Fatalf("wrong error target: %+v", out)
			}
			events, err := s.Events(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			attempts, failures := 0, 0
			for _, e := range events {
				if e.EventType == sdk.EventTypeStepStarted && e.StepID == "lookup" {
					attempts++
				}
				if e.EventType == sdk.EventTypeStepFailed {
					failures++
					var f struct {
						Attempt  int
						Retrying bool
						Error    struct{ Code string }
					}
					if err := json.Unmarshal(e.Payload, &f); err != nil || f.Error.Code != tc.code || f.Attempt != failures || f.Retrying != (failures < tc.attempts) {
						t.Fatalf("failure evidence %s %v", e.Payload, err)
					}
				}
				if tc.mode != "temporary" && e.StepID != "" && e.StepID != "lookup" && e.StepID != "unavailable" {
					t.Errorf("unexpected ordinary path: %s", e.StepID)
				}
			}
			want := tc.attempts
			if tc.mode == "temporary" {
				want--
			}
			if attempts != tc.attempts || failures != want {
				t.Errorf("%d starts and %d failures", attempts, failures)
			}
		})
	}
}

func TestWaitBoundaries(t *testing.T) {
	for _, op := range []string{"early", "cancel", "expire", "cancel-before-start"} {
		t.Run(op, func(t *testing.T) {
			ctx := t.Context()
			s, id := startDispatch(t, parcel.Dispatch{}, dispatch.Inputs{Reference: "P1", Grams: "2501", Express: true})
			if op == "cancel" || op == "expire" {
				waiting := drive(t, s, id, sdk.InstanceStatusWaiting)
				if _, err := dispatch.ReadResult(waiting); err == nil {
					t.Fatal("waiting result accepted")
				}
			}
			want := sdk.InstanceStatusCancelled
			switch op {
			case "early":
				want = sdk.InstanceStatusCompleted
				for range 2 {
					if err := s.SignalReview(ctx, id, dispatch.ReviewOutput{Approved: true, Reviewer: "Pat"}); err != nil {
						t.Fatal(err)
					}
				}
			case "expire":
				want = sdk.InstanceStatusFailed
				time.Sleep(1100 * time.Millisecond)
			default:
				if err := s.Cancel(ctx, id, "stopped by operator"); err != nil {
					t.Fatal(err)
				}
			}
			state := drive(t, s, id, want)
			if op == "early" && state.Variables["release"] == nil {
				t.Fatal("approval lost")
			}
			events, err := s.Events(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			delivered, expired := 0, false
			for _, e := range events {
				if e.EventType == sdk.EventTypeSignalReceived {
					delivered++
				}
				if e.EventType == sdk.EventTypeStepFailed && e.StepID == "review" {
					var f struct{ Error struct{ Code string } }
					if err := json.Unmarshal(e.Payload, &f); err != nil {
						t.Fatal(err)
					}
					expired = f.Error.Code == "signal_timeout"
				}
				if op != "early" && (e.StepID == "release" || e.StepID == "decline" || e.StepID == "automatic") {
					t.Fatalf("successor %s ran", e.StepID)
				}
				if op == "cancel-before-start" && e.EventType == sdk.EventTypeStepStarted {
					t.Fatal("forward dispatch after cancellation")
				}
			}
			if (op == "early" && delivered != 1) || (op != "early" && delivered != 0) || expired != (op == "expire") {
				t.Errorf("delivery=%d expiry=%t", delivered, expired)
			}
		})
	}
}

func TestQuoteVersionsShareHost(t *testing.T) {
	ctx := t.Context()
	first, one, _, err := quote.Compile(parcel.Quote{})
	if err != nil {
		t.Fatal(err)
	}
	second, two, _, err := member.Compile(parcel.MemberQuote{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := workflowhost.Open(":memory:", append(one, two...)...)
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, h)
	for _, def := range []*sdk.WorkflowDefinition{first, second} {
		if err = h.Register(ctx, *def); err != nil {
			t.Fatal(err)
		}
	}
	if err = h.Register(ctx, *first); err == nil {
		t.Fatal("duplicate registration accepted")
	}
	in := map[string]any{"reference": "A", "grams": "501", "express": true}
	if id, err := h.Submit(ctx, first.Namespace, first.ID, "3.0.0", in); err == nil || id != "" {
		t.Fatal("unregistered version admitted")
	}
	i1, err := h.Submit(ctx, first.Namespace, first.ID, first.Version, in)
	if err != nil {
		t.Fatal(err)
	}
	in["member"] = true
	i2, err := h.Submit(ctx, second.Namespace, second.ID, second.Version, in)
	if err != nil || i2 == i1 {
		t.Fatalf("v2 admission %q: %v", i2, err)
	}
	for range 3 {
		if err = h.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	v1, err := h.Instance(ctx, i1)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := h.Instance(ctx, i2)
	if err != nil {
		t.Fatal(err)
	}
	old, err := quote.ReadResult(v1)
	if err != nil || old.Quote == nil || old.Quote.Record != "A:700" {
		t.Fatalf("v1: %+v %v", old, err)
	}
	next, err := member.ReadResult(v2)
	if err != nil || next.Quote == nil || next.Quote.Record != "A:600" {
		t.Fatalf("v2: %+v %v", next, err)
	}
	if _, err = quote.ReadResult(v2); err == nil {
		t.Fatal("cross-version result accepted")
	}
	if _, err = member.ReadResult(v1); err == nil {
		t.Fatal("cross-version result accepted")
	}
}
