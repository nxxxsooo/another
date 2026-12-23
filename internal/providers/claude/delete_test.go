package claude_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/claude"
)

func transcript(t *testing.T, lines ...string) (root, path string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	dir := filepath.Join(root, "projects", "-home-user-proj")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "s-a.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, path
}

func userRow(session string) string {
	return `{"type":"user","sessionId":"` + session + `","cwd":"/home/user/proj","message":{"role":"user","content":"hi"}}`
}

func TestDeleteRefusesAPathThatNowHoldsAnotherSession(t *testing.T) {
	for name, line := range map[string]string{
		"named by a title row":  `{"type":"custom-title","customTitle":"x","sessionId":"s-b"}`,
		"named by message rows": userRow("s-b"),
	} {
		t.Run(name, func(t *testing.T) {
			_, path := transcript(t, line)
			err := claude.New().DeleteSession(context.Background(), provider.SessionRef{ID: "s-a", StoragePath: path})
			if err == nil || !strings.Contains(err.Error(), "s-b") {
				t.Fatalf("error = %v, want the other session named", err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("replacement was touched: %v", err)
			}
		})
	}
}

func TestDeleteReadsClaudesRunningSessionRecords(t *testing.T) {
	root, path := transcript(t, userRow("s-a"))
	ref := provider.SessionRef{ID: "s-a", StoragePath: path}
	p := claude.New()
	// With no record directory only the recent write is there to go by.
	if err := p.DeleteSession(context.Background(), ref); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("recent write with no records = %v, want a refusal", err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "sessions")
	if err := os.MkdirAll(records, 0o700); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(records, fmt.Sprintf("%d.json", os.Getpid()))
	if err := os.WriteFile(record, fmt.Appendf(nil, `{"pid":%d,"sessionId":"s-a"}`, os.Getpid()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSession(context.Background(), ref); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("open session = %v, want a refusal", err)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSession(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
}
