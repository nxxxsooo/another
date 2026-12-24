package grok_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/migrate"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/grok"
	"github.com/nxxxsooo/another/internal/registry"
)

// TestRealGrok runs against the installed grok binary in a throwaway home:
// ANOTHER_GROK_INTEGRATION=1 go test ./internal/providers/grok/ -run TestRealGrok -v
// It makes no model calls. ANOTHER_GROK_INTEGRATION_HOME replaces the home.
func TestRealGrok(t *testing.T) {
	if os.Getenv("ANOTHER_GROK_INTEGRATION") == "" {
		t.Skip("set ANOTHER_GROK_INTEGRATION=1 to run against the installed grok")
	}
	if _, err := exec.LookPath("grok"); err != nil {
		t.Skip("grok is not on PATH")
	}
	home := os.Getenv("ANOTHER_GROK_INTEGRATION_HOME")
	if home == "" {
		home = t.TempDir()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	p := grok.NewAt(home)
	store, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	engine := &migrate.Engine{Registry: registry.NewWith(p), Index: store}

	at := time.Date(2026, 1, 2, 3, 4, 5, 6e6, time.UTC)
	source := &model.Conversation{ID: "integration", Provider: "codex", Title: "Integration ｜ import", CreatedAt: at, UpdatedAt: at.Add(time.Hour), ProjectPath: t.TempDir()}
	for i, m := range []model.Message{
		{Role: model.RoleAssistant, Content: "opening reply"},
		{Role: model.RoleUser, Content: "one\r\nline two ☃"},
		{Role: model.RoleUser, Content: "<my_tag> pasted </my_tag>"},
		{Role: model.RoleAssistant, Content: "two"},
		{Role: model.RoleAssistant, Content: "two"},
		{Role: model.RoleUser, Content: "trailing, unanswered"},
	} {
		m.Timestamp = at.Add(time.Duration(i) * time.Minute)
		source.Messages = append(source.Messages, m)
	}

	result, err := engine.Import(ctx, source, migrate.Options{ToProvider: grok.ProviderID, ContextMode: migrate.ContextFull})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	t.Logf("imported %s, warnings %v", result.Write.SessionID, result.Warnings)
	listed, err := p.Discover(ctx, provider.DiscoverOpts{})
	if err != nil {
		t.Fatal(err)
	}
	var found *model.Summary
	for i := range listed {
		if listed[i].ID == result.Write.SessionID {
			found = &listed[i]
		}
	}
	if found == nil {
		t.Fatal("imported session not discovered")
	}
	t.Logf("listed: %q created=%s updated=%s messages=%d", found.Title, found.CreatedAt.UTC().Format(time.RFC3339), found.UpdatedAt.UTC().Format(time.RFC3339), found.MessageCount)
	ref := provider.SessionRef{ID: found.ID, StoragePath: found.StoragePath, ProjectPath: found.ProjectPath}
	conv, err := p.Load(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if model.ContentDigest(conv) != model.ContentDigest(source) {
		t.Fatalf("content changed: %+v", conv.Messages)
	}
	// Identical replies must still each get their own time back.
	for i, m := range conv.Messages {
		if !m.Timestamp.Equal(source.Messages[i].Timestamp) {
			t.Fatalf("message %d time = %v, want %v", i, m.Timestamp, source.Messages[i].Timestamp)
		}
	}
	again, err := engine.Import(ctx, source, migrate.Options{ToProvider: grok.ProviderID, ContextMode: migrate.ContextFull})
	if err != nil || !again.AlreadyExists {
		t.Fatalf("dedup: %+v err=%v", again, err)
	}
	if err := p.RenameSession(ctx, ref, "Renamed ｜ integration"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if title, err := p.NativeTitle(ctx, ref); err != nil || title != "Renamed ｜ integration" {
		t.Fatalf("title = %q err=%v", title, err)
	}
	manual, err := os.ReadFile(filepath.Join(filepath.Dir(found.StoragePath), "grok-manual-title"))
	if err != nil || string(manual) != "Renamed ｜ integration" {
		t.Fatalf("manual title = %q err=%v", manual, err)
	}
	t.Log("renamed, and the title is marked manual")
	if err := p.DeleteSession(ctx, ref); err != nil {
		t.Fatalf("delete: %v", err)
	}
	after, err := p.Discover(ctx, provider.DiscoverOpts{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sm := range after {
		if sm.ID == found.ID {
			t.Fatal("deleted session still listed")
		}
	}
	t.Log("deleted")

	// A cancelled import leaves neither a session nor a process.
	for i := range 4000 {
		role := model.RoleUser
		if i%2 == 1 {
			role = model.RoleAssistant
		}
		source.Messages = append(source.Messages, model.Message{Role: role, Content: strings.Repeat("x", 4000)})
	}
	for _, delay := range []time.Duration{100 * time.Millisecond, 600 * time.Millisecond, 1500 * time.Millisecond} {
		cancelled, stop := context.WithTimeout(ctx, delay)
		_, err := p.Write(cancelled, source, provider.WriteOpts{ProjectPath: source.ProjectPath})
		stop()
		left, listErr := p.Discover(ctx, provider.DiscoverOpts{})
		if listErr != nil {
			t.Fatal(listErr)
		}
		t.Logf("cancelled after %s: err=%.200v; sessions now %d (was %d)", delay, err, len(left), len(after))
		if err != nil && len(left) != len(after) {
			t.Fatalf("a failed import left a session behind")
		}
		for _, sm := range left {
			if err == nil && sm.Title == source.Title {
				if err := p.DeleteSession(ctx, provider.SessionRef{ID: sm.ID}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
