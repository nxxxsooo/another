package integrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/config"
)

func TestGrokConfigDirIsTheGrokHome(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "grok home")
	t.Setenv("GROK_HOME", dir)
	if got := GrokConfigDir(); got != dir {
		t.Fatalf("GrokConfigDir = %q, want %q", got, dir)
	}
	t.Setenv("GROK_HOME", filepath.Join(os.TempDir(), "grok-sandbox"))
	if got, want := GrokConfigDir(), filepath.Join(config.HomeDir(), ".grok"); got != want {
		t.Fatalf("GrokConfigDir = %q, want %q", got, want)
	}
}

func TestGrokTitleInstallAndRemoveLeaveTheHomeAsItWas(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "hooks", "theirs.json")
	writeGrokFile(t, other, `{"hooks":{}}`)

	status := GrokTitleStatus(dir)
	file := filepath.Join(dir, "hooks", "another-title-policy.json")
	if status.State != StateMissing || status.Dir != file {
		t.Fatalf("fresh status = %+v", status)
	}
	installed, err := InstallGrokTitle(status, "", "", false)
	if err != nil || installed.State != StateCurrent {
		t.Fatalf("installed = %+v, %v", installed, err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type, Command string
				Timeout       int
			}
		}
	}
	data := readGrokFile(t, file)
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	// Stop alone: SessionEnd would be a second run for the same turn.
	stop := doc.Hooks["Stop"]
	if len(doc.Hooks) != 1 || len(stop) != 1 || len(stop[0].Hooks) != 1 {
		t.Fatalf("document = %s", data)
	}
	if h := stop[0].Hooks[0]; h.Type != "command" || h.Command != "another title-policy grok" || h.Timeout != 15 {
		t.Fatalf("hook = %+v", h)
	}

	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	again, err := InstallGrokTitle(installed, "", "", false)
	if err != nil || again.State != StateCurrent {
		t.Fatalf("reinstall = %+v, %v", again, err)
	}
	if after, err := os.Stat(file); err != nil || !os.SameFile(before, after) {
		t.Fatalf("reinstall rewrote the file: %v", err)
	}
	// Reformatting is not an edit.
	writeGrokFile(t, file, strings.ReplaceAll(strings.ReplaceAll(data, "\n", ""), "  ", ""))
	if got := GrokTitleStatus(dir); got.State != StateCurrent {
		t.Fatalf("reformatted = %+v", got)
	}

	if err := RemoveGrokTitle(GrokTitleStatus(dir), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("hook file survived removal: %v", err)
	}
	if got := readGrokFile(t, other); got != `{"hooks":{}}` {
		t.Fatalf("neighbouring hook = %s", got)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "hooks"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("hooks dir = %v, %v", entries, err)
	}
	if err := RemoveGrokTitle(GrokTitleStatus(dir), false); err != nil {
		t.Fatalf("second removal: %v", err)
	}
}

func TestGrokTitleKeepsWhatItDidNotWrite(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		state      State
	}{
		{"edited", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"another title-policy grok","timeout":15},{"type":"command","command":"notify"}]}]}}`, StateModified},
		{"someone else's", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"notify"}]}]}}`, StateForeign},
		{"unreadable", `{`, StateForeign},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "hooks", "another-title-policy.json")
			writeGrokFile(t, file, tc.body)
			status := GrokTitleStatus(dir)
			if status.State != tc.state {
				t.Fatalf("status = %+v, want %s", status, tc.state)
			}
			if _, err := InstallGrokTitle(status, "", "", false); err == nil {
				t.Fatal("install overwrote it")
			}
			if err := RemoveGrokTitle(status, false); err == nil {
				t.Fatal("remove deleted it")
			}
			if got := readGrokFile(t, file); got != tc.body {
				t.Fatalf("file = %s", got)
			}
			forced, err := InstallGrokTitle(status, "", "", true)
			if err != nil || forced.State != StateCurrent {
				t.Fatalf("forced = %+v, %v", forced, err)
			}
		})
	}
}

func TestGrokAdapterIsRegistered(t *testing.T) {
	a, ok := ForProvider("grok")
	if !ok || a.ID != "grok-title-policy" || a.Kind != "" {
		t.Fatalf("ForProvider(grok) = %+v, %t", a, ok)
	}
	var consent config.Integrations
	*a.Consent(&consent) = true
	data, err := json.Marshal(consent)
	if err != nil || string(data) != `{"grok_title_policy":true}` {
		t.Fatalf("consent = %s, %v", data, err)
	}
}

func writeGrokFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readGrokFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
