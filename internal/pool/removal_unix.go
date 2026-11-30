//go:build !windows

package pool

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// removalDirectoryBlocked reports why the current user could not empty dir, or
// "" when it can. Unlinking an entry needs write and search permission on its
// parent directory, so a directory sealed read-only (a build tool's evidence
// output, say) stops removal even though its files are owner-writable. The
// superuser bypasses both checks.
func removalDirectoryBlocked(info os.FileInfo) string {
	euid := os.Geteuid()
	if euid == 0 {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "cannot inspect directory owner"
	}
	if int(stat.Uid) != euid {
		return "directory owned by another user"
	}
	if info.Mode().Perm()&0o200 == 0 {
		return "read-only directory"
	}
	if info.Mode().Perm()&0o100 == 0 {
		return "directory without search permission"
	}
	return ""
}

// removalParentAccess reports whether the current user may unlink entries from
// dir, judged by effective access (owner, group, other bits and ACLs alike)
// rather than ownership. The superuser is granted it by the kernel.
func removalParentAccess(dir string) error {
	return unix.Faccessat(unix.AT_FDCWD, dir, unix.W_OK|unix.X_OK, unix.AT_EACCESS)
}
