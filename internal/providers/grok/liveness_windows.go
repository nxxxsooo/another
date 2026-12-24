package grok

import (
	"errors"
	"syscall"

	"github.com/nxxxsooo/another/internal/util"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
	errorInvalidParameter          = syscall.Errno(87)
)

// processLiveness answers for Windows, where util.ProcessLiveness cannot, so
// that a stale active_sessions.json entry does not block a delete for good.
// Anything short of a clear answer stays unknown.
func processLiveness(pid int) util.Liveness {
	if pid <= 0 {
		return util.ProcessGone
	}
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if errors.Is(err, errorInvalidParameter) {
		return util.ProcessGone
	}
	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return util.ProcessRunning
	}
	if err != nil {
		return util.ProcessUnknown
	}
	defer func() { _ = syscall.CloseHandle(handle) }()
	var code uint32
	if err := syscall.GetExitCodeProcess(handle, &code); err != nil {
		return util.ProcessUnknown
	}
	if code != stillActive {
		return util.ProcessGone
	}
	return util.ProcessRunning
}
