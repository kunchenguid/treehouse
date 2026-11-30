//go:build !windows

package pool

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A slot placed directly in a shared sticky directory owned by another user,
// such as /tmp, is removable: unlinking needs only write and search access on
// the parent plus ownership of the slot itself.
func TestInspectRemovalTreeAllowsSharedStickyParentOwnedByAnotherUser(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	shared, err := filepath.EvalSymlinks("/tmp")
	if err != nil {
		t.Skip("no /tmp")
	}
	info, err := os.Stat(shared)
	if err != nil {
		t.Skip("cannot stat /tmp")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) == os.Geteuid() || info.Mode()&fs.ModeSticky == 0 || info.Mode().Perm()&0o003 != 0o003 {
		t.Skip("/tmp is not a world-writable sticky directory owned by another user")
	}
	worktree, err := os.MkdirTemp(shared, "treehouse-removal-")
	if err != nil {
		t.Skip("cannot create a directory in /tmp")
	}
	t.Cleanup(func() { _ = os.RemoveAll(worktree) })

	if _, err := inspectRemovalTree(worktree, worktree); err != nil {
		t.Fatalf("a slot in %s must not be blocked, got %v", shared, err)
	}
}
