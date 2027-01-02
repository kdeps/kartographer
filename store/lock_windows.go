package store

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile waits for an exclusive lock on f. The system releases it when f
// closes, also when the process dies.
func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}
