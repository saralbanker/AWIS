package authormcp

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Opt in on a Linux host with rootless bubblewrap. Use CGO_ENABLED=0 so the
// probe can run with the same empty root as the production workflow runner.
func TestQualificationSandbox(t *testing.T) {
	if os.Getenv("AWIS_VERIFY_SANDBOX") != "1" {
		t.Skip("set AWIS_VERIFY_SANDBOX=1 and CGO_ENABLED=0")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "host-marker")
	if err := os.WriteFile(marker, []byte("host only"), 0600); err != nil {
		t.Fatal(err)
	}

	run := func(ctx context.Context, test, cpu string) ([]byte, error) {
		cmd := sandbox(ctx, cpu, "2147483648", "12582912", "50331648",
			"--ro-bind", binary, "/suite.test", "--chdir", "/work", "--remount-ro", "/",
			"--setenv", "AWIS_SANDBOX_PROBE", marker, "--seccomp", "3",
			"/suite.test", "-test.v", "-test.run=^"+test+"$")
		filter, err := executionFilter()
		if err != nil {
			return nil, err
		}
		defer filter.Close()
		cmd.ExtraFiles = []*os.File{filter}
		return cmd.CombinedOutput()
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	t.Run("filesystem_network_process_and_resources", func(t *testing.T) {
		out, err := run(ctx, "TestSandboxDenials", "35")
		if err != nil || !strings.Contains(string(out), "--- PASS: TestSandboxDenials") {
			t.Fatalf("sandbox probe: %v\n%s", err, out)
		}
	})
	t.Run("cpu", func(t *testing.T) {
		started := time.Now()
		out, err := run(ctx, "TestSandboxCPUProbe", "1")
		if err == nil || ctx.Err() != nil || time.Since(started) > 5*time.Second ||
			!strings.Contains(string(out), "=== RUN   TestSandboxCPUProbe") {
			t.Fatalf("CPU limit did not stop the running probe: %v\n%s", err, out)
		}
	})
	t.Run("wall", func(t *testing.T) {
		deadline, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		out, err := run(deadline, "TestSandboxWallProbe", "35")
		if err == nil || !errors.Is(deadline.Err(), context.DeadlineExceeded) ||
			!strings.Contains(string(out), "=== RUN   TestSandboxWallProbe") {
			t.Fatalf("wall deadline did not stop the running probe: %v\n%s", err, out)
		}
	})
}

func TestSandboxDenials(t *testing.T) {
	marker := os.Getenv("AWIS_SANDBOX_PROBE")
	if marker == "" {
		t.Skip("runs inside the qualification sandbox")
	}
	if _, err := os.ReadFile(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("host read: %v", err)
	}
	if err := os.WriteFile("/outside-work", []byte("probe"), 0600); !errors.Is(err, unix.EROFS) {
		t.Fatalf("root write: %v", err)
	}
	for _, domain := range []int{unix.AF_INET, unix.AF_UNIX} {
		fd, err := unix.Socket(domain, unix.SOCK_STREAM, 0)
		if err == nil {
			_ = unix.Close(fd)
		}
		if !errors.Is(err, unix.EPERM) {
			t.Fatalf("socket %d: %v", domain, err)
		}
	}
	if err := unix.Unshare(unix.CLONE_NEWUSER); !errors.Is(err, unix.EPERM) {
		t.Fatalf("nested namespace: %v", err)
	}
	if err := exec.Command("/suite.test", "-test.run=^$").Run(); !errors.Is(err, unix.EPERM) {
		t.Fatalf("child process: %v", err)
	}
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &limit); err != nil || limit.Max != 128 {
		t.Fatalf("file descriptor limit: %v %v", limit, err)
	}
	if _, err := unix.Mmap(-1, 0, 3<<30, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON); !errors.Is(err, unix.ENOMEM) {
		t.Fatalf("oversize mapping: %v", err)
	}
	signal.Ignore(unix.SIGXFSZ)
	f, err := os.Create("oversize")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(13 << 20); !errors.Is(err, unix.EFBIG) {
		t.Fatalf("oversize file: %v", err)
	}
}

func TestSandboxCPUProbe(t *testing.T) {
	if os.Getenv("AWIS_SANDBOX_PROBE") == "" {
		t.Skip("runs inside the qualification sandbox")
	}
	for {
	}
}

func TestSandboxWallProbe(t *testing.T) {
	if os.Getenv("AWIS_SANDBOX_PROBE") == "" {
		t.Skip("runs inside the qualification sandbox")
	}
	time.Sleep(20 * time.Second)
}
