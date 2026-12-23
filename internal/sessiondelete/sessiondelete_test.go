package sessiondelete

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
)

type stub struct{ provider.Provider }

func (stub) DisplayName() string                                      { return "Stub" }
func (stub) DeleteSession(context.Context, provider.SessionRef) error { return nil }

func TestCheckRefusesTheRunningSessionsAncestors(t *testing.T) {
	idx, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()
	root := model.Summary{ID: "root", Provider: "s", StoragePath: filepath.Join(t.TempDir(), "root")}
	child := model.Summary{ID: "child", Provider: "s", ParentID: "root", Kind: model.SessionKindSubagent, StoragePath: filepath.Join(t.TempDir(), "child")}
	grandchild := model.Summary{ID: "grandchild", Provider: "s", ParentID: "child", Kind: model.SessionKindSubagent, StoragePath: filepath.Join(t.TempDir(), "grandchild")}
	for _, sm := range []model.Summary{root, child, grandchild} {
		if err := idx.Upsert(sm); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OPENCODE_SESSION_ID", "grandchild")
	for _, sm := range []model.Summary{root, child, grandchild} {
		if err := Check(context.Background(), idx, stub{}, sm); !errors.Is(err, ErrRunning) {
			t.Fatalf("Check(%s) = %v, want ErrRunning", sm.ID, err)
		}
	}
	t.Setenv("OPENCODE_SESSION_ID", "root")
	if err := Check(context.Background(), idx, stub{}, child); err != nil {
		t.Fatalf("a child of the running session: %v", err)
	}
}
