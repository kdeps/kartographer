package store

import (
	"os"
	"path/filepath"
)

// Lock waits until no other process or goroutine holds the lock of file, then
// holds it until unlock is called. Hold it around a read, a change and a write
// of a file that more than one process can change. The lock is a file beside it,
// since WriteJSON replaces file itself.
func Lock(file string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:mnd // directory permissions
		return nil, err
	}
	f, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
