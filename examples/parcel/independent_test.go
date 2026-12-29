package parcel_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/awis/awis/examples/parcel"
	dispatch "github.com/awis/awis/examples/parcel/dispatch"
	member "github.com/awis/awis/examples/parcel/member/generated"
	quote "github.com/awis/awis/examples/parcel/quote"
	"github.com/awis/awis/sdk"
)

type oracleSession[I any] interface {
	Submit(context.Context, string, I) (sdk.InstanceID, error)
	Drive(context.Context, sdk.InstanceID) (sdk.WorkflowInstance, error)
	Instance(context.Context, sdk.InstanceID) (sdk.WorkflowInstance, error)
}

func oracleRun[I any](t *testing.T, s oracleSession[I], input, changed I, conflict error,
	signal func(sdk.InstanceID) error) sdk.WorkflowInstance {
	t.Helper()
	ctx, key := t.Context(), t.Name()
	id, err := s.Submit(ctx, key, input)
	if err != nil || id == "" {
		t.Fatalf("submit got id %q, error %v", id, err)
	}
	if _, err := s.Submit(ctx, key, changed); !errors.Is(err, conflict) {
		t.Fatalf("changed inputs got %v, want %v", err, conflict)
	}
	state, err := s.Drive(ctx, id)
	if signal != nil {
		if err != nil || state.Status != sdk.InstanceStatusWaiting {
			t.Fatalf("before decision got %v, error %v, want waiting", state.Status, err)
		}
		oracleAbsent(t, state, "automatic", "release", "decline")
		if err := signal(id); err != nil {
			t.Fatal(err)
		}
		state, err = s.Drive(ctx, id)
	}
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.Submit(ctx, key, input); err != nil || again != id {
		t.Fatalf("replay got %q, error %v, want original id %q", again, err, id)
	}
	stored, err := s.Instance(ctx, id)
	if err != nil || stored.Status != state.Status {
		t.Fatalf("instance got %v, error %v, drive returned %v", stored.Status, err, state.Status)
	}
	return stored
}

func oracleAbsent(t *testing.T, state sdk.WorkflowInstance, steps ...string) {
	t.Helper()
	for _, step := range steps {
		if out, ok := state.Variables[step]; ok {
			t.Errorf("unexpected output from %s = %v", step, out)
		}
	}
}

func oraclePort(t *testing.T, state sdk.WorkflowInstance, step, port, want string) {
	t.Helper()
	out, ok := state.Variables[step].(map[string]any)
	if !ok || out[port] != want {
		t.Errorf("%s.%s got %v, want %q", step, port, out[port], want)
	}
}

// An empty result means failure. Only one terminal step may publish a result.
func oracleOutcome(t *testing.T, state sdk.WorkflowInstance, base, step, want string) {
	t.Helper()
	status := sdk.InstanceStatusCompleted
	if want == "" {
		status, step = sdk.InstanceStatusFailed, ""
	}
	if base != "" {
		oraclePort(t, state, "rate", "cents", base)
	}
	if state.Status != status {
		t.Errorf("got status %v, want %v", state.Status, status)
	}
	for name, port := range map[string]string{
		"quote": "record", "automatic": "label", "release": "label",
		"decline": "reason", "blocked": "reason", "unavailable": "reason",
	} {
		if name == step {
			oraclePort(t, state, name, port, want)
		} else {
			oracleAbsent(t, state, name)
		}
	}
}

var oracleBadGrams = []string{
	"", "0", "000", "-1", "+1", " 1", "1 ", "5\t0", "1.5", "1e3", "５０１",
	"501g", "20001", "18446744073709551617",
}

func TestIndependentParcelQuotes(t *testing.T) {
	v1, err := quote.Open(t.Context(), parcel.Quote{})
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, v1)
	v2, err := member.Open(t.Context(), parcel.MemberQuote{})
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, v2)

	type price struct {
		ref, grams       string
		express          bool
		base, discounted string
	}
	cases := []price{
		{"P1", "1", false, "375", "275"},
		{"P2", "500", false, "375", "275"},
		{"P2", "501", false, "450", "350"},
		{"P1", "501", true, "700", "600"},
		{"P2", "00501", true, "700", "600"},
		{"P2", "3501", false, "900", "800"},
		{"P3", "20000", true, "3550", "3450"},
	}
	for _, grams := range oracleBadGrams {
		cases = append(cases, price{ref: "P1", grams: grams})
	}
	for _, p := range cases {
		for _, version := range []string{"v1", "v2", "v2-member"} {
			t.Run(fmt.Sprintf("%s/%s/%q/express=%t", version, p.ref, p.grams, p.express), func(t *testing.T) {
				var state sdk.WorkflowInstance
				want := p.base
				if version == "v1" {
					in := quote.Inputs{Reference: p.ref, Grams: p.grams, Express: p.express}
					changed := in
					changed.Express = !in.Express
					state = oracleRun(t, v1, in, changed, quote.ErrRequestConflict, nil)
				} else {
					in := member.Inputs{Reference: p.ref, Grams: p.grams, Express: p.express, Member: version == "v2-member"}
					changed := in
					changed.Member = !in.Member
					state = oracleRun(t, v2, in, changed, member.ErrRequestConflict, nil)
					if in.Member {
						want = p.discounted
					}
				}
				if want != "" {
					want = p.ref + ":" + want
				}
				oracleOutcome(t, state, p.base, "quote", want)
			})
		}
	}
}

func TestIndependentParcelDispatch(t *testing.T) {
	s, err := dispatch.Open(t.Context(), parcel.Dispatch{})
	if err != nil {
		t.Fatal(err)
	}
	closeAfter(t, s)
	type route struct {
		name, ref, grams string
		express          bool
		base, total      string
		review           *dispatch.ReviewOutput
		step, result     string
	}
	yes := &dispatch.ReviewOutput{Approved: true, Reviewer: "Sam"}
	no := &dispatch.ReviewOutput{Reviewer: "Ari"}
	blank := &dispatch.ReviewOutput{Reviewer: " \t"}
	empty := &dispatch.ReviewOutput{Approved: true}
	cases := []route{
		{"local", "P1", "2000", true, "850", "850", nil, "automatic", "P1:850:auto"},
		{"remote", "P2", "2000", true, "850", "975", nil, "automatic", "P2:975:auto"},
		{"below", "P1", "2500", true, "925", "925", nil, "automatic", "P1:925:auto"},
		{"threshold", "P1", "2501", true, "1000", "1000", yes, "release", "P1:1000:Sam"},
		{"remote-below", "P2", "3500", false, "825", "950", nil, "automatic", "P2:950:auto"},
		{"remote-review", "P2", "3501", false, "900", "1025", yes, "release", "P2:1025:Sam"},
		{"decline", "P2", "3501", false, "900", "1025", no, "decline", "declined:Ari"},
		{"empty-approval", "P1", "2501", true, "1000", "1000", empty, "", ""},
		{"blank-approval", "P1", "2501", true, "1000", "1000", &dispatch.ReviewOutput{Approved: true, Reviewer: " \t"}, "", ""},
		{"empty-decline", "P1", "2501", true, "1000", "1000", &dispatch.ReviewOutput{}, "", ""},
		{"blank-decline", "P1", "2501", true, "1000", "1000", blank, "", ""},
		{"blocked-low", "P3", "1", false, "375", "", nil, "blocked", "blocked"},
		{"blocked-high", "P3", "20000", true, "3550", "", nil, "blocked", "blocked"},
		{"missing", "P404", "500", false, "", "", nil, "unavailable", "unavailable:P404"},
	}
	for _, grams := range oracleBadGrams {
		cases = append(cases, route{name: fmt.Sprintf("invalid-%q", grams), ref: "P1", grams: grams})
	}
	for _, r := range cases {
		t.Run(r.name, func(t *testing.T) {
			in := dispatch.Inputs{Reference: r.ref, Grams: r.grams, Express: r.express}
			changed := in
			changed.Reference = "P99"
			var signal func(sdk.InstanceID) error
			if r.review != nil {
				signal = func(id sdk.InstanceID) error { return s.SignalReview(t.Context(), id, *r.review) }
			}
			state := oracleRun(t, s, in, changed, dispatch.ErrRequestConflict, signal)
			oracleOutcome(t, state, r.base, r.step, r.result)
			if r.total != "" {
				oraclePort(t, state, "combine", "total", r.total)
			} else {
				oracleAbsent(t, state, "decide", "review")
			}
		})
	}
}
