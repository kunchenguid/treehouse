package pool

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func skipWithoutPOSIXPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX directory permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("the superuser bypasses directory permissions")
	}
}

// sealDir writes a read-only file into dir and makes dir read-only, the shape
// build tools leave behind, and restores access when the test ends.
func sealDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("sealed\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o700)
		_ = os.Chmod(file, 0o600)
	})
}

func TestInspectRemovalTreeReportsReadOnlyDirectoryRelativeToWorktree(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	container := t.TempDir()
	worktree := filepath.Join(container, "repo")
	sealDir(t, filepath.Join(worktree, "sealed", "r1"))

	_, err := inspectRemovalTree(container, worktree)
	var blocked *removalBlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("expected removalBlockedError, got %v", err)
	}
	if want := filepath.Join("sealed", "r1"); blocked.Path != want || blocked.Reason != "read-only directory" {
		t.Fatalf("got %#v, want read-only directory at %s", blocked, want)
	}
	if got, want := err.Error(), "read-only directory: "+filepath.Join("sealed", "r1"); got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

func TestInspectRemovalTreeBlocksDirectoryWithoutSearchPermission(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	root := t.TempDir()
	dir := filepath.Join(root, "noexec")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err := inspectRemovalTree(root, root)
	var blocked *removalBlockedError
	if !errors.As(err, &blocked) || blocked.Path != "noexec" || blocked.Reason != "directory without search permission" {
		t.Fatalf("expected the unsearchable directory to block removal, got %v", err)
	}
}

func TestInspectRemovalTreeBlocksUninspectableDirectory(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	root := t.TempDir()
	dir := filepath.Join(root, "closed")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err := inspectRemovalTree(root, root)
	var blocked *removalBlockedError
	if !errors.As(err, &blocked) || blocked.Path != "closed" {
		t.Fatalf("expected an uninspectable directory to block removal, got %v", err)
	}
	// The filesystem's own refusal is kept for verbose output.
	if !errors.Is(blocked.Err, fs.ErrPermission) {
		t.Fatalf("expected the permission error to be kept, got %v", blocked.Err)
	}
	if skip := removalSkipFromError("1", root, err); skip.Detail != blocked.Err.Error() {
		t.Fatalf("skip detail = %q, want the underlying error %q", skip.Detail, blocked.Err)
	}
}

func TestInspectRemovalTreeChecksParentOfRoot(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	parent := t.TempDir()
	worktree := filepath.Join(parent, "repo")
	if err := os.Mkdir(worktree, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

	// An external worktree is removed itself, which unlinks it from parent.
	_, err := inspectRemovalTree(worktree, worktree)
	var blocked *removalBlockedError
	if !errors.As(err, &blocked) || blocked.Path != parent || blocked.Reason != "directory without write or search access" {
		t.Fatalf("expected the read-only parent to be named by absolute path, got %v", err)
	}
	if !errors.Is(blocked.Err, fs.ErrPermission) {
		t.Fatalf("expected the access refusal to be kept, got %v", blocked.Err)
	}
}

func TestInspectRemovalTreeDoesNotFollowSymlinks(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	root, outside := t.TempDir(), t.TempDir()
	sealDir(t, filepath.Join(outside, "sealed"))
	if err := os.Symlink(outside, filepath.Join(root, "dirlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "sealed"), filepath.Join(root, "sealedlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	// Read-only files are removable from owner-writable directories.
	if err := os.WriteFile(filepath.Join(root, "readonly.txt"), []byte("ok"), 0o400); err != nil {
		t.Fatal(err)
	}

	if _, err := inspectRemovalTree(root, root); err != nil {
		t.Fatalf("followed a symlink or rejected a read-only file: %v", err)
	}
}

func TestInspectRemovalTreeChecksRootDirectory(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	root := t.TempDir()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	if _, err := inspectRemovalTree(root, root); err == nil || !strings.Contains(err.Error(), "read-only directory: .") {
		t.Fatalf("expected the root directory to block removal, got %v", err)
	}
}

func TestInspectRemovalTreeNamesContainerByAbsolutePath(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	container := t.TempDir()
	worktree := filepath.Join(container, "repo")
	if err := os.Mkdir(worktree, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(container, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(container, 0o700) })

	_, err := inspectRemovalTree(container, worktree)
	var blocked *removalBlockedError
	if !errors.As(err, &blocked) || blocked.Path != container || blocked.Reason != "read-only directory" {
		t.Fatalf("expected the container to be named by absolute path, got %v", err)
	}
}

func TestInspectRemovalTreeMeasuresWritableTree(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), make([]byte, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := dirSize(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := inspectRemovalTree(root, root)
	if err != nil || got != want || got < 1000 {
		t.Fatalf("inspectRemovalTree = %d, %v; want %d", got, err, want)
	}
}

func TestInspectRemovalTreeMissingRootIsNotBlocked(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	_, err := inspectRemovalTree(root, root)
	var blocked *removalBlockedError
	if err == nil || errors.As(err, &blocked) {
		t.Fatalf("a missing root is an ordinary measuring failure, got %v", err)
	}
	if skip := removalSkipFromError("1", root, err); skip.Category != pruneSkipCannotMeasureSize {
		t.Fatalf("expected cannot-measure category, got %#v", skip)
	}
}
