package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/registry"
	"github.com/nxxxsooo/another/internal/util"
)

type startupRefreshProvider struct {
	provider.Provider
	rows []model.Summary
}

type remoteRefreshProvider struct {
	startupRefreshProvider
	id    string
	err   error
	calls int
}

func (p *remoteRefreshProvider) ID() string                  { return p.id }
func (*remoteRefreshProvider) RequiresRemoteDiscovery() bool { return true }
func (p *remoteRefreshProvider) Discover(context.Context, provider.DiscoverOpts) ([]model.Summary, error) {
	p.calls++
	return nil, p.err
}

func (*startupRefreshProvider) ID() string          { return "test-startup" }
func (*startupRefreshProvider) DisplayName() string { return "Startup fixture" }
func (*startupRefreshProvider) Installed() bool     { return true }
func (p *startupRefreshProvider) Discover(context.Context, provider.DiscoverOpts) ([]model.Summary, error) {
	return p.rows, nil
}

func TestStartupRescansEvenWhenCacheIsFresh(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	idx, err := index.Open(filepath.Join(dir, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()
	p := &startupRefreshProvider{}
	p.rows = []model.Summary{{ID: "previously-active", Provider: p.ID(), StoragePath: filepath.Join(dir, "session"), ProjectPath: dir}}
	reg := registry.NewWith(p)
	if _, err := index.UpdateIncremental(ctx, reg, idx, ""); err != nil {
		t.Fatal(err)
	}
	p.rows = nil // Archive outside another, after the last scan.
	if index.NeedsIncrementalIndex(reg, idx, 5*time.Minute) {
		t.Fatal("test setup did not produce a fresh cache")
	}
	m := layoutTestModel()
	m.ctx, m.reg, m.idx, m.scopeMode = ctx, reg, idx, scopeModeAll
	if initial := loadSessionsPageCmd(m, m.pageGen)().(sessionsPageMsg); len(initial.items) != 1 || initial.err != nil {
		t.Fatalf("cached startup page = %+v", initial)
	}
	// Init appends the native scan after the terminal and cache-read commands.
	cmds := m.Init()().(tea.BatchMsg)
	refreshed, ok := cmds[len(cmds)-1]().(indexRefreshedMsg)
	if !ok || refreshed.err != nil {
		t.Fatalf("startup did not rescan: %+v", refreshed)
	}
	_, cmd := m.Update(refreshed)
	if final, ok := firstMarkedMsg[sessionsPageMsg](t, cmd); !ok || len(final.items) != 0 || final.err != nil {
		t.Fatalf("reloaded startup page = %+v", final)
	}
}

func TestPartialRefreshStillReloadsPage(t *testing.T) {
	m := layoutTestModel()
	m.width = 120
	err := &index.ScanFailure{Errors: []error{errors.New("one provider failed")}}
	res, cmd := m.Update(indexRefreshedMsg{err: err, reloadPage: true})
	got := res.(modelState)
	if cmd == nil || got.pageGen != m.pageGen+1 || !strings.Contains(got.footerView(), err.Error()) {
		t.Fatalf("partial refresh did not warn and reload: generation=%d footer=%q", got.pageGen, got.footerView())
	}
}

func TestManualRefreshRetriesDiscoveryAndClearsItsError(t *testing.T) {
	idx, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()
	doubao := &remoteRefreshProvider{id: "doubao", err: errors.New("Keychain unavailable")}
	other := &remoteRefreshProvider{id: "test-other"}
	m := layoutTestModel()
	m.ctx, m.reg, m.idx = context.Background(), registry.NewWith(doubao, other), idx
	m.width = 120
	m.indexing = true

	startupScan := func() indexRefreshedMsg {
		cmds := m.Init()().(tea.BatchMsg)
		return cmds[len(cmds)-1]().(indexRefreshedMsg)
	}
	res, _ := m.Update(startupScan())
	m = res.(modelState)
	const scanError = "doubao: Keychain unavailable"
	if !strings.Contains(m.footerView(), scanError) {
		t.Fatalf("failed refresh footer = %q", m.footerView())
	}
	doubao.err = nil

	if startup := startupScan(); startup.err != nil || doubao.calls != 1 {
		t.Fatalf("startup did not honour backoff: calls=%d err=%v", doubao.calls, startup.err)
	}
	refresh := func(id string) {
		t.Helper()
		m.sources = []sourceChip{{id: id}}
		m.sourceIdx = 0
		res, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
		msg, ok := firstMarkedMsg[indexRefreshedMsg](t, cmd)
		if !ok || msg.err != nil {
			t.Fatalf("manual refresh for %s: %+v", id, msg)
		}
		res, _ = res.Update(msg)
		m = res.(modelState)
		returned, _ := m.Update(sessionsPageMsg{gen: m.pageGen})
		m = returned.(modelState)
	}
	// Finish the cached reload from the failed scan before dispatching keys.
	res, _ = m.Update(sessionsPageMsg{gen: m.pageGen})
	m = res.(modelState)
	refresh(other.ID())
	if !strings.Contains(m.footerView(), scanError) {
		t.Fatalf("unrelated provider refresh hid the failure: %q", m.footerView())
	}
	// Exercise a real action error arriving before a successful refresh.
	res, _ = m.Update(previewLoadedMsg{err: errors.New("preview failed")})
	m = res.(modelState)
	refresh(doubao.ID())
	if !strings.Contains(m.footerView(), "preview failed") {
		t.Fatalf("successful refresh hid the preview error: %q", m.footerView())
	}
	m.err = ""
	if doubao.calls != 2 || strings.Contains(m.footerView(), scanError) {
		t.Fatalf("failed to recover: calls=%d footer=%q", doubao.calls, m.footerView())
	}
}

func TestCanceledRefreshDoesNotWriteFooter(t *testing.T) {
	m := layoutTestModel()
	m.width = 120
	m.err = "preview failed"
	res, cmd := m.Update(indexRefreshedMsg{
		err: fmt.Errorf("refresh interrupted: %w", context.Canceled), reloadPage: true,
	})
	if got := res.(modelState).footerView(); cmd != nil || strings.Contains(got, "refresh interrupted") || !strings.Contains(got, m.err) {
		t.Fatalf("canceled refresh changed the footer: %q", got)
	}
}

func TestCompletedRefreshClearsIndexing(t *testing.T) {
	m := modelState{indexing: true, reg: registry.New(), sourceList: newSourceList(nil)}
	res, _ := m.Update(indexRefreshedMsg{counts: map[string]int{}, updated: 3})
	if res.(modelState).indexing {
		t.Fatal("completed refresh msg must clear indexing")
	}
}

func TestRefreshReplacesDiscoveredProjectScope(t *testing.T) {
	m := modelState{reg: registry.New(), sourceList: newSourceList(nil),
		projectScope: util.ProjectScope{CWD: "/old", Root: "/old"}}
	want := util.ProjectScope{CWD: "/repo", Root: "/repo", Git: true, Worktrees: []string{"/repo", "/tmp/feature"}}
	res, _ := m.Update(indexRefreshedMsg{counts: map[string]int{}, project: &want})
	got := res.(modelState).projectScope
	if got.Root != want.Root || len(got.Worktrees) != 2 || got.Worktrees[1] != want.Worktrees[1] {
		t.Fatalf("project scope = %+v, want %+v", got, want)
	}
}

// A refresh rebuilds the source row, so a stale selection index must not point
// past the end of the new chips.
func TestRefreshKeepsSourceSelectionInRange(t *testing.T) {
	m := modelState{
		reg:        registry.New(),
		sources:    []sourceChip{{id: ""}, {id: "codex"}, {id: "pi"}},
		sourceList: newSourceList(nil),
		sourceIdx:  2,
	}
	res, _ := m.Update(indexRefreshedMsg{counts: map[string]int{}, updated: 1})
	got := res.(modelState)
	if got.sourceIdx >= len(got.sources) {
		t.Fatalf("sourceIdx %d out of range for %d chips", got.sourceIdx, len(got.sources))
	}
}

func TestContentCompletionRefreshesActiveSearch(t *testing.T) {
	m := modelState{searchQuery: "needle", reg: registry.New()}
	_, cmd := m.Update(contentIndexedMsg{})
	if cmd == nil {
		t.Fatal("content completion did not refresh active search")
	}
}
