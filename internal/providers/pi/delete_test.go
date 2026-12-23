package pi_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/pi"
)

func header(id string) []string {
	return []string{`{"type":"session","version":3,"id":"` + id + `","timestamp":"2026-09-03T05:02:48.316Z","cwd":"/home/user/proj"}`}
}

const deleteName = "2026-09-03T05-02-48-316Z_sess-a.jsonl"

func TestDeleteRefusesAPathThatNowHoldsAnotherSession(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PI_AGENT_DIR", root)
	path := writeSession(t, root, "/home/user/proj", deleteName, header("sess-b"))
	quiet(t, path)
	err := pi.New().DeleteSession(context.Background(), provider.SessionRef{ID: "sess-a", StoragePath: path})
	if err == nil {
		t.Fatal("deleted the session that replaced the indexed one")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("replacement was touched: %v", err)
	}
}

func TestDeleteRefusesASymlinkedParentOutsideTheStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs privileges on Windows")
	}
	root, outside := t.TempDir(), t.TempDir()
	t.Setenv("PI_AGENT_DIR", root)
	target := filepath.Join(outside, deleteName)
	if err := os.WriteFile(target, []byte(header("sess-a")[0]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	quiet(t, target)
	if err := os.MkdirAll(filepath.Join(root, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(root, "sessions", "project")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	err := pi.New().DeleteSession(context.Background(),
		provider.SessionRef{ID: "sess-a", StoragePath: filepath.Join(linked, deleteName)})
	if err == nil {
		t.Fatal("deleted through a symlink that leaves the store")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("file outside the store was touched: %v", err)
	}
}

func TestDeleteRefusesARecentlyWrittenSession(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PI_AGENT_DIR", root)
	path := writeSession(t, root, "/home/user/proj", deleteName, header("sess-a"))
	ref := provider.SessionRef{ID: "sess-a", StoragePath: path}
	p := pi.New()
	if err := p.PreflightDelete(context.Background(), ref); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("preflight = %v, want a refusal", err)
	}
	if err := p.DeleteSession(context.Background(), ref); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("delete = %v, want a refusal", err)
	}
	quiet(t, path)
	if err := p.DeleteSession(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
}
