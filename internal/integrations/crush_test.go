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

func TestCrushConfigDirPrecedenceAndSandboxGuard(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "xdg")
	t.Setenv(CrushConfigDirEnv, "")
	t.Setenv("CRUSH_GLOBAL_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if got, want := CrushConfigDir(), filepath.Join(xdg, "crush"); got != want {
		t.Fatalf("CrushConfigDir XDG = %q, want %q", got, want)
	}

	globalCfg := filepath.Join(t.TempDir(), "global-crush")
	t.Setenv("CRUSH_GLOBAL_CONFIG", globalCfg)
	if got := CrushConfigDir(); got != globalCfg {
		t.Fatalf("CrushConfigDir CRUSH_GLOBAL_CONFIG = %q, want %q", got, globalCfg)
	}

	sandbox := filepath.Join(os.TempDir(), "crush-sandbox")
	t.Setenv("CRUSH_GLOBAL_CONFIG", sandbox)
	if got, want := CrushConfigDir(), filepath.Join(xdg, "crush"); got != want {
		t.Fatalf("CrushConfigDir sandbox guard = %q, want %q", got, want)
	}

	override := filepath.Join(t.TempDir(), "override")
	t.Setenv(CrushConfigDirEnv, override)
	if got := CrushConfigDir(); got != override {
		t.Fatalf("CrushConfigDir override = %q, want %q", got, override)
	}

	winEnv := map[string]string{"LOCALAPPDATA": `C:\Users\alice\AppData\Local`, "USERPROFILE": `C:\Users\alice`}
	if got := defaultCrushConfigDir("windows", func(k string) string { return winEnv[k] }); got != filepath.Join(`C:\Users\alice\AppData\Local`, "crush") {
		t.Fatalf("windows LOCALAPPDATA = %q", got)
	}
	delete(winEnv, "LOCALAPPDATA")
	if got := defaultCrushConfigDir("windows", func(k string) string { return winEnv[k] }); got != filepath.Join(`C:\Users\alice`, "AppData", "Local", "crush") {
		t.Fatalf("windows USERPROFILE = %q", got)
	}
	if got := defaultCrushConfigDir("linux", func(string) string { return "" }); got != filepath.Join(config.HomeDir(), ".config", "crush") {
		t.Fatalf("default linux = %q", got)
	}
}

func TestCrushTitleInstallMissingAndRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "crush")
	before := CrushTitleStatus(dir)
	if before.State != StateMissing {
		t.Fatalf("fresh status = %v", before)
	}
	installed, err := InstallCrushTitle(before, "", "", false)
	if err != nil || installed.State != StateCurrent {
		t.Fatalf("installed = %v, %v", installed, err)
	}
	if err := RemoveCrushTitle(installed, false); err != nil {
		t.Fatal(err)
	}
	if after := CrushTitleStatus(dir); after.State != StateMissing {
		t.Fatalf("after remove = %v", after)
	}
	if got := readCrushConfig(t, before.Dir); got != "{}\n" {
		t.Fatalf("crush.json after remove = %q", got)
	}
}

func TestCrushTitleMergesAndRestoresJSONCWithoutDisturbingOtherHooks(t *testing.T) {
	dir := t.TempDir()
	body := "{\r\n" +
		"  // Crush user config\r\n" +
		`  "options": {"debug": false},` + "\r\n" +
		`  "hooks": {` + "\r\n" +
		`    "SessionStart": [{"name": "notify", "command": "echo start"}],` + "\r\n" +
		`    "TurnEnd": [` + "\r\n" +
		`      {"name": "keep", "command": "echo turn-end"},` + "\r\n" +
		"    ],\r\n  },\r\n}\r\n"
	st := writeCrushConfig(t, dir, body)
	installed, err := InstallCrushTitle(st, "", "", false)
	if err != nil || installed.State != StateCurrent {
		t.Fatalf("installed = %v, %v", installed, err)
	}
	merged := readCrushConfig(t, st.Dir)
	if !strings.Contains(merged, CrushCommand) || !strings.Contains(merged, CrushName) || !strings.Contains(merged, `// Crush user config`) || !strings.Contains(merged, `"SessionStart"`) {
		t.Fatalf("unexpected merge:\n%s", merged)
	}
	if _, err := InstallCrushTitle(installed, "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := readCrushConfig(t, st.Dir); got != merged {
		t.Fatalf("reinstall modified file:\n%s", got)
	}
	if err := RemoveCrushTitle(installed, false); err != nil {
		t.Fatal(err)
	}
	if got := readCrushConfig(t, st.Dir); got != body {
		t.Fatalf("removal altered original file:\ngot:\n%s\nwant:\n%s", got, body)
	}
}

func TestCrushTitleUpgradesOutdatedAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	body := fmt.Sprintf(`{"hooks":{"TurnEnd":[{"name":%q,"command":%q,"timeout":5},{"name":"keep","command":"echo ok"},{"command":%q}]}}`, CrushName, CrushCommand, CrushCommand)
	st := writeCrushConfig(t, dir, body)
	if st.State != StateOutdated {
		t.Fatalf("status = %v, want outdated", st)
	}
	got, err := InstallCrushTitle(st, "", "", false)
	if err != nil || got.State != StateCurrent {
		t.Fatalf("upgrade = %v, %v", got, err)
	}
	var doc struct {
		Hooks struct {
			TurnEnd []struct {
				Name    string `json:"name"`
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"TurnEnd"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(readCrushConfig(t, st.Dir)), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Hooks.TurnEnd) != 2 || doc.Hooks.TurnEnd[0].Name != CrushName || doc.Hooks.TurnEnd[0].Timeout != crushTimeoutSec || doc.Hooks.TurnEnd[1].Name != "keep" {
		t.Fatalf("unexpected upgraded hooks: %+v", doc.Hooks.TurnEnd)
	}
}

func TestCrushTitleRefusesForeignAndMalformedConfig(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		forceOK    bool
	}{
		{"edited command", fmt.Sprintf(`{"hooks":{"TurnEnd":[{"name":%q,"command":%q}]}}`, CrushName, CrushCommand+" --dry-run"), true},
		{"foreign command under name", fmt.Sprintf(`{"hooks":{"TurnEnd":[{"name":%q,"command":"echo nope"}]}}`, CrushName), true},
		{"malformed JSON", `{"hooks":`, false},
		{"wrong hooks type", `{"hooks":[]}`, false},
		{"wrong TurnEnd type", `{"hooks":{"TurnEnd":null}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := writeCrushConfig(t, t.TempDir(), tc.body)
			if st.State != StateForeign {
				t.Fatalf("status = %v, want foreign", st)
			}
			if _, err := InstallCrushTitle(st, "", "", false); err == nil {
				t.Fatal("install should refuse without --force")
			}
			if err := RemoveCrushTitle(st, false); err == nil {
				t.Fatal("remove should refuse without --force")
			}
			if got := readCrushConfig(t, st.Dir); got != tc.body {
				t.Fatalf("refusal modified file: %s", got)
			}
			installed, err := InstallCrushTitle(st, "", "", true)
			if tc.forceOK {
				if err != nil || installed.State != StateCurrent {
					t.Fatalf("forced install = %v, %v", installed, err)
				}
			} else if err == nil || readCrushConfig(t, st.Dir) != tc.body {
				t.Fatalf("force must refuse malformed file: %v", err)
			}
		})
	}
}

func TestCrushAdapterRegistered(t *testing.T) {
	a, ok := ForProvider("crush")
	if !ok || a.ID != Crush {
		t.Fatalf("ForProvider(crush) = %+v, %t", a, ok)
	}
}

func writeCrushConfig(t *testing.T, dir, body string) Status {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "crush.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return CrushTitleStatus(dir)
}

func readCrushConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
