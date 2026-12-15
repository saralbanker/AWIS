//go:build linux || darwin

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func openMCPStdio() (in, out *os.File, restore func(), err error) {
	in, restoreIn, err := duplicateMCPStream(os.Stdin)
	if err != nil {
		return nil, nil, nil, err
	}
	out, restoreOut, err := duplicateMCPStream(os.Stdout)
	if err != nil {
		_ = in.Close()
		restoreIn()
		return nil, nil, nil, err
	}
	return in, out, func() {
		restoreOut()
		restoreIn()
	}, nil
}

// A blocking inherited file descriptor cannot interrupt a pending pipe read
// or write on close. Use pollable duplicates and restore file status flags
// for callers that share the open file descriptions.
func duplicateMCPStream(original *os.File) (*os.File, func(), error) {
	fd := original.Fd()
	flags, err := unix.FcntlInt(fd, unix.F_GETFL, 0)
	if err != nil {
		return nil, nil, err
	}
	dup, err := unix.FcntlInt(fd, unix.F_DUPFD_CLOEXEC, 3)
	if err != nil {
		return nil, nil, err
	}
	if err := unix.SetNonblock(dup, true); err != nil {
		_ = unix.Close(dup)
		return nil, nil, err
	}
	restore := func() { _, _ = unix.FcntlInt(fd, unix.F_SETFL, flags) }
	return os.NewFile(uintptr(dup), original.Name()), restore, nil
}
