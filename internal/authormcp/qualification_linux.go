package authormcp

import (
	"context"
	"encoding/binary"
	"errors"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func lockQualification(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func configureQualificationProcess(cmd *exec.Cmd) {
	// Also terminate the compiled test if the stdio server is killed abruptly.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

const (
	bubblewrap = "/usr/bin/bwrap"
	prlimit    = "/usr/bin/prlimit"
)

func (q *Qualification) generatedConfigured() bool {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return false
	}
	for _, path := range []string{bubblewrap, prlimit, filepath.Join(q.bin, "go-root"),
		filepath.Join(q.bin, "source", "vendor", "modules.txt"), q.buildCache()} {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}

func (q *Qualification) buildCache() string {
	return filepath.Join(q.bin, "..", "..", "qualification-build-cache")
}

func sandbox(ctx context.Context, cpu, addressSpace, maxFile, scratch string, args ...string) *exec.Cmd {
	base := []string{
		"--cpu=" + cpu, "--as=" + addressSpace, "--fsize=" + maxFile, "--nofile=128", "--core=0", "--",
		bubblewrap, "--unshare-user", "--unshare-pid", "--unshare-net", "--unshare-ipc", "--unshare-uts",
		"--unshare-cgroup", "--disable-userns", "--die-with-parent", "--new-session", "--cap-drop", "ALL",
		"--clearenv", "--setenv", "LANG", "C", "--setenv", "GOMAXPROCS", "2",
		"--setenv", "HOME", "/work", "--setenv", "TMPDIR", "/work",
		"--dev", "/dev", "--size", scratch, "--tmpfs", "/work",
	}
	cmd := exec.CommandContext(ctx, prlimit, append(base, args...)...)
	cmd.Env = []string{"LANG=C"}
	cmd.WaitDelay = 2 * time.Second
	configureQualificationProcess(cmd)
	return cmd
}

func (q *Qualification) compileGenerated(ctx context.Context, build string, r *qualificationResult) error {
	root, err := os.ReadFile(filepath.Join(q.bin, "go-root"))
	if err != nil {
		return err
	}
	source := filepath.Join(q.bin, "source")
	cmd := sandbox(ctx, "75", "4294967296", "67108864", "536870912",
		"--proc", "/proc",
		"--ro-bind", strings.TrimSpace(string(root)), "/go",
		"--ro-bind", source, "/src",
		"--bind", build, "/src/qualification-job",
		"--bind", q.buildCache(), "/cache",
		"--setenv", "GOROOT", "/go", "--setenv", "GOCACHE", "/cache",
		"--setenv", "GOENV", "off", "--setenv", "GOTOOLCHAIN", "local",
		"--setenv", "GOWORK", "off", "--setenv", "GOPROXY", "off", "--setenv", "GOSUMDB", "off",
		"--setenv", "CGO_ENABLED", "0", "--chdir", "/src/qualification-job", "--remount-ro", "/",
		"/go/bin/go", "test", "-c", "-trimpath", "-buildvcs=false", "-mod=vendor", "-p=2", "-o", "suite.test", ".")
	output := &boundedOutput{}
	cmd.Stdout, cmd.Stderr = output, output
	err = cmd.Run()
	if err != nil {
		captureStage(r, "compile: ", output)
	}
	return err
}

func (q *Qualification) executeGenerated(ctx context.Context, binary, input string, r *qualificationResult) (string, error) {
	cmd := sandbox(ctx, "35", "2147483648", "12582912", "50331648",
		"--chdir", "/work",
		"--ro-bind", binary, "/suite.test", "--remount-ro", "/", "--seccomp", "3",
		"/suite.test", "-test.v", "-test.run=^Test(GeneratedDefinitionCompiles|QualificationSuite)$", "-test.timeout=72s")
	filter, err := executionFilter()
	if err != nil {
		return "", err
	}
	defer filter.Close()
	cmd.ExtraFiles = []*os.File{filter}
	cmd.Stdin = strings.NewReader(input)
	out, stderr := &boundedOutput{maxBytes: suiteOutputLimit}, &boundedOutput{}
	cmd.Stdout, cmd.Stderr = out, stderr
	started := time.Now()
	err = cmd.Run()
	r.Execution = &processMetrics{WallMS: time.Since(started).Milliseconds()}

	if err != nil {
		for _, line := range strings.Split(string(out.data), "\n") {
			if !strings.HasPrefix(line, "AWIS_SUITE_RESULT ") && len(line) <= outputLimit {
				_, _ = stderr.Write([]byte(line + "\n"))
			}
		}
		captureStage(r, "execute: ", stderr)
	}
	r.Truncated = r.Truncated || out.truncated
	return string(out.data), err
}

// The test runner needs threads for Go but needs neither sockets nor child
// processes. Reject clone3 with ENOSYS for the conventional clone fallback.
func executionFilter() (*os.File, error) {
	arch := uint32(unix.AUDIT_ARCH_AARCH64)
	if runtime.GOARCH == "amd64" {
		arch = unix.AUDIT_ARCH_X86_64
	}
	const (
		load  = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		equal = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		bits  = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
		ret   = unix.BPF_RET | unix.BPF_K
		deny  = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
	)
	f := []unix.SockFilter{
		{Code: load, K: 4}, {Code: equal, Jt: 1, K: arch}, {Code: ret, K: unix.SECCOMP_RET_KILL_PROCESS},
		{Code: load, K: 0},
		{Code: bits, Jf: 1, K: 0x40000000}, {Code: ret, K: deny}, // x32 syscall ABI
		{Code: equal, Jf: 1, K: unix.SYS_CLONE3}, {Code: ret, K: unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)},
		{Code: equal, Jf: 4, K: unix.SYS_CLONE},
		{Code: load, K: 16}, // first argument: clone flags
		{Code: bits, Jt: 1, K: unix.CLONE_THREAD}, {Code: ret, K: deny},
		{Code: ret, K: unix.SECCOMP_RET_ALLOW},
	}
	blocked := []uint32{unix.SYS_SOCKET, unix.SYS_SOCKETPAIR, unix.SYS_UNSHARE, unix.SYS_SETNS, unix.SYS_IO_URING_SETUP}
	if runtime.GOARCH == "amd64" {
		blocked = append(blocked, 57, 58)
	} // fork, vfork
	for _, number := range blocked {
		f = append(f, unix.SockFilter{Code: equal, Jf: 1, K: number}, unix.SockFilter{Code: ret, K: deny})
	}
	f = append(f, unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_ALLOW})
	in, out, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	err = binary.Write(out, binary.NativeEndian, f)
	closeErr := out.Close()
	if err := errors.Join(err, closeErr); err != nil {
		in.Close()
		return nil, err
	}
	return in, nil
}
