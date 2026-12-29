// Package editorial evaluates stories using a generated AWIS workflow.
package editorial

import (
	"context"
	"errors"
	"regexp"
	"strings"

	wf "example.test/editorial/generated"
	"github.com/awis/awis/sdk"
)

type editor struct{}

var slugPattern = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func (editor) Validate(_ sdk.StepContext, in wf.ValidateInput) (wf.ValidateOutput, error) {
	slug := strings.TrimSpace(in.Slug)
	if len(slug) > 24 || !slugPattern.MatchString(slug) {
		return wf.ValidateOutput{}, errors.New("invalid story slug")
	}
	return wf.ValidateOutput{
		Slug:    slug,
		License: strings.TrimSpace(in.License),
		Credit:  strings.TrimSpace(in.Credit),
	}, nil
}

func (editor) Rights(_ sdk.StepContext, in wf.RightsInput) (wf.RightsOutput, error) {
	eligible := in.Credit != "" && (in.License == "staff" || in.License == "licensed")
	return wf.RightsOutput{Eligible: eligible}, nil
}

func (editor) Sponsorship(_ sdk.StepContext, in wf.SponsorshipInput) (wf.SponsorshipOutput, error) {
	return wf.SponsorshipOutput{Review: in.Sponsored}, nil
}

func (editor) Hold(_ sdk.StepContext, in wf.HoldInput) (wf.HoldOutput, error) {
	return wf.HoldOutput{Text: "hold/" + in.Slug}, nil
}

func (editor) Decline(_ sdk.StepContext, in wf.DeclineInput) (wf.DeclineOutput, error) {
	return wf.DeclineOutput{Text: "declined/" + in.Slug}, nil
}

func live(slug, credit string) string {
	return "live/" + slug + " by " + credit
}

func (editor) Direct(_ sdk.StepContext, in wf.DirectInput) (wf.DirectOutput, error) {
	return wf.DirectOutput{Text: live(in.Slug, in.Credit)}, nil
}

func (editor) Publish(_ sdk.StepContext, in wf.PublishInput) (wf.PublishOutput, error) {
	return wf.PublishOutput{Text: live(in.Slug, in.Credit)}, nil
}

// Process runs one story in an isolated session. The caller supplies the
// reviewer's decision, which is sent only if the workflow pauses for review.
func Process(ctx context.Context, slug, license, credit string, sponsored, approved bool) (text string, err error) {
	s, err := wf.Open(ctx, editor{})
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, s.Close()) }()

	id, err := s.Submit(ctx, "story", wf.Inputs{Slug: slug, License: license, Credit: credit, Sponsored: sponsored})
	if err != nil {
		return "", err
	}
	state, err := s.Drive(ctx, id)
	if err != nil {
		return "", err
	}
	if state.Status == sdk.InstanceStatusWaiting {
		if err := s.SignalReview(ctx, id, wf.ReviewOutput{Approved: approved}); err != nil {
			return "", err
		}
		state, err = s.Drive(ctx, id)
		if err != nil {
			return "", err
		}
	}
	result, err := wf.ReadResult(state)
	if err != nil {
		return "", err
	}
	switch {
	case result.Hold != nil:
		return result.Hold.Text, nil
	case result.Direct != nil:
		return result.Direct.Text, nil
	case result.Publish != nil:
		return result.Publish.Text, nil
	case result.Decline != nil:
		return result.Decline.Text, nil
	default:
		return "", errors.New("missing story result")
	}
}
