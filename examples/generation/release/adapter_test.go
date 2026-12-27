package release

import (
	"errors"
	"regexp"
	"strings"

	wf "github.com/awis/awis/examples/generation/release/generated"
	"github.com/awis/awis/sdk"
)

type screeningRules struct{}

var datasetID = regexp.MustCompile(`^DS-[0-9]{4}$`)

func (screeningRules) Screen(_ sdk.StepContext, input wf.ScreenInput) (wf.ScreenOutput, error) {
	id := strings.TrimSpace(input.Dataset)
	if !datasetID.MatchString(id) {
		return wf.ScreenOutput{}, errors.New("invalid dataset ID")
	}
	switch input.Classification {
	case "public":
		return wf.ScreenOutput{Dataset: id, Publishable: true}, nil
	case "restricted":
		return wf.ScreenOutput{Dataset: id}, nil
	default:
		return wf.ScreenOutput{}, errors.New("unknown classification")
	}
}

func (screeningRules) Manifest(_ sdk.StepContext, input wf.ManifestInput) (wf.ManifestOutput, error) {
	return wf.ManifestOutput{Manifest: "release-manifest:" + input.Dataset}, nil
}

func (screeningRules) Hold(_ sdk.StepContext, input wf.HoldInput) (wf.HoldOutput, error) {
	return wf.HoldOutput{Reason: "release-denied:" + input.Dataset}, nil
}
