//go:build !linux

package managedhost

import "errors"

type owner struct{}

func takeOwnership(string, Ownership) (*owner, error) {
	return nil, errors.New("managed SQLite ownership is supported on Linux")
}

func (*owner) close() error { return nil }
