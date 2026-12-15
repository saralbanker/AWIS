//go:build !linux && !darwin

package main

import (
	"errors"
	"os"
)

func openMCPStdio() (*os.File, *os.File, func(), error) {
	return nil, nil, nil, errors.New("MCP workspaces require Linux or macOS")
}
