//go:build windows

package omp_test

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	testKernel32         = syscall.NewLazyDLL("kernel32.dll")
	testProcLockFileEx   = testKernel32.NewProc("LockFileEx")
	testProcUnlockFileEx = testKernel32.NewProc("UnlockFileEx")
)

func holdTestLock(lockPath string) (func(), error) {
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	var ol syscall.Overlapped
	const (
		lockfileFailImmediately = 0x00000001
		lockfileExclusiveLock   = 0x00000002
	)
	r1, _, callErr := testProcLockFileEx.Call(
		uintptr(f.Fd()),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	if r1 == 0 {
		_ = f.Close()
		return nil, fmt.Errorf("LockFileEx: %w", callErr)
	}
	return func() {
		_, _, _ = testProcUnlockFileEx.Call(
			uintptr(f.Fd()),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&ol)),
		)
		_ = f.Close()
	}, nil
}
