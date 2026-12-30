//go:build !windows

package pool

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}

func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

func tryRequestLock(poolDir string, digest [32]byte) (func(), error) {
	path := filepath.Join(poolDir, fmt.Sprintf(".request-%x.lock", digest))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	// A finishing caller may have unlinked the name between open and lock.
	info, err := f.Stat()
	current, statErr := os.Lstat(path)
	if err != nil || statErr != nil || !info.Mode().IsRegular() || !os.SameFile(info, current) {
		f.Close()
		return nil, fmt.Errorf("cannot verify request lock")
	}
	return func() {
		// Unlink while still locked. After a crash the same file can be locked again.
		os.Remove(path)
		f.Close()
	}, nil
}
