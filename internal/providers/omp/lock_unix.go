//go:build !windows

package omp

import (
	"errors"
	"os"
	"syscall"
)

// isSessionLocked probes OMP's sidecar OS lock file non-blockingly without
// creating or deleting it.
func isSessionLocked(jsonlPath string) bool {
	lockPath := sessionLockPath(jsonlPath)
	f, err := os.Open(lockPath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}
