//go:build windows

package pool

import (
	"encoding/binary"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func lockFile(f *os.File) error {
	h := windows.Handle(f.Fd())
	ol := new(windows.Overlapped)
	return windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, ol)
}

func unlockFile(f *os.File) error {
	h := windows.Handle(f.Fd())
	ol := new(windows.Overlapped)
	return windows.UnlockFileEx(h, 0, 1, 0, ol)
}

// Windows does not unlink open files. Lock a byte per request in one
// persistent file. An offset collision only causes a conservative refusal.
func tryRequestLock(poolDir string, digest [32]byte) (func(), error) {
	f, err := os.OpenFile(filepath.Join(poolDir, "treehouse-requests.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	ol := &windows.Overlapped{Offset: binary.LittleEndian.Uint32(digest[:4]), OffsetHigh: binary.LittleEndian.Uint32(digest[4:8]) & 0x7fffffff}
	h := windows.Handle(f.Fd())
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		windows.UnlockFileEx(h, 0, 1, 0, ol)
		f.Close()
	}, nil
}
