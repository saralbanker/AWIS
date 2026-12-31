//go:build !linux

package authormcp

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

func lockQualification(string) (*os.File, error) {
	return nil, errors.New("managed qualification requires Linux")
}

func configureQualificationProcess(*exec.Cmd) {}

func (q *Qualification) generatedConfigured() bool { return false }

func (q *Qualification) compileGenerated(context.Context, string, *qualificationResult) error {
	return errors.New("sandbox requires Linux")
}

func (q *Qualification) executeGenerated(context.Context, string, string, *qualificationResult) (string, error) {
	return "", errors.New("sandbox requires Linux")
}
