package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/config"
)

func TestClaudeSettingsRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if got := ClaudeSettingsDir(); got != dir {
		t.Fatalf("ClaudeSettingsDir = %q, want %q", got, dir)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(os.TempDir(), "claude-sandbox"))
	if got, want := ClaudeSettingsDir(), filepath.Join(config.HomeDir(), ".claude"); got != want {
		t.Fatalf("ClaudeSettingsDir = %q, want %q", got, want)
	}
}

func TestClaudeTitleInstallMissingAndRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".claude")
	before := ClaudeTitleStatus(dir)
	if before.State != StateMissing {
		t.Fatalf("fresh status = %v", before)
	}
	installed, err := InstallClaudeTitle(before, "", "", false)
	if err != nil || installed.State != StateCurrent {
		t.Fatalf("installed = %v, %v", installed, err)
	}
	if err := RemoveClaudeTitle(installed, false); err != nil {
		t.Fatal(err)
	}
	if after := ClaudeTitleStatus(dir); after.State != StateMissing {
		t.Fatalf("after remove = %v", after)
	}
	if got := readClaudeSettings(t, before.Dir); got != "{}\n" {
		t.Fatalf("settings after remove = %s", got)
	}
}

func TestClaudeTitleMergesAndReinstallsWithoutRewritingOtherSettings(t *testing.T) {
	dir := t.TempDir()
	body := "{\r\n" +
		"  // belongs to Claude\r\n" +
		`  "env": {"TOKEN": "fixture"},` + "\r\n" +
		`  "hooks": { "SessionStart": [{"hooks":[{"type":"command","command":"herdr"}]}],` + "\r\n" +
		`    "SessionEnd": [` + "\r\n" +
		`      {"matcher":"clear","hooks":[{"type":"command","command":"keep"}]},` + "\r\n" +
		"    ],\r\n  },\r\n}\r\n"
	st := writeClaudeSettings(t, dir, body)
	installed, err := InstallClaudeTitle(st, "", "", false)
	if err != nil || installed.State != StateCurrent {
		t.Fatalf("installed = %v, %v", installed, err)
	}
	merged := readClaudeSettings(t, st.Dir)
	if !strings.Contains(merged, ClaudeCommand) || !strings.Contains(merged, `"SessionStart": [{"hooks":[{"type":"command","command":"herdr"}]}]`) {
		t.Fatalf("unexpected merge: %s", merged)
	}
	if _, err := InstallClaudeTitle(installed, "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := readClaudeSettings(t, st.Dir); got != merged {
		t.Fatalf("reinstall changed the file: %s", got)
	}
	if err := RemoveClaudeTitle(installed, false); err != nil {
		t.Fatal(err)
	}
	if got := readClaudeSettings(t, st.Dir); got != body {
		t.Fatalf("removal changed the original file: %s", got)
	}
}

func TestClaudeTitleUpgradesLegacyEntryInPlace(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "checkout with spaces", filepath.FromSlash(claudeLegacySuffix))
	body := fmt.Sprintf(`{"hooks":{"SessionEnd":[{"matcher":"other","extra":true,"hooks":[{"type":"command","command":%q,"timeout":15},{"type":"command","command":"keep","extra":7}]}]}}`, legacy)
	st := writeClaudeSettings(t, dir, body)
	if st.State != StateOutdated {
		t.Fatalf("legacy status = %v", st)
	}
	got, err := InstallClaudeTitle(st, "", "", false)
	if err != nil || got.State != StateCurrent {
		t.Fatalf("upgrade = %v, %v", got, err)
	}
	upgraded := readClaudeSettings(t, st.Dir)
	var doc struct {
		Hooks map[string][]struct {
			Matcher string
			Extra   bool
			Hooks   []struct {
				Command string
				Extra   int
			}
		}
	}
	if err := json.Unmarshal([]byte(upgraded), &doc); err != nil {
		t.Fatal(err)
	}
	groups := doc.Hooks["SessionEnd"]
	if len(groups) != 1 || groups[0].Matcher != "other" || !groups[0].Extra ||
		len(groups[0].Hooks) != 2 || groups[0].Hooks[0].Command != ClaudeCommand || groups[0].Hooks[1].Extra != 7 {
		t.Fatalf("upgrade did not replace in place: %s", upgraded)
	}
	if err := RemoveClaudeTitle(got, false); err != nil {
		t.Fatal(err)
	}
	if after := readClaudeSettings(t, st.Dir); after != `{"hooks":{"SessionEnd":[{"matcher":"other","extra":true,"hooks":[{"type":"command","command":"keep","extra":7}]}]}}` {
		t.Fatalf("remove changed the foreign hook or group metadata: %s", after)
	}
}

func TestClaudeTitleRefusesForeignAndUnreadableSettings(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		forceOK    bool
	}{
		{"foreign", fmt.Sprintf(`{"hooks":{"SessionEnd":[{"hooks":[{"type":"command","command":%q}]}]}}`, ClaudeCommand+" --dry-run"), true},
		{"malformed JSON", `{"hooks":`, false},
		{"wrong event type", `{"hooks":{"SessionEnd":null}}`, false},
		{"wrong hooks type", `{"hooks":{"SessionEnd":[{"hooks":"unknown"}]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := writeClaudeSettings(t, t.TempDir(), tc.body)
			if st.State != StateForeign {
				t.Fatalf("status = %v", st)
			}
			if _, err := InstallClaudeTitle(st, "", "", false); err == nil {
				t.Fatal("install should refuse")
			}
			if err := RemoveClaudeTitle(st, false); err == nil {
				t.Fatal("remove should refuse")
			}
			if got := readClaudeSettings(t, st.Dir); got != tc.body {
				t.Fatalf("refusal changed settings: %s", got)
			}
			installed, err := InstallClaudeTitle(st, "", "", true)
			if tc.forceOK {
				if err != nil || installed.State != StateCurrent {
					t.Fatalf("forced install = %v, %v", installed, err)
				}
			} else if err == nil || readClaudeSettings(t, st.Dir) != tc.body {
				t.Fatalf("force must also refuse unreadable settings: %v", err)
			}
		})
	}
}

func writeClaudeSettings(t *testing.T, dir, body string) Status {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return ClaudeTitleStatus(dir)
}

func readClaudeSettings(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
