package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/i18n"
	"github.com/nxxxsooo/another/internal/integrations"
)

func TestClaudeTitleRowTogglesSeparatelyFromRecall(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["claude-code"] = true
	path := filepath.Join(t.TempDir(), "settings.json")
	m.plugins = []SetupPlugin{
		{Integration: integrations.ClaudeCode, Provider: "claude-code", Supported: true, Dir: path, State: integrations.StateMissing},
		{Integration: integrations.ClaudeCodeRecall, Provider: "claude-code", Supported: true, State: integrations.StateCurrent},
	}
	if m.wantsPlugin(integrations.ClaudeCode) {
		t.Fatal("Claude title hook should start off")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.ClaudeCode) || m.pluginTouched[integrations.ClaudeCodeRecall] {
		t.Fatal("1 should toggle only the Claude title hook")
	}
	rows := ansi.Strip(m.pluginRows(160, false))
	for _, want := range []string{txt.setupPluginLabelClaude, txt.setupRecallLabelClaude, "settings.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

// pluginFixture is the title page with OpenCode 2 managed and an adapter
// available to install into it.
func pluginFixture(state integrations.State) setupModel {
	m := setupFixture()
	m.page = setupPageTitle
	m.selected["opencode2"] = true
	m.titleOpts = []titleOption{{name: "Off"}, {id: "pi", name: "pi"}}
	m.plugins = []SetupPlugin{{
		Integration: integrations.OpenCode2,
		Provider:    "opencode2",
		Supported:   true,
		Dir:         "/tmp/opencode2/plugins/another-title-policy",
		State:       state,
	}}
	m.pluginWanted = map[string]bool{}
	m.pluginTouched = map[string]bool{}
	m.pluginConsented = map[string]bool{}
	return m
}

// bothPluginsFixture is the same page for someone who manages OpenCode 2 and
// Pi: two rows, each with its own agent, directory, and answer.
func bothPluginsFixture(o2, pi integrations.State) setupModel {
	m := pluginFixture(o2)
	m.plugins = append(m.plugins, SetupPlugin{
		Integration: integrations.Pi,
		Provider:    "pi",
		Supported:   true,
		Dir:         "/tmp/pi/agent/extensions/another-title-policy",
		State:       pi,
	})
	return m
}

// The agy row follows the same rules as the other two: it exists only for
// someone who manages agy, starts off, and names the shared file it edits.
func agyPluginFixture(state integrations.State) setupModel {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["agy"] = true
	m.plugins = []SetupPlugin{{
		Integration: integrations.Agy,
		Provider:    "agy",
		Supported:   true,
		Dir:         "/tmp/agy/config/hooks.json",
		State:       state,
	}}
	return m
}

func TestAgyPluginRowTogglesAndNamesItsFile(t *testing.T) {
	m := agyPluginFixture(integrations.StateMissing)
	if m.wantsPlugin(integrations.Agy) {
		t.Fatal("the agy hook was going to be installed unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.Agy) {
		t.Fatal("1 did not turn the agy hook on")
	}
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{txt.setupPluginLabelAgy, "/tmp/agy/config/hooks.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

// The qwen row follows the same rules: it exists only for someone who manages
// qwen, starts off, and names the settings.json file it edits.
func qwenPluginFixture(state integrations.State) setupModel {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["qwen"] = true
	m.plugins = []SetupPlugin{{
		Integration: integrations.Qwen,
		Provider:    "qwen",
		Supported:   true,
		Dir:         "/tmp/qwen/settings.json",
		State:       state,
	}}
	return m
}

func TestQwenPluginRowTogglesAndNamesItsFile(t *testing.T) {
	m := qwenPluginFixture(integrations.StateMissing)
	if m.wantsPlugin(integrations.Qwen) {
		t.Fatal("the qwen hook was going to be installed unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.Qwen) {
		t.Fatal("1 did not turn the qwen hook on")
	}
	rows := ansi.Strip(m.pluginRows(72, false))
	for _, want := range []string{txt.setupPluginLabelQwen, "/tmp/qwen/settings.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

func TestCrushPluginRowTogglesAndNamesItsFile(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["crush"] = true
	path := filepath.Join(t.TempDir(), "crush.json")
	m.plugins = []SetupPlugin{{
		Integration: integrations.Crush,
		Provider:    "crush",
		Supported:   true,
		Dir:         path,
		State:       integrations.StateMissing,
	}}
	if m.wantsPlugin(integrations.Crush) {
		t.Fatal("the crush hook was going to be installed unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.Crush) {
		t.Fatal("1 did not turn the crush hook on")
	}
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{txt.setupPluginLabelCrush, "crush.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

func TestOMPPluginRowTogglesAndNamesItsDir(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["omp"] = true
	dir := filepath.Join(t.TempDir(), "extensions", "another-title-policy")
	m.plugins = []SetupPlugin{{
		Integration: integrations.OMP,
		Provider:    "omp",
		Supported:   true,
		Dir:         dir,
		State:       integrations.StateMissing,
	}}
	if m.wantsPlugin(integrations.OMP) {
		t.Fatal("the omp extension was going to be installed unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.OMP) {
		t.Fatal("1 did not turn the omp extension on")
	}
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{txt.setupPluginLabelOMP, "another-title-policy"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

func TestGrokPluginRowTogglesAndNamesItsFile(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["grok"] = true
	path := filepath.Join(t.TempDir(), "another-title-policy.json")
	m.plugins = []SetupPlugin{{
		Integration: integrations.Grok,
		Provider:    "grok",
		Supported:   true,
		Dir:         path,
		State:       integrations.StateMissing,
	}}
	if m.wantsPlugin(integrations.Grok) {
		t.Fatal("the grok hook was going to be installed unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.Grok) {
		t.Fatal("1 did not turn the grok hook on")
	}
	for _, text := range []uiText{englishText, chineseText} {
		if text.setupPluginLabelGrok == "" {
			t.Fatal("grok row has no label")
		}
	}
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{txt.setupPluginLabelGrok, "another-title-policy.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

// A recall row is an opt-in like any other: off until pressed, named for what
// it does, and saved under its own consent.
func TestRecallRowStartsOffAndSavesItsOwnConsent(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	m.selected["claude-code"] = true
	m.plugins = []SetupPlugin{{
		Integration: integrations.ClaudeCodeRecall,
		Provider:    "claude-code",
		Supported:   true,
		Dir:         "/tmp/home/.claude.json",
		State:       integrations.StateMissing,
	}}
	if m.wantsPlugin(integrations.ClaudeCodeRecall) {
		t.Fatal("the MCP server was going to be registered unasked")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.ClaudeCodeRecall) {
		t.Fatal("1 did not turn the recall row on")
	}
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{txt.setupRecallLabelClaude, "/tmp/home/.claude.json"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
	adapter, ok := integrations.Find(integrations.ClaudeCodeRecall)
	if !ok {
		t.Fatal("setup cannot find the recall adapter")
	}
	var saved config.Integrations
	*adapter.Consent(&saved) = true
	if !saved.ClaudeCodeRecall || saved.OpenCode2TitlePolicy {
		t.Fatalf("consent landed in the wrong field: %+v", saved)
	}
}

// Writing into another agent's configuration directory is not something
// detection alone may authorise, so a row starts off and stays off until
// someone turns it on.
func TestPluginRowStartsOffAndTogglesOn(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	if m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("a plugin nobody asked for was going to be installed")
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("1 did not turn the plugin on")
	}
	next, _ = m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	if next.(setupModel).wantsPlugin(integrations.OpenCode2) {
		t.Fatal("1 did not turn the plugin back off")
	}
}

// Each row is switched by the digit it prints, and the digits follow the rows
// that are actually on the page: one key must never reach the other agent's
// configuration directory.
func TestNumberKeysToggleTheRowTheyName(t *testing.T) {
	m := bothPluginsFixture(integrations.StateMissing, integrations.StateMissing)
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.Pi) {
		t.Fatal("2 did not turn the Pi extension on")
	}
	if m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("2 also turned on the row it does not name")
	}
	next, _ = m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(setupModel)
	if !m.wantsPlugin(integrations.OpenCode2) || !m.wantsPlugin(integrations.Pi) {
		t.Fatal("the two rows do not hold answers of their own")
	}
	// A digit past the last row is not a row, and must not wrap onto one.
	next, _ = m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	if got := next.(setupModel); !got.wantsPlugin(integrations.OpenCode2) || !got.wantsPlugin(integrations.Pi) {
		t.Fatal("a digit with no row behind it changed an answer")
	}
}

// The numbering is positional, so dropping the first agent moves the second
// adapter onto key 1 rather than leaving a hole.
func TestNumberKeysFollowTheVisibleRows(t *testing.T) {
	m := bothPluginsFixture(integrations.StateMissing, integrations.StateMissing)
	m.selected["opencode2"] = false
	if rows := m.visiblePlugins(); len(rows) != 1 || rows[0].Integration != integrations.Pi {
		t.Fatalf("visible rows = %+v, want only Pi", rows)
	}
	next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	if !next.(setupModel).wantsPlugin(integrations.Pi) {
		t.Fatal("1 did not reach the only row on the page")
	}
	if row := ansi.Strip(next.(setupModel).pluginRows(72, false)); !strings.Contains(row, txt.setupPluginLabelPi) {
		t.Fatalf("rows = %q, want the Pi row named", row)
	}
}

// A row belongs to the agent it writes into: an OpenCode 2 this configuration
// does not manage is not asked about.
func TestPluginRowFollowsTheAgentSelection(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.selected["opencode2"] = false
	if m.pluginVisible(integrations.OpenCode2) {
		t.Fatal("setup offered a plugin for an agent it does not manage")
	}
	m.pluginWanted[integrations.OpenCode2] = true
	if m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("an unmanaged agent still had a plugin installed")
	}
}

// Finding the plugin means asking OpenCode 2 where its configuration lives,
// which can start a stopped service. The page draws first and fills each row
// in when its own answer arrives.
func TestPluginRowWaitsForTheLookup(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.plugins = []SetupPlugin{{Integration: integrations.OpenCode2, Provider: "opencode2", Supported: true}}
	if m.plugin(integrations.OpenCode2).Known() || m.pluginToggleable(integrations.OpenCode2) {
		t.Fatal("the row was a choice before another knew what was installed")
	}
	if row := ansi.Strip(m.pluginRows(72, false)); !strings.Contains(row, txt.setupPluginChecking) {
		t.Fatalf("row = %q, want it to say the lookup is running", row)
	}
	next, _ := m.Update(pluginStatusMsg{plugin: SetupPlugin{
		Integration: integrations.OpenCode2, Provider: "opencode2",
		Supported: true, Dir: "/tmp/o2", State: integrations.StateCurrent,
	}})
	m = next.(setupModel)
	if !m.pluginToggleable(integrations.OpenCode2) || !m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("an installed plugin did not open the row when the lookup landed")
	}
}

// One adapter's lookup must not overwrite another's row, because the two
// arrive separately and out of order.
func TestLookupsLandOnTheirOwnRow(t *testing.T) {
	m := bothPluginsFixture(integrations.StateMissing, integrations.StateMissing)
	next, _ := m.Update(pluginStatusMsg{plugin: SetupPlugin{
		Integration: integrations.Pi, Provider: "pi",
		Supported: true, Dir: "/tmp/pi", State: integrations.StateCurrent,
	}})
	m = next.(setupModel)
	if m.plugin(integrations.Pi).State != integrations.StateCurrent {
		t.Fatal("the Pi lookup did not land on the Pi row")
	}
	if got := m.plugin(integrations.OpenCode2).State; got != integrations.StateMissing {
		t.Fatalf("OpenCode 2 row = %q, want the answer it already had", got)
	}
	if !m.wantsPlugin(integrations.Pi) || m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("a lookup opened a row it was not about")
	}
}

// Saving before the lookup lands must not withdraw a choice made earlier: the
// page could not offer the row yet, so it has no answer of its own to save.
func TestSlowLookupKeepsTheSavedChoice(t *testing.T) {
	m := pluginFixture(integrations.StateMissing)
	m.plugins = []SetupPlugin{{Integration: integrations.OpenCode2, Provider: "opencode2", Supported: true}}
	m.pluginConsented[integrations.OpenCode2] = true
	if !m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("saving during the lookup dropped the plugin another already maintains")
	}
	// The same holds while something another did not write is in the way: it
	// cannot act, and forgetting the intent would silently orphan the plugin.
	m.plugins = []SetupPlugin{{
		Integration: integrations.OpenCode2, Provider: "opencode2",
		Supported: true, Dir: "/tmp/o2", State: integrations.StateForeign,
	}}
	if !m.wantsPlugin(integrations.OpenCode2) {
		t.Fatal("a blocked directory withdrew a choice the person had made")
	}
}

// Files another did not write are reported, never claimed from this page.
func TestPluginRowWillNotOverwriteForeignFiles(t *testing.T) {
	for _, state := range []integrations.State{integrations.StateForeign, integrations.StateModified} {
		m := pluginFixture(state)
		m.pluginWanted[integrations.OpenCode2] = true
		if m.pluginToggleable(integrations.OpenCode2) || m.wantsPlugin(integrations.OpenCode2) {
			t.Fatalf("state %q was treated as another's to overwrite", state)
		}
		if !strings.Contains(ansi.Strip(m.pluginRows(72, false)), "/tmp/opencode2") {
			t.Fatalf("state %q hid where the files are", state)
		}
	}
}

// The page must still say where another would write, because that is the only
// place a person sees it before it happens.
func TestPluginRowNamesTheDirectory(t *testing.T) {
	m := bothPluginsFixture(integrations.StateMissing, integrations.StateMissing)
	rows := ansi.Strip(m.pluginRows(120, false))
	for _, want := range []string{
		"/tmp/opencode2/plugins/another-title-policy",
		"/tmp/pi/agent/extensions/another-title-policy",
		txt.setupPluginLabel,
		txt.setupPluginLabelPi,
	} {
		if !strings.Contains(rows, want) {
			t.Fatalf("rows = %q, want %q", rows, want)
		}
	}
}

// The rows cost lines the title page did not previously spend, and the panel is
// centred: one line too many and every later frame lands lower than the one
// before it. Two adapters cost twice as many, which is where a short terminal
// notices.
func TestTitlePageWithPluginRowStaysInsideTheTerminal(t *testing.T) {
	states := []integrations.State{integrations.StateMissing, integrations.StateCurrent, integrations.StateForeign}
	for _, state := range states {
		for h := 20; h <= 40; h++ {
			for _, w := range []int{48, 60, 80, 120, 200} {
				for _, m := range []setupModel{pluginFixture(state), bothPluginsFixture(state, state)} {
					m.width, m.height = w, h
					if got := lipgloss.Height(m.View()); got > h {
						t.Fatalf("state %q at %dx%d with %d rows: title page renders %d lines",
							state, w, h, len(m.plugins), got)
					}
					// The same page with no agent able to suggest a title
					// still carries the rows, because those agents name
					// sessions themselves.
					m.titleOpts = m.titleOpts[:1]
					if got := lipgloss.Height(m.View()); got > h {
						t.Fatalf("state %q at %dx%d with %d rows: title page without agents renders %d lines",
							state, w, h, len(m.plugins), got)
					}
				}
			}
		}
	}
}

func integrationTableFixture() setupModel {
	m := pluginFixture(integrations.StateMissing)
	m.titleOpts = []titleOption{
		{name: txt.setupTitleOff}, {id: "opencode", name: "OpenCode", command: "opencode"},
		{id: "claude-code", name: "Claude Code", command: "claude"},
	}
	m.titleCursor = 1
	m.plugins = nil
	for _, a := range integrations.Adapters() {
		m.selected[a.Provider] = true
		state := integrations.StateCurrent
		if a.ID == integrations.ClaudeCode {
			state = integrations.StateOutdated
		}
		p := SetupPlugin{Integration: a.ID, Provider: a.Provider, Supported: true, State: state,
			Dir: filepath.Join("agents", a.Provider, "settings.json")}
		m.plugins = append(m.plugins, p)
		m.pluginWanted[a.ID] = pluginDefault(p, false)
	}
	return m
}

func TestEveryPluginRowHasAWorkingKey(t *testing.T) {
	m := integrationTableFixture()
	for i, p := range m.plugins {
		before := m.wantsPlugin(p.Integration)
		next, _ := m.updateTitlePage(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pluginKeys[i : i+1])})
		m = next.(setupModel)
		if m.wantsPlugin(p.Integration) == before {
			t.Fatalf("%q did not toggle row %d (%s)", pluginKeys[i:i+1], i+1, p.Integration)
		}
	}
}

func TestSetupIntegrationTableAlignment(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { applyLanguage(previous) })
	for _, lang := range []string{"en", "zh"} {
		SetLanguage(lang)
		for _, tc := range []struct {
			w, h int
			path bool
		}{
			{120, 40, true}, {100, 40, true}, {80, 40, true},
			{48, 42, true}, {80, 20, false}, {48, 20, false},
		} {
			t.Run(fmt.Sprintf("%s/%dx%d", lang, tc.w, tc.h), func(t *testing.T) {
				m := integrationTableFixture()
				m.width, m.height = tc.w, tc.h
				view := ansi.Strip(m.View())
				if got := lipgloss.Height(view); got > tc.h {
					t.Fatalf("rendered %d lines in a %d-line terminal:\n%s", got, tc.h, view)
				}
				column := -1
				rows := 0
				for _, line := range strings.Split(view, "\n") {
					if ansi.StringWidth(line) > tc.w {
						t.Fatalf("line exceeds %d cells: %q", tc.w, line)
					}
					if !strings.Contains(line, "│") {
						continue
					}
					if prefix, _, ok := strings.Cut(line, txt.setupPluginState); ok && column < 0 {
						column = ansi.StringWidth(prefix)
					}
					if !strings.Contains(line, "●") {
						continue
					}
					rows++
					if key := strings.TrimSpace(strings.Split(line, "│")[1]); !strings.HasPrefix(key, pluginKeys[rows-1:rows]+" ") {
						t.Fatalf("row %d lost its toggle key: %q", rows, line)
					}
					state, _ := pluginState(m.plugins[rows-1].State)
					prefix, _, ok := strings.Cut(line, state)
					if !ok || ansi.StringWidth(prefix) != column {
						t.Fatalf("row %d: state %q should start in column %d: %q", rows, state, column, line)
					}
				}
				if rows != len(m.plugins) || !strings.Contains(view, txt.setupPluginSaveHint) {
					t.Fatalf("table lost an adapter or its update hint:\n%s", view)
				}
				if path := strings.Contains(view, "settings.json"); path != tc.path {
					t.Fatalf("path visibility = %v, want %v:\n%s", path, tc.path, view)
				}
				if tc.w >= 100 && tc.path && !strings.Contains(view, txt.setupPluginPath) {
					t.Fatalf("wide window should have a path column:\n%s", view)
				}
				if tc.w == 48 && tc.path && !strings.Contains(view, "…") {
					t.Fatalf("narrow window should shorten labels or paths:\n%s", view)
				}
				t.Logf("\n%s", view)
				m.titleOpts = m.titleOpts[:1]
				if got := lipgloss.Height(m.View()); got > tc.h {
					t.Fatalf("page without title agents rendered %d lines in %d", got, tc.h)
				}
			})
		}
	}
}

func TestSetupIntegrationActionUsesSaveChoice(t *testing.T) {
	for _, consent := range []bool{false, true} {
		m := pluginFixture(integrations.StateOutdated)
		p := m.plugins[0]
		m.pluginConsented[p.Integration] = consent
		m.pluginWanted[p.Integration] = pluginDefault(p, consent)
		if got := m.pluginActionHint(m.plugins); got != txt.setupPluginSaveHint {
			t.Fatalf("outdated adapter with saved consent %t should default to enabled: %q", consent, got)
		}
		m = m.togglePlugin(0)
		if got := m.pluginActionHint(m.plugins); got != txt.setupPluginEnableHint {
			t.Fatalf("disabled update hint = %q", got)
		}
	}
	m := pluginFixture(integrations.StateModified)
	if got := m.pluginActionHint(m.plugins); got != txt.setupPluginReviewHint {
		t.Fatalf("edited adapter hint = %q", got)
	}
	for _, state := range []integrations.State{integrations.StateOutdated, integrations.StateModified, integrations.StateAdoptable} {
		if _, style := pluginState(state); style.GetForeground() != twinTheme.warning {
			t.Fatalf("%s is missing its warning colour", state)
		}
	}
}
