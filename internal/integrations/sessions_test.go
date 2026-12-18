package integrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCodeSessionsInstallStates(t *testing.T) {
	dir := t.TempDir()
	status := OpenCodeSessionsStatus(dir)
	if status.State != StateMissing {
		t.Fatal(status)
	}
	status, err := InstallOpenCodeSessions(status, "test", "", false)
	if err != nil || status.State != StateCurrent {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	// Use OpenCode's conventional server.ts/index.ts + tui.ts directory
	// entries, without package self-resolution through npm.
	packageData, err := os.ReadFile(filepath.Join(status.Dir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(packageData, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.Type != "module" || pkg.Name != "" {
		t.Fatalf("invalid local plugin package: %s", packageData)
	}
	runtime, err := os.ReadFile(filepath.Join(status.Dir, "runtime.ts"))
	if err != nil || len(runtime) == 0 {
		t.Fatalf("runtime=%q err=%v", runtime, err)
	}
	// Without a package name, OpenCode Desktop loads the GUI from the root plugin.toml.
	for _, name := range []string{"plugin.toml", "init.js", "lib.js", "ref.ts", "cli.ts", "labels.ts"} {
		if data, err := os.ReadFile(filepath.Join(status.Dir, name)); err != nil || len(data) == 0 {
			t.Fatalf("%s=%d bytes err=%v", name, len(data), err)
		}
	}
	if err := os.WriteFile(filepath.Join(status.Dir, "command.ts"), []byte("local changes"), 0o644); err != nil {
		t.Fatal(err)
	}
	status = OpenCodeSessionsStatus(dir)
	if status.State != StateModified {
		t.Fatal(status)
	}
	if _, err := InstallOpenCodeSessions(status, "test", "", false); err == nil {
		t.Fatal("overwrote modified plugin")
	}
	if err := RemoveOpenCodeSessions(status, false); err == nil {
		t.Fatal("removed modified plugin")
	}
	if _, err := InstallOpenCodeSessions(status, "test", "", true); err != nil {
		t.Fatal(err)
	}
	status = OpenCodeSessionsStatus(dir)
	// An older owned bundle differs from today's payload, but its own manifest
	// still matches what is installed, so it is outdated rather than modified.
	files := sessionsBundle.Hashes()
	files["command.ts"] = sessionsBundle.Hash([]byte("old plugin"))
	if err := os.WriteFile(filepath.Join(status.Dir, "command.ts"), []byte("old plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(manifest{Integration: OpenCodeSessions, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(status.Dir, manifestName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	status = OpenCodeSessionsStatus(dir)
	if status.State != StateOutdated {
		t.Fatal(status)
	}
	if err := os.Remove(filepath.Join(status.Dir, manifestName)); err != nil {
		t.Fatal(err)
	}
	status = OpenCodeSessionsStatus(dir)
	if status.State != StateForeign {
		t.Fatal(status)
	}
	if _, err := InstallOpenCodeSessions(status, "test", "", false); err == nil {
		t.Fatal("overwrote foreign plugin")
	}
	if _, err := InstallOpenCodeSessions(status, "test", "", true); err != nil {
		t.Fatal(err)
	}
	if err := RemoveOpenCodeSessions(OpenCodeSessionsStatus(dir), false); err != nil {
		t.Fatal(err)
	}
	if status := OpenCodeSessionsStatus(dir); status.State != StateMissing {
		t.Fatal(status)
	}
}

// An installation from before the Desktop GUI moved to plugin.toml holds the
// retired gui-experimental.cjs. It is another's own file: the upgrade must see
// it as outdated, not modified, and remove it.
func TestOpenCodeSessionsUpgradeRemovesRetiredGUIBundle(t *testing.T) {
	old := func(t *testing.T, dir, bundle string) Status {
		t.Helper()
		status, err := InstallOpenCodeSessions(OpenCodeSessionsStatus(dir), "old", "", false)
		if err != nil || status.State != StateCurrent {
			t.Fatalf("status=%+v err=%v", status, err)
		}
		path := filepath.Join(status.Dir, "gui-experimental.cjs")
		if err := os.WriteFile(path, []byte(bundle), 0o644); err != nil {
			t.Fatal(err)
		}
		files := sessionsBundle.Hashes()
		files["gui-experimental.cjs"] = sessionsBundle.Hash([]byte(bundle))
		for _, name := range []string{"plugin.toml", "init.js", "lib.js"} {
			delete(files, name)
			if err := os.Remove(filepath.Join(status.Dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		data, err := json.Marshal(manifest{Integration: OpenCodeSessions, Files: files})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(status.Dir, manifestName), data, 0o644); err != nil {
			t.Fatal(err)
		}
		return OpenCodeSessionsStatus(dir)
	}

	t.Run("upgrade", func(t *testing.T) {
		dir := t.TempDir()
		status := old(t, dir, "old bundle")
		if status.State != StateOutdated {
			t.Fatalf("state = %s, want outdated", status.State)
		}
		status, err := InstallOpenCodeSessions(status, "new", "", false)
		if err != nil || status.State != StateCurrent {
			t.Fatalf("status=%+v err=%v", status, err)
		}
		if _, err := os.Stat(filepath.Join(status.Dir, "gui-experimental.cjs")); !os.IsNotExist(err) {
			t.Fatalf("retired bundle left behind: %v", err)
		}
	})
	t.Run("deleted by hand", func(t *testing.T) {
		dir := t.TempDir()
		status := old(t, dir, "old bundle")
		if err := os.Remove(filepath.Join(status.Dir, "gui-experimental.cjs")); err != nil {
			t.Fatal(err)
		}
		if status = OpenCodeSessionsStatus(dir); status.State != StateOutdated {
			t.Fatalf("state = %s, want outdated", status.State)
		}
	})
	t.Run("edited bundle stays protected", func(t *testing.T) {
		dir := t.TempDir()
		status := old(t, dir, "old bundle")
		if err := os.WriteFile(filepath.Join(status.Dir, "gui-experimental.cjs"), []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		if status = OpenCodeSessionsStatus(dir); status.State != StateModified {
			t.Fatalf("state = %s, want modified", status.State)
		}
	})
	t.Run("removal takes the retired bundle too", func(t *testing.T) {
		dir := t.TempDir()
		status := old(t, dir, "old bundle")
		if err := RemoveOpenCodeSessions(status, false); err != nil {
			t.Fatal(err)
		}
		if status = OpenCodeSessionsStatus(dir); status.State != StateMissing {
			t.Fatalf("state = %s, want missing", status.State)
		}
		if _, err := os.Stat(OpenCodeSessionsDir(dir)); !os.IsNotExist(err) {
			t.Fatalf("directory left behind: %v", err)
		}
	})
}
