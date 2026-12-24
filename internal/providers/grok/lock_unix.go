//go:build darwin || linux

package grok

import (
	"errors"
	"os"
	"syscall"
)

// lockHeld probes one of Grok's flock files without creating it, releasing at
// once if nothing held it.
func lockHeld(path string) (bool, error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Closing the descriptor releases the probe.
	defer func() { _ = file.Close() }()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	return false, err
}
