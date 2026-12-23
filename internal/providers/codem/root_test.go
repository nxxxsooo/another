package codem_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/codem"
)

func TestDeleteTakesOnlyTheFileThatWasIndexed(t *testing.T) {
	indexed, current := t.TempDir(), t.TempDir()
	t.Setenv("CODEM_HOME", indexed)
	written, err := codem.New().Write(context.Background(), &model.Conversation{
		ID: "source", Provider: "codex", ProjectPath: t.TempDir(), Title: "kept",
		Messages: []model.Message{{Role: model.RoleUser, Content: "hello"}},
	}, provider.WriteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(indexed, written.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(written.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(current, rel)
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, body, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEM_HOME", current)
	ref := provider.SessionRef{ID: written.SessionID, StoragePath: written.StoragePath, ProjectPath: written.ProjectPath}
	p := codem.New()
	check := func(state string) {
		t.Helper()
		for name, err := range map[string]error{"preflight": p.PreflightDelete(context.Background(), ref), "delete": p.DeleteSession(context.Background(), ref)} {
			if !errors.Is(err, provider.ErrNotFound) {
				t.Errorf("%s, indexed file %s: %v, want not found", name, state, err)
			}
		}
		if _, err := os.Stat(copied); err != nil {
			t.Fatalf("the other copy was touched: %v", err)
		}
	}
	check("elsewhere")
	if err := os.Remove(written.StoragePath); err != nil {
		t.Fatal(err)
	}
	check("gone")
}
