package mcpserver

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/registry"
	"github.com/nxxxsooo/another/internal/util"
)

// Clients keep the list they fetched until told otherwise, so a rename has to
// be announced, and a session that only grew must not make them refetch.
func TestPeriodicSyncAnnouncesRenamesOnly(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	store, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	put := func(title string, messages int) {
		t.Helper()
		if err := store.Upsert(model.Summary{ID: "one", Provider: "alpha", ProjectPath: project, Title: title,
			MessageCount: messages, StoragePath: "/alpha/one", UpdatedAt: time.Unix(1700000000, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	put("First name", 1)
	s := &Server{Registry: registry.NewWith(), Index: store, Scope: util.DiscoverProjectScope(ctx, project), Version: "test"}
	server, err := s.Build()
	if err != nil {
		t.Fatal(err)
	}
	var announced atomic.Int32
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, &mcp.ClientOptions{
		ResourceListChangedHandler: func(context.Context, *mcp.ResourceListChangedRequest) { announced.Add(1) },
	}).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	put("First name", 2)
	if err := s.sync(ctx, server, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if n := announced.Load(); n != 0 {
		t.Fatalf("a longer session was announced %d times", n)
	}
	put("Second name", 2)
	if err := s.sync(ctx, server, true); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); announced.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the rename was never announced")
		}
	}
}
