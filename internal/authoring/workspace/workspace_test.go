//go:build linux || darwin

package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func openTestWorkspace(t *testing.T) (*Workspace, string) {
	t.Helper()
	root := t.TempDir()
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w, root
}

func TestReadOnlyBoundedWorkspaceRegularFiles(t *testing.T) {
	w, root := openTestWorkspace(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	mustWorkspaceWrite(t, secret, "private")
	mustWorkspaceWrite(t, filepath.Join(root, "valid"), "approved fixture")
	mustWorkspaceWrite(t, filepath.Join(root, "large"), strings.Repeat("x", MaxFileBytes+1))
	for target, link := range map[string]string{secret: "file-link", outside: "directory-link", "valid": "internal-link"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(secret, filepath.Join(root, "hard-link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "named-pipe"), 0o600); err != nil {
		t.Fatal(err)
	}

	if data, err := w.Read("valid"); err != nil || string(data) != "approved fixture" {
		t.Fatalf("Read(valid) = %q, %v", data, err)
	}
	for _, name := range []string{secret, "../secret", "dir/../valid", "./valid", "file-link", "directory-link/secret", "internal-link", "hard-link", "named-pipe"} {
		if data, err := w.Read(name); data != nil || !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Read(%q) returned bytes=%d and error=%v", name, len(data), err)
		}
	}
	if _, err := w.Read("large"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Read(large) = %v", err)
	}
}

func TestPublishPreservesExistingPathsAndCleansUpFailures(t *testing.T) {
	w, root := openTestWorkspace(t)
	ctx := t.Context()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"intent.yaml": []byte("approved bytes"), "workflow.yaml": []byte("workflow bytes")}
	for _, name := range []string{"empty", "escape"} {
		if err := w.Publish(ctx, name, files); !errors.Is(err, ErrExists) {
			t.Fatalf("Publish(%q) = %v, want already exists", name, err)
		}
	}
	for _, name := range []string{"escape/bundle", "../bundle"} {
		if err := w.Publish(ctx, name, files); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Publish(%q) = %v, want invalid path", name, err)
		}
	}
	if err := w.Publish(ctx, "missing/bundle", files); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Publish(missing/bundle) = %v, want not exist", err)
	}
	if err := w.Publish(ctx, "failed", map[string][]byte{"valid": []byte("partial"), strings.Repeat("z", 256): []byte("cannot write")}); !errors.Is(err, unix.ENAMETOOLONG) {
		t.Fatalf("Publish(failed) = %v, want name too long", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := w.Publish(cancelled, "cancelled", files); !errors.Is(err, context.Canceled) {
		t.Fatalf("Publish(cancelled) = %v", err)
	}
	assertWorkspaceNames(t, outside, "")
	assertWorkspaceNames(t, filepath.Join(root, "empty"), "")
	assertWorkspaceNames(t, root, "empty escape")
}

func TestPublishConcurrentNoOverwrite(t *testing.T) {
	w, root := openTestWorkspace(t)
	ready := make(chan struct{})
	type result struct {
		value string
		err   error
	}
	done := make(chan result, 2)
	ctx := t.Context()
	for _, value := range []string{"first", "second"} {
		go func() {
			<-ready
			files := map[string][]byte{"intent.yaml": []byte(value), "workflow.yaml": []byte(value)}
			done <- result{value: value, err: w.Publish(ctx, "bundle", files)}
		}()
	}
	close(ready)
	first, second := <-done, <-done
	if second.err == nil {
		first, second = second, first
	}
	if first.err != nil || !errors.Is(second.err, ErrExists) {
		t.Fatalf("concurrent publication errors = %v, %v", first.err, second.err)
	}
	for _, name := range []string{"bundle/intent.yaml", "bundle/workflow.yaml"} {
		if got, err := w.Read(name); err != nil || string(got) != first.value {
			t.Errorf("published %q = %q, %v, want %q", name, got, err, first.value)
		}
	}
	assertWorkspaceNames(t, root, "bundle")
}

func mustWorkspaceWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertWorkspaceNames(t *testing.T, path, want string) {
	t.Helper()
	files, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name())
	}
	if got := strings.Join(names, " "); got != want {
		t.Errorf("directory entries = %q, want %q", got, want)
	}
}
