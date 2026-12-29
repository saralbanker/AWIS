//go:build !linux && !darwin

package workspace

import "context"

// Workspace is unavailable on platforms outside AWIS's release targets.
type Workspace struct{}

func Open(string) (*Workspace, error) { return nil, ErrUnsupported }
func (*Workspace) Close() error       { return nil }
func (*Workspace) Read(string) ([]byte, error) {
	return nil, ErrUnsupported
}
func (*Workspace) Publish(context.Context, string, map[string][]byte) error {
	return ErrUnsupported
}
func (*Workspace) Names(string, int) ([]string, error) {
	return nil, ErrUnsupported
}
func (*Workspace) PublishRevision(context.Context, string, []byte, map[string][]byte) error {
	return ErrUnsupported
}
