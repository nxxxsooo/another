package integrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/providers/omp"
)

func TestOMPConfigDirPrecedenceAndSandboxGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(OMPConfigDirEnv, "")
	t.Setenv(omp.ProfileEnv, "")
	t.Setenv(omp.LegacyProfileEnv, "")
	t.Setenv(omp.ConfigDirEnv, "")
	t.Setenv(omp.AgentDirEnv, "")

	if got, want := OMPConfigDir(), filepath.Join(home, ".omp", "agent"); got != want {
		t.Fatalf("OMPConfigDir default = %q, want %q", got, want)
	}

	customAgent := filepath.Join(t.TempDir(), "omp-agent")
	t.Setenv(omp.AgentDirEnv, customAgent)
	if got := OMPConfigDir(); got != customAgent {
		t.Fatalf("OMPConfigDir %s = %q, want %q", omp.AgentDirEnv, got, customAgent)
	}

	sandbox := filepath.Join(os.TempDir(), "omp-sandbox-direct")
	t.Setenv(omp.AgentDirEnv, sandbox)
	if got, want := OMPConfigDir(), filepath.Join(home, ".omp", "agent"); got != want {
		t.Fatalf("OMPConfigDir sandbox guard = %q, want %q", got, want)
	}

	t.Setenv(omp.ProfileEnv, "work")
	if got, want := OMPConfigDir(), filepath.Join(home, ".omp", "profiles", "work", "agent"); got != want {
		t.Fatalf("OMPConfigDir profile = %q, want %q", got, want)
	}

	override := filepath.Join(t.TempDir(), "override")
	t.Setenv(OMPConfigDirEnv, override)
	if got := OMPConfigDir(); got != override {
		t.Fatalf("OMPConfigDir override = %q, want %q", got, override)
	}
}

func TestOMPStatusInstallModifyAndRemove(t *testing.T) {
	root := t.TempDir()
	t.Setenv(OMPConfigDirEnv, root)

	status := OMPStatus(root)
	if status.State != StateMissing {
		t.Fatalf("empty dir state = %q, want missing", status.State)
	}

	installed, err := InstallOMP(status, "v9.9.9", "zh", false)
	if err != nil {
		t.Fatal(err)
	}
	if installed.State != StateCurrent {
		t.Fatalf("installed state = %q, want current", installed.State)
	}
	if installed.Version != "v9.9.9" || installed.Language != "zh" {
		t.Fatalf("manifest = %+v", installed)
	}
	if _, err := os.Stat(filepath.Join(OMPDir(root), "index.ts")); err != nil {
		t.Fatalf("missing index.ts: %v", err)
	}

	edited := filepath.Join(installed.Dir, "index.ts")
	if err := os.WriteFile(edited, []byte("// edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := OMPStatus(root).State; got != StateModified {
		t.Fatalf("edited state = %q, want modified", got)
	}

	if err := RemoveOMP(OMPStatus(root), true); err != nil {
		t.Fatal(err)
	}
	if got := OMPStatus(root).State; got != StateMissing {
		t.Fatalf("after remove state = %q, want missing", got)
	}
}

func TestOMPStatusSeparatesAdoptableFromForeign(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content []byte
		want    State
	}{
		{"hand-copied extension", nil, StateAdoptable},
		{"foreign extension", []byte("export default function register() {}\n"), StateForeign},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := OMPDir(root)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			content := tc.content
			if content == nil {
				content = ompBundle.Files()["index.ts"]
			}
			if err := os.WriteFile(filepath.Join(dir, "index.ts"), content, 0o644); err != nil {
				t.Fatal(err)
			}
			if got := OMPStatus(root).State; got != tc.want {
				t.Fatalf("state = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOMPAdapterRegistration(t *testing.T) {
	for _, lookup := range []string{"omp", "oh-my-pi"} {
		a, ok := ForProvider(lookup)
		if !ok || a.ID != OMP || a.Provider != "omp" {
			t.Fatalf("ForProvider(%q) = %+v, %v", lookup, a, ok)
		}
	}
}
