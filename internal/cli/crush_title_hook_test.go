package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/integrations"
)

func TestCrushHookPayload(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "project with spaces")
	for _, tc := range []struct {
		name  string
		input map[string]any
	}{
		{"TurnEnd via hook_event_name", map[string]any{"session_id": "ses-1", "cwd": cwd, "hook_event_name": "TurnEnd"}},
		{"SessionEnd via event", map[string]any{"session_id": "ses-1", "cwd": cwd, "event": "SessionEnd"}},
		{"minimal payload", map[string]any{"session_id": "ses-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := readCrushHookPayload(strings.NewReader(string(data)))
			if err != nil || got.SessionID != "ses-1" {
				t.Fatalf("payload = %+v, err = %v", got, err)
			}
		})
	}

	for _, bad := range []string{
		`{"sessionId":"wrong key"}`,
		`{"session_id":"   "}`,
		`{"session_id":null}`,
		`{"session_id":123}`,
		`{"session_id":"s1","hook_event_name":"SessionStart"}`,
		`{`,
		strings.Repeat(" ", 1<<20+1),
	} {
		if _, err := readCrushHookPayload(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted invalid input: %q", bad[:min(len(bad), 60)])
		}
	}
}

func TestCrushRenameWorkerArguments(t *testing.T) {
	want := []string{"--from", "crush", "--auto", "--if-stale", "--replace-native", "--allow-current", "--refresh", "--", "ses-1"}
	if got := crushTitleRenameArgs("ses-1", false); !slices.Equal(got, want) {
		t.Fatalf("rename arguments = %q, want %q", got, want)
	}

	wantDry := []string{"--from", "crush", "--auto", "--if-stale", "--replace-native", "--allow-current", "--refresh", "--dry-run", "--", "ses-1"}
	if got := crushTitleRenameArgs("ses-1", true); !slices.Equal(got, wantDry) {
		t.Fatalf("dry-run rename arguments = %q, want %q", got, wantDry)
	}
}

func TestQueueCrushTitleSkipsInvalidAndNonEndEvents(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "hook.log")
	t.Setenv("ANOTHER_TITLE_HOOK_LOG", logPath)

	if err := queueCrushTitle(strings.NewReader(`{"session_id":"s1","event":"SessionStart"}`), false); err != nil {
		t.Fatalf("non-end event returned error: %v", err)
	}
	if err := queueCrushTitle(strings.NewReader(`not json`), false); err != nil {
		t.Fatalf("invalid payload returned error: %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "skip:") != 2 {
		t.Fatalf("unexpected log contents:\n%s", data)
	}
}

func TestTitlePolicyCommandRegistersCrush(t *testing.T) {
	cmd, _, err := (&App{}).Root().Find([]string{"title-policy", "crush"})
	if err != nil || cmd == nil || cmd.Name() != "crush" {
		t.Fatalf("Find(title-policy crush) = %v, %v", cmd, err)
	}
}

func TestCrushTitleIntegrationUsesLiveConfig(t *testing.T) {
	app := newTestApp(t, newFake(t, "crush"))
	dir := filepath.Join(t.TempDir(), "crush-cfg")
	t.Setenv(integrations.CrushConfigDirEnv, dir)
	id := integrations.Crush

	wantContains(t, mustRun(t, app, "integrations", "status", "crush"), id, "not installed")
	wantContains(t, mustRun(t, app, "integrations", "install", "crush"), id, "installed")
	wantContains(t, mustRun(t, app, "providers", "doctor"), "title adapter: installed")

	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.CrushTitlePolicy {
		t.Fatalf("consent = %+v, %v", settings.Integrations, err)
	}
	wantContains(t, mustRun(t, app, "integrations", "remove", "crush"), "Removed")
	wantContains(t, mustRun(t, app, "integrations", "status", "crush"), id, "not installed")
	settings, err = config.LoadSettings()
	if err != nil || settings.Integrations.CrushTitlePolicy {
		t.Fatalf("consent after remove = %+v, %v", settings.Integrations, err)
	}
}
