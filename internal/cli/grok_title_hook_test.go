package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	grokStop   = `{"hookEventName":"stop","sessionId":"s1","reason":"end_turn","stopHookActive":false,"transcriptPath":"t.jsonl","hook_event_name":"Stop","session_id":"s1","transcript_path":"t.jsonl","stop_hook_active":false}`
	claudeStop = `{"session_id":"s1","transcript_path":"t.jsonl","hook_event_name":"SessionEnd","reason":"other"}`
)

// launchedWorkers records what a hook would have started instead of starting it.
func launchedWorkers(t *testing.T) *[][]string {
	t.Helper()
	t.Setenv("ANOTHER_TITLE_HOOK_LOG", filepath.Join(t.TempDir(), "hook.log"))
	var got [][]string
	original := startHookWorker
	startHookWorker = func(cmd *exec.Cmd) error {
		got = append(got, cmd.Args[1:])
		return nil
	}
	t.Cleanup(func() { startHookWorker = original })
	return &got
}

func TestQueueGrokTitleRunsOncePerCompletedTurn(t *testing.T) {
	got := launchedWorkers(t)
	if err := queueGrokTitle(strings.NewReader(grokStop), false); err != nil {
		t.Fatal(err)
	}
	want := []string{"title-policy", "grok", "--worker", "--", "s1", "t.jsonl"}
	if len(*got) != 1 || !slices.Equal((*got)[0], want) {
		t.Fatalf("launched = %q, want one %q", *got, want)
	}
}

func TestQueueGrokTitleSkips(t *testing.T) {
	got := launchedWorkers(t)
	for name, payload := range map[string]string{
		"session end":    strings.Replace(grokStop, "end_turn", "shutdown", 1),
		"channel closed": strings.Replace(grokStop, "end_turn", "channel_closed", 1),
		"subagent":       strings.Replace(grokStop, `"reason"`, `"subagentType":"explore","reason"`, 1),
		"continuation":   strings.Replace(grokStop, `"stop_hook_active":false`, `"stop_hook_active":true`, 1),
		"another event":  strings.Replace(grokStop, `"hookEventName":"stop"`, `"hookEventName":"session_end"`, 1),
		"claude payload": claudeStop,
		"no id":          `{"hookEventName":"stop"}`,
		"not json":       `{`,
		"too large":      strings.Repeat(" ", 1<<20+1),
	} {
		// A hook that fails or talks back would be read by Grok, so every
		// refusal is silent.
		if err := queueGrokTitle(strings.NewReader(payload), false); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(*got) != 0 {
			t.Fatalf("%s launched %q", name, *got)
		}
	}
}

// Grok runs the hooks in ~/.claude/settings.json too, so another's Claude Code
// hook sees Grok's payload beside another's Grok hook.
func TestClaudeHookIgnoresGrokPayload(t *testing.T) {
	got := launchedWorkers(t)
	if err := queueClaudeTitle(strings.NewReader(grokStop), false); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 0 {
		t.Fatalf("Grok payload launched %q", *got)
	}
	if err := queueClaudeTitle(strings.NewReader(claudeStop), false); err != nil {
		t.Fatal(err)
	}
	want := []string{"title-policy", "claude-code", "--worker", "--", "s1", "t.jsonl"}
	if len(*got) != 1 || !slices.Equal((*got)[0], want) {
		t.Fatalf("Claude payload launched %q, want one %q", *got, want)
	}
}

func TestGrokRenameWorkerArguments(t *testing.T) {
	home := filepath.Join(t.TempDir(), "grok home")
	t.Setenv("GROK_HOME", home)
	id := "0199aaaa-0000-7000-8000-000000000001"
	dir := filepath.Join(home, "agent-host", "sessions", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"schemaVersion":1,"sessionId":"` + id + `","title":"Grok's title"}`
	for name, content := range map[string]string{"meta.json": meta, "store.db": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := func(replace bool) []string {
		want := []string{"--from", "grok", "--auto", "--if-stale", "--allow-current", "--refresh"}
		if replace {
			want = append(want, "--replace-native")
		}
		return append(want, "--dry-run", "--", id)
	}
	if got := grokTitleRenameArgs(id, true); !slices.Equal(got, args(true)) {
		t.Fatalf("automatic title: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-manual-title"), []byte("Mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := grokTitleRenameArgs(id, true); !slices.Equal(got, args(false)) {
		t.Fatalf("manual title: %q", got)
	}
	if got := grokTitleRenameArgs("missing", true); slices.Contains(got, "--replace-native") {
		t.Fatalf("unknown session: %q", got)
	}
}

func TestTitlePolicyCommandRegistersGrok(t *testing.T) {
	cmd, _, err := (&App{}).Root().Find([]string{"title-policy", "grok"})
	if err != nil || cmd == nil || cmd.Name() != "grok" {
		t.Fatalf("Find(title-policy grok) = %v, %v", cmd, err)
	}
}
