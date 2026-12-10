// Package workspace confines authoring file operations to a caller-selected directory.
package workspace

import "errors"

// MaxFileBytes bounds every artifact and fixture read or written by authoring.
const MaxFileBytes = 64 << 10

var (
	ErrInvalidPath = errors.New("expected a normal relative workspace path to a regular file or directory")
	ErrExists      = errors.New("package destination already exists")
	ErrTooLarge    = errors.New("file exceeds 64 KiB")
	ErrUnsupported = errors.New("secure workspace publication is unavailable on this platform")
)
