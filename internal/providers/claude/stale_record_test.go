package claude_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/claude"
)

func recorded(t *testing.T, pid int, body string) provider.SessionRef {
	t.Helper()
	root, path := transcript(t, userRow("s-a"))
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "sessions")
	if err := os.MkdirAll(records, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(records, fmt.Sprintf("%d.json", pid)), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.SessionRef{ID: "s-a", StoragePath: path}
}

func TestDeleteIgnoresAnUnreadableRecordOfADeadProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process liveness is unknown on Windows, which refuses")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	ref := recorded(t, cmd.Process.Pid, "{half")
	if err := claude.New().DeleteSession(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteTellsAReusedPidFromTheRecordedProcess(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("process start times are compared on macOS only")
	}
	record := func(start string) string {
		return fmt.Sprintf(`{"pid":%d,"sessionId":"s-a","procStart":%q}`, os.Getpid(), start)
	}
	ps := exec.Command("ps", "-o", "lstart=", "-p", fmt.Sprint(os.Getpid()))
	ps.Env = []string{"TZ=UTC", "LC_ALL=C"}
	start, err := ps.Output()
	if err != nil {
		t.Skipf("ps: %v", err)
	}
	ref := recorded(t, os.Getpid(), record(string(start)))
	if err := claude.New().DeleteSession(context.Background(), ref); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("the recording process = %v, want a refusal", err)
	}
	ref = recorded(t, os.Getpid(), record("Mon Jan 2 15:04:05 2006"))
	if err := claude.New().DeleteSession(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
}
