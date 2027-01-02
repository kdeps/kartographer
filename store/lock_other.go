//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package store

import "os"

// lockFile does nothing: this system has no file lock that the package knows.
func lockFile(*os.File) error { return nil }
