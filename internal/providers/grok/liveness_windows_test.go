package grok

import (
	"os"
	"os/exec"
	"testing"

	"github.com/nxxxsooo/another/internal/util"
)

func TestWindowsProcessLiveness(t *testing.T) {
	if got := processLiveness(os.Getpid()); got != util.ProcessRunning {
		t.Fatalf("own process = %v", got)
	}
	cmd := exec.Command("cmd", "/c", "exit 0")
	must(t, cmd.Run())
	if got := processLiveness(cmd.Process.Pid); got != util.ProcessGone {
		t.Fatalf("exited process = %v", got)
	}
}
