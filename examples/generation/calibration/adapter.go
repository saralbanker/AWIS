package calibration

import (
	"fmt"
	"strconv"
	"strings"

	wf "github.com/awis/awis/examples/generation/calibration/generated"
	"github.com/awis/awis/sdk"
)

// Bench supplies calibration policy owned by the synthetic application.
type Bench struct{}

var _ wf.Adapter = Bench{}

func (Bench) Normalize(_ sdk.StepContext, input wf.NormalizeInput) (wf.NormalizeOutput, error) {
	sensor := strings.ToUpper(strings.TrimSpace(input.Sensor))
	if sensor != "S-42" {
		return wf.NormalizeOutput{}, fmt.Errorf("unknown sensor %q", sensor)
	}
	mv, err := millivolts(input.Reading)
	if err != nil {
		return wf.NormalizeOutput{}, err
	}
	return wf.NormalizeOutput{Sensor: sensor, Millivolts: strconv.Itoa(mv), Reference: "1000"}, nil
}

func (Bench) Measure(_ sdk.StepContext, input wf.MeasureInput) (wf.MeasureOutput, error) {
	reading, err := millivolts(input.Millivolts)
	if err != nil {
		return wf.MeasureOutput{}, err
	}
	reference, err := millivolts(input.Reference)
	if err != nil {
		return wf.MeasureOutput{}, err
	}
	delta := reading - reference
	return wf.MeasureOutput{Delta: strconv.Itoa(delta), InRange: delta >= -5 && delta <= 5}, nil
}

func (Bench) Certify(_ sdk.StepContext, input wf.CertifyInput) (wf.CertifyOutput, error) {
	return wf.CertifyOutput{Record: fmt.Sprintf("certified:%s:%s", input.Sensor, input.Delta)}, nil
}

func (Bench) Quarantine(_ sdk.StepContext, input wf.QuarantineInput) (wf.QuarantineOutput, error) {
	return wf.QuarantineOutput{Record: fmt.Sprintf("quarantined:%s:%s", input.Sensor, input.Delta)}, nil
}

func millivolts(raw string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 0 || value > 5000 {
		return 0, fmt.Errorf("invalid millivolts %q", raw)
	}
	return value, nil
}
