//go:build linux || darwin

package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// Workspace holds an open root chosen by the caller before accepting paths.
// All descendant path operations reject symbolic links.
type Workspace struct {
	root *os.Root
}

// Open opens the workspace root. The caller must close it after use.
func Open(dir string) (*Workspace, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Workspace{root: root}, nil
}

func (w *Workspace) Close() error { return w.root.Close() }

func validPath(name string) bool {
	return len(name) <= 1024 && name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\\x00")
}

const directoryFlags = unix.O_RDONLY | unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_NOFOLLOW

func (w *Workspace) openDirectory(name string) (*os.File, error) {
	dir, err := w.root.Open(".")
	if err != nil || name == "." {
		return dir, err
	}
	for part := range strings.SplitSeq(name, "/") {
		next, err := unix.Openat(int(dir.Fd()), part, directoryFlags, 0)
		_ = dir.Close()
		if err != nil {
			return nil, safePathError(err)
		}
		dir = os.NewFile(uintptr(next), part)
	}
	return dir, nil
}

func safePathError(err error) error {
	if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		return ErrInvalidPath
	}
	return err
}

// Read returns a bounded regular file. It rejects hard links and special files,
// including named pipes, which could block indefinitely if opened for reading.
func (w *Workspace) Read(name string) ([]byte, error) {
	if !validPath(name) {
		return nil, ErrInvalidPath
	}
	dir, err := w.openDirectory(path.Dir(name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()

	base := path.Base(name)
	var stat unix.Stat_t
	if err := unix.Fstatat(int(dir.Fd()), base, &stat, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, safePathError(err)
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Nlink != 1 {
		return nil, ErrInvalidPath
	}
	fd, err := unix.Openat(int(dir.Fd()), base, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, safePathError(err)
	}
	file := os.NewFile(uintptr(fd), base)
	defer func() { _ = file.Close() }()
	// Check the open file too, since the path may have changed since Fstatat.
	if err := unix.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Nlink != 1 {
		return nil, ErrInvalidPath
	}
	if stat.Size > MaxFileBytes {
		return nil, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if len(data) > MaxFileBytes {
		return nil, ErrTooLarge
	}
	return data, err
}

// Publish stages all files in a private sibling directory and publishes with a
// single no-replace rename. The destination's parent must already exist.
func (w *Workspace) Publish(ctx context.Context, name string, files map[string][]byte) error {
	if !validPath(name) || len(files) == 0 {
		return ErrInvalidPath
	}
	names := slices.Sorted(maps.Keys(files))
	for _, filename := range names {
		if !validPath(filename) || filename != path.Base(filename) {
			return ErrInvalidPath
		}
		if len(files[filename]) > MaxFileBytes {
			return ErrTooLarge
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	dir, err := w.openDirectory(path.Dir(name))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	dirFD := int(dir.Fd())

	var random [16]byte
	_, _ = rand.Read(random[:]) // Go 1.26 guarantees success or terminates the process.
	staging := ".awis-publish-" + hex.EncodeToString(random[:])
	if err := unix.Mkdirat(dirFD, staging, 0o700); err != nil {
		return err
	}
	stageFD, err := unix.Openat(dirFD, staging, directoryFlags, 0)
	if err != nil {
		_ = unix.Unlinkat(dirFD, staging, unix.AT_REMOVEDIR)
		return err
	}
	defer func() { _ = unix.Close(stageFD) }()
	published := false
	defer func() {
		if !published {
			for _, filename := range names {
				_ = unix.Unlinkat(stageFD, filename, 0)
			}
			_ = unix.Unlinkat(dirFD, staging, unix.AT_REMOVEDIR)
		}
	}()
	for _, filename := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeFile(stageFD, filename, files[filename]); err != nil {
			return err
		}
	}
	if err := unix.Fsync(stageFD); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := renameNoReplace(dirFD, staging, path.Base(name)); err != nil {
		if errors.Is(err, unix.EEXIST) || errors.Is(err, unix.ENOTEMPTY) {
			return ErrExists
		}
		return err
	}
	published = true
	return nil
}

func writeFile(dirFD int, name string, data []byte) error {
	fd, err := unix.Openat(dirFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// Names reads at most limit directory entries. Callers can ask for one more
// than the expected count to reject extras without enumerating a large tree.
func (w *Workspace) Names(name string, limit int) ([]string, error) {
	if !validPath(name) || limit < 1 {
		return nil, ErrInvalidPath
	}
	dir, err := w.openDirectory(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	names, err := dir.Readdirnames(limit)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	slices.Sort(names)
	return names, err
}
