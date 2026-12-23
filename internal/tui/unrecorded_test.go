package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/registry"
)

// deleteOnly is an agent whose delete keeps nothing to restore from.
type deleteOnly struct {
	provider.Provider
	provider.SessionDeleter
}

func (deleteOnly) Installed() bool { return false }

func TestDeleteSaysWhenHistoryIsNotRecorded(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	// A file where the history directory belongs.
	if err := os.MkdirAll(config.CacheDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config.CacheDir(), "history"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	reg := registry.NewWith(deleteOnly{&histProvider{}, &histProvider{}})
	idx, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()
	for name, msg := range map[string]any{
		"one": deleteSessionCmd(context.Background(), reg, idx, histSummary())(),
		"set": deleteMarkedCmd(context.Background(), reg, idx, []model.Summary{histSummary()}, batchSkip{})(),
	} {
		t.Run(name, func(t *testing.T) {
			m := markedModel(t, 1)
			m.reg = reg
			updated, _ := m.Update(msg)
			if status := ansi.Strip(updated.(modelState).status); !strings.Contains(status, "history") {
				t.Fatalf("status = %q", status)
			}
		})
	}
}
