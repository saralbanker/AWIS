// Package parcel supplies synthetic business operations for two workflows.
// Generated packages own the wiring. This application owns units and policy.
package parcel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	dispatch "github.com/awis/awis/examples/parcel/dispatch"
	member "github.com/awis/awis/examples/parcel/member/generated"
	quote "github.com/awis/awis/examples/parcel/quote"
	"github.com/awis/awis/sdk"
)

// BaseRate returns cents for a whole number of grams. Check the domain
// before arithmetic. Discounts and regional charges belong to consumers.
func BaseRate(grams string, express bool) (string, error) {
	g, err := strconv.ParseUint(grams, 10, 16)
	if err != nil || g == 0 || g > 20000 {
		return "", errors.New("grams must be decimal digits from 1 through 20000")
	}
	cents := 300 + 75*((int(g)+499)/500)
	if express {
		cents += 250
	}
	return strconv.Itoa(cents), nil
}

type Quote struct{}
type MemberQuote struct{}
type Dispatch struct{}

var (
	_ quote.Adapter    = Quote{}
	_ member.Adapter   = MemberQuote{}
	_ dispatch.Adapter = Dispatch{}
)

func (Quote) Rate(_ sdk.StepContext, in quote.RateInput) (quote.RateOutput, error) {
	cents, err := BaseRate(in.Grams, in.Express)
	return quote.RateOutput{Cents: cents}, err
}

func (Quote) Quote(_ sdk.StepContext, in quote.QuoteInput) (quote.QuoteOutput, error) {
	return quote.QuoteOutput{Record: in.Reference + ":" + in.Cents}, nil
}

func (MemberQuote) Rate(_ sdk.StepContext, in member.RateInput) (member.RateOutput, error) {
	cents, err := BaseRate(in.Grams, in.Express)
	return member.RateOutput{Cents: cents}, err
}

func (MemberQuote) Quote(_ sdk.StepContext, in member.QuoteInput) (member.QuoteOutput, error) {
	cents, err := strconv.Atoi(in.Cents)
	if err != nil {
		return member.QuoteOutput{}, err
	}
	if in.Member {
		cents -= 100
	}
	return member.QuoteOutput{Record: fmt.Sprintf("%s:%d", in.Reference, cents)}, nil
}

func (Dispatch) Lookup(_ sdk.StepContext, in dispatch.LookupInput) (dispatch.LookupOutput, error) {
	switch in.Reference {
	case "P1":
		return dispatch.LookupOutput{Zone: "local"}, nil
	case "P2":
		return dispatch.LookupOutput{Zone: "remote"}, nil
	case "P3":
		return dispatch.LookupOutput{Zone: "blocked"}, nil
	default:
		return dispatch.LookupOutput{}, errors.New("destination unavailable")
	}
}

func (Dispatch) Rate(_ sdk.StepContext, in dispatch.RateInput) (dispatch.RateOutput, error) {
	cents, err := BaseRate(in.Grams, in.Express)
	return dispatch.RateOutput{Cents: cents}, err
}

func (Dispatch) Screen(_ sdk.StepContext, in dispatch.ScreenInput) (dispatch.ScreenOutput, error) {
	return dispatch.ScreenOutput{Permitted: in.Zone == "local" || in.Zone == "remote", Remote: in.Zone == "remote"}, nil
}

func (Dispatch) Combine(_ sdk.StepContext, in dispatch.CombineInput) (dispatch.CombineOutput, error) {
	cents, err := strconv.Atoi(in.Cents)
	if err != nil {
		return dispatch.CombineOutput{}, err
	}
	if in.Remote {
		cents += 125
	}
	return dispatch.CombineOutput{Total: strconv.Itoa(cents), Allowed: in.Permitted}, nil
}

func (Dispatch) Decide(_ sdk.StepContext, in dispatch.DecideInput) (dispatch.DecideOutput, error) {
	cents, err := strconv.Atoi(in.Total)
	if err != nil {
		return dispatch.DecideOutput{}, err
	}
	return dispatch.DecideOutput{Review: cents >= 1000}, nil
}

func (Dispatch) Automatic(_ sdk.StepContext, in dispatch.AutomaticInput) (dispatch.AutomaticOutput, error) {
	return dispatch.AutomaticOutput{Label: in.Reference + ":" + in.Total + ":auto"}, nil
}

func (Dispatch) Release(_ sdk.StepContext, in dispatch.ReleaseInput) (dispatch.ReleaseOutput, error) {
	if !in.Approved || strings.TrimSpace(in.Reviewer) == "" {
		return dispatch.ReleaseOutput{}, errors.New("release requires an approving reviewer")
	}
	return dispatch.ReleaseOutput{Label: in.Reference + ":" + in.Total + ":" + in.Reviewer}, nil
}

func (Dispatch) Decline(_ sdk.StepContext, in dispatch.DeclineInput) (dispatch.DeclineOutput, error) {
	if strings.TrimSpace(in.Reviewer) == "" {
		return dispatch.DeclineOutput{}, errors.New("decline requires a reviewer")
	}
	return dispatch.DeclineOutput{Reason: "declined:" + in.Reviewer}, nil
}

func (Dispatch) Blocked(sdk.StepContext, dispatch.BlockedInput) (dispatch.BlockedOutput, error) {
	return dispatch.BlockedOutput{Reason: "blocked"}, nil
}

func (Dispatch) Unavailable(_ sdk.StepContext, in dispatch.UnavailableInput) (dispatch.UnavailableOutput, error) {
	return dispatch.UnavailableOutput{Reason: "unavailable:" + in.Reference}, nil
}
