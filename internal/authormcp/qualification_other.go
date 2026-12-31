//go:build !linux

package authormcp

import (
	"errors"
	"os"
	"os/exec"
)

func lockQualification(string) (*os.File, error) {
	return nil, errors.New("managed qualification requires Linux")
}

func configureQualificationProcess(*exec.Cmd) {}
