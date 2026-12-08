package index

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/crush"
	"github.com/nxxxsooo/another/internal/registry"
)

func TestCrushIncrementalUpdateAndReconcile(t *testing.T) {
	root := t.TempDir()
	dataHome := filepath.Join(root, "crush-global")
	t.Setenv("CRUSH_GLOBAL_DATA", dataHome)

	proj := filepath.Join(root, "proj")
	p := crush.New()
	write := func(title, body string) *provider.WriteResult {
		res, err := p.Write(context.Background(), &model.Conversation{
			ID:          title,
			Provider:    "codex",
			ProjectPath: proj,
			Title:       title,
			CreatedAt:   time.Unix(1700000100, 0),
			UpdatedAt:   time.Unix(1700000200, 0),
			Messages:    []model.Message{{Role: model.RoleUser, Content: body}},
		}, provider.WriteOpts{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	first := write("First Crush", "hello one")
	second := write("Second Crush", "hello two")

	store, err := Open(filepath.Join(root, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	reg := registry.NewWith(p)

	if n, err := UpdateIncremental(context.Background(), reg, store, "crush"); err != nil || n != 2 {
		t.Fatalf("first UpdateIncremental = (%d, %v), want (2, nil)", n, err)
	}
	// Second incremental update with unchanged DB must skip summarizing (n == 0)
	// while keeping both sessions in the reconciled index.
	if n, err := UpdateIncremental(context.Background(), reg, store, "crush"); err != nil || n != 0 {
		t.Fatalf("unchanged UpdateIncremental = (%d, %v), want (0, nil)", n, err)
	}
	counts, err := store.CountByProvider()
	if err != nil || counts["crush"] != 2 {
		t.Fatalf("indexed counts after unchanged scan = %+v, err=%v", counts, err)
	}

	// Deleting one session from crush.db must reconcile it out of the index.
	if err := p.DeleteSession(context.Background(), provider.SessionRef{
		ID:          first.SessionID,
		StoragePath: first.StoragePath,
		ProjectPath: proj,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateIncremental(context.Background(), reg, store, "crush"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("crush", first.SessionID); err == nil {
		t.Fatal("deleted Crush session survived reconcile")
	}
	if got, err := store.Get("crush", second.SessionID); err != nil || got.Title != "Second Crush" {
		t.Fatalf("surviving Crush session = %+v, err=%v", got, err)
	}
}
