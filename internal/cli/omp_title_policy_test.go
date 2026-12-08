package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/integrations"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/omp"
	"github.com/nxxxsooo/another/internal/titlemark"
	"github.com/nxxxsooo/another/internal/titler"
)

func writeOMPSessionFixture(t *testing.T, agentDir, id, project, slotTitle, slotSource string, ts time.Time, userMsgs ...string) string {
	t.Helper()
	dir := filepath.Join(agentDir, "sessions", "fixture")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "2026-04-08T10-00-00-000Z_"+id+".jsonl")
	slot, err := json.Marshal(map[string]any{
		"type":      "title",
		"v":         1,
		"title":     slotTitle,
		"source":    slotSource,
		"updatedAt": ts.UTC().Format("2006-04-08T10:00:00.000Z"),
		"pad":       "",
	})
	if err != nil {
		t.Fatal(err)
	}
	header, err := json.Marshal(map[string]any{
		"type":      "session",
		"version":   3,
		"id":        id,
		"timestamp": ts.UTC().Format(time.RFC3339Nano),
		"cwd":       project,
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{string(slot), string(header)}
	var parent any
	for i, msg := range userMsgs {
		msgID := string(rune('a' + i))
		row, err := json.Marshal(map[string]any{
			"type":      "message",
			"id":        msgID,
			"parentId":  parent,
			"timestamp": ts.Add(time.Duration(i+1) * time.Minute).UTC().Format(time.RFC3339Nano),
			"message": map[string]any{
				"role":    "user",
				"content": []map[string]any{{"type": "text", "text": msg}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(row))
		parent = msgID
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOMPTitlePolicySuggestAndMarkLifecycle(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv(omp.ProfileEnv, "")
	t.Setenv(omp.LegacyProfileEnv, "")
	t.Setenv(omp.AgentDirEnv, agentDir)

	app := newTestApp(t, omp.NewAt(agentDir))
	if err := config.SaveSettings(config.Settings{
		EnabledProviders: []string{"omp"},
		TitleModel:       &config.TitleModel{Provider: "codex", Language: "en"},
	}); err != nil {
		t.Fatal(err)
	}

	oldSuggest := suggestRetrying
	t.Cleanup(func() { suggestRetrying = oldSuggest })
	calls := 0
	var nextSuggestion string
	suggestRetrying = func(_ context.Context, _ titler.Config, _ titler.Request) (string, error) {
		calls++
		return nextSuggestion, nil
	}

	ts := time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC)
	project := filepath.Join(t.TempDir(), "proj")

	runSuggest := func(id, sessionFile string) ompSuggestResult {
		t.Helper()
		var buf bytes.Buffer
		cmd := app.Root()
		cmd.SetOut(&buf)
		args := []string{"title-policy", "omp", "--suggest", id}
		if sessionFile != "" {
			args = append(args, "--session-file", sessionFile)
		}
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("suggest %v: %v", args, err)
		}
		var got ompSuggestResult
		if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &got); err != nil {
			t.Fatalf("unmarshal %q: %v", buf.String(), err)
		}
		return got
	}

	// 1. Auto-titled OMP session ("󰐖 ...") is replaced even without a mark.
	autoID := "omp-auto-1"
	autoPath := writeOMPSessionFixture(t, agentDir, autoID, project, "󰐖 Fix lock check", "auto", ts, "fix the lock check")
	nextSuggestion = "0408｜Fix｜Lock check"
	got := runSuggest(autoID, autoPath)
	if got.Action != "rename" || got.Title != "0408｜Fix｜Lock check" || got.Turns != 1 || calls != 1 {
		t.Fatalf("auto suggest = %+v, calls=%d", got, calls)
	}

	// 2. Manual user title ("source: user") is preserved when not owned by titlemark.
	manualID := "omp-manual-1"
	manualPath := writeOMPSessionFixture(t, agentDir, manualID, project, "My custom title", "user", ts, "hello")
	got = runSuggest(manualID, manualPath)
	if got.Action != "skip" || calls != 1 {
		t.Fatalf("manual suggest = %+v, calls=%d", got, calls)
	}

	// 3. Conforming unmarked user title is adopted so future turns can refresh it.
	adoptID := "omp-adopt-1"
	adoptPath := writeOMPSessionFixture(t, agentDir, adoptID, project, "0408｜Fix｜Lock check", "user", ts, "turn 1")
	got = runSuggest(adoptID, adoptPath)
	if got.Action != "adopt" || got.Title != "0408｜Fix｜Lock check" || got.Turns != 1 || calls != 1 {
		t.Fatalf("adopt suggest = %+v, calls=%d", got, calls)
	}

	// 4. --mark saves titlemark and updates the index incrementally; fresh session skips.
	mustRun(t, app, "title-policy", "omp", "--mark", autoID, "--title", "0408｜Fix｜Lock check", "--turns", "1")
	mark := titlemark.Open().Load(omp.ProviderID, autoID)
	if mark == nil || mark.Title != "0408｜Fix｜Lock check" || mark.UserTurns != 1 {
		t.Fatalf("saved mark = %+v", mark)
	}
	// Simulate OMP having applied the user title on disk.
	autoMarkedPath := writeOMPSessionFixture(t, agentDir, autoID, project, "0408｜Fix｜Lock check", "user", ts, "fix the lock check")
	got = runSuggest(autoID, autoMarkedPath)
	if got.Action != "skip" || calls != 1 {
		t.Fatalf("fresh marked suggest = %+v, calls=%d", got, calls)
	}

	// 5. After RefreshTurns more user turns, --suggest refreshes without --session-file too.
	writeOMPSessionFixture(t, agentDir, autoID, project, "0408｜Fix｜Lock check", "user", ts,
		"fix the lock check", "turn 2", "turn 3", "turn 4")
	nextSuggestion = "0408｜Feat｜Lock probe & retry"
	got = runSuggest(autoID, "")
	if got.Action != "rename" || got.Title != "0408｜Feat｜Lock probe & retry" || got.Turns != 4 || calls != 2 {
		t.Fatalf("refresh suggest = %+v, calls=%d", got, calls)
	}

	// 6. When refresh keeps the same topic & date, it emits adopt to advance turns mark.
	nextSuggestion = ""
	got = runSuggest(autoID, autoMarkedPath)
	if got.Action != "adopt" || got.Title != "0408｜Fix｜Lock check" || got.Turns != 4 || calls != 3 {
		t.Fatalf("unchanged refresh = %+v, calls=%d", got, calls)
	}
}

func TestTitlePolicyCommandRegistersOMP(t *testing.T) {
	cmd, _, err := (&App{}).Root().Find([]string{"title-policy", "omp"})
	if err != nil || cmd == nil || cmd.Name() != "omp" {
		t.Fatalf("Find(title-policy omp) = %v, %v", cmd, err)
	}
}

func TestOMPTitleIntegrationUsesLiveConfig(t *testing.T) {
	app := newTestApp(t, omp.NewAt(t.TempDir()))
	dir := filepath.Join(t.TempDir(), "omp-agent")
	t.Setenv(integrations.OMPConfigDirEnv, dir)
	id := integrations.OMP

	wantContains(t, mustRun(t, app, "integrations", "status", "omp"), id, "not installed")
	wantContains(t, mustRun(t, app, "integrations", "install", "omp"), id, "installed")
	wantContains(t, mustRun(t, app, "providers", "doctor"), "title adapter: installed")

	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.OMPTitlePolicy {
		t.Fatalf("consent = %+v, %v", settings.Integrations, err)
	}
	wantContains(t, mustRun(t, app, "integrations", "remove", "omp"), "Removed")
	wantContains(t, mustRun(t, app, "integrations", "status", "omp"), id, "not installed")
	settings, err = config.LoadSettings()
	if err != nil || settings.Integrations.OMPTitlePolicy {
		t.Fatalf("consent after remove = %+v, %v", settings.Integrations, err)
	}
}

var _ provider.Provider = (*omp.Provider)(nil)
