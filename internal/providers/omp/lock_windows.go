//go:build windows

package omp

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	lockfileFailImmediately = 0x00000001
	lockfileExclusiveLock   = 0x00000002
	errSharingViolation     = syscall.Errno(32)
	errLockViolation        = syscall.Errno(33)
)

// isSessionLocked probes OMP's sidecar OS lock file non-blockingly without
// creating or deleting it.
func isSessionLocked(jsonlPath string) bool {
	lockPath := sessionLockPath(jsonlPath)
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0)
	if err != nil {
		return errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation)
	}
	defer func() { _ = f.Close() }()

	var ol syscall.Overlapped
	r1, _, callErr := procLockFileEx.Call(
		uintptr(f.Fd()),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	if r1 == 0 {
		return errors.Is(callErr, errLockViolation) || errors.Is(callErr, errSharingViolation)
	}
	_, _, _ = procUnlockFileEx.Call(
		uintptr(f.Fd()),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	return false
}
