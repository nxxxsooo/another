package tui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func TestNormalizeCommandKey(t *testing.T) {
	for r := '\uFF01'; r <= '\uFF5E'; r++ {
		if got := normalizeCommandKey(runeKey(r)).String(); got != string(r-'\uFEE0') {
			t.Errorf("normalize %q = %q", r, got)
		}
	}
	for input, want := range map[rune]string{
		'　': " ", '、': `\`, '。': ".", '【': "[", '】': "]",
		'《': "<", '》': ">", '·': "`", '中': "中", 'x': "x",
	} {
		if got := normalizeCommandKey(runeKey(input)).String(); got != want {
			t.Errorf("normalize %q = %q, want %q", input, got, want)
		}
	}
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("ｑ"), Paste: true},
		{Type: tea.KeyRunes, Runes: []rune("／？")},
		{Type: tea.KeyEsc},
	} {
		if got := normalizeCommandKey(key); got.String() != key.String() {
			t.Errorf("changed %q to %q", key, got)
		}
	}
	key := runeKey('ｘ')
	key.Alt = true
	if got := normalizeCommandKey(key); got.String() != "alt+x" || key.Runes[0] != 'ｘ' {
		t.Fatalf("normalization lost Alt or mutated the source key: got %q, original %q", got, key)
	}
}

func TestInputModeKeepsTextUntouchedWithoutHelper(t *testing.T) {
	m := &inputModeTUI{inputModeModel: layoutTestModel()}
	m.Update(runeKey('？'))
	if m.inputModeModel.(modelState).overlay != overlayHelp {
		t.Fatal("full-width help shortcut did not open help")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(runeKey('／'))
	for _, r := range "／？ｘ　中文" {
		m.Update(runeKey(r))
	}
	browser := m.inputModeModel.(modelState)
	if !browser.searching || browser.searchInput.Value() != "／？ｘ　中文" {
		t.Fatalf("search input did not preserve typed text: %q", browser.searchInput.Value())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(runeKey('ｒ'))
	for _, r := range "qｑ。" {
		m.Update(runeKey(r))
	}
	browser = m.inputModeModel.(modelState)
	if browser.overlay != overlayRename || !strings.HasSuffix(browser.renameInput.Value(), "qｑ。") {
		t.Fatalf("rename input did not preserve typed text: %q", browser.renameInput.Value())
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("rename did not dismiss on escape")
	}
	if m.busy || m.pending {
		t.Fatal("scheduled input-source work while switching was disabled")
	}
}

func TestInputModePreservesSetupModelFilterAndCustomInput(t *testing.T) {
	setup := setupModel{page: setupPageModel, modelOpts: []string{"model"}, modelInput: textinput.New()}
	m := &inputModeTUI{inputModeModel: setup}
	m.Update(runeKey('１'))
	filtered := m.inputModeModel.(setupModel)
	if filtered.modelFilter != "１" {
		t.Fatalf("setup filter changed typed text to %q", filtered.modelFilter)
	}
	filtered.modelCursor = filtered.customRow()
	m.inputModeModel = filtered
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(runeKey('：'))
	editing := m.inputModeModel.(setupModel)
	if !editing.modelTyping || editing.modelInput.Value() != "：" {
		t.Fatalf("custom model input changed typed text to %q", editing.modelInput.Value())
	}
}

type inputModeFixture struct{ editing bool }

func (m inputModeFixture) Init() tea.Cmd { return nil }
func (m inputModeFixture) View() string  { return "" }
func (m inputModeFixture) acceptsText() bool {
	return m.editing
}
func (m inputModeFixture) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "/":
			m.editing = true
		case "enter", "esc":
			m.editing = false
		}
	}
	return m, nil
}

const (
	fakeASCII = "com.apple.keylayout.US"
	fakeIME   = "com.example.pinyin"
)

type fakeInputSource struct {
	active string
	calls  []string
}

func (f *fakeInputSource) run(args ...string) (string, error) {
	call := strings.Join(args, " ")
	f.calls = append(f.calls, call)
	switch call {
	case "ascii":
		prev := f.active
		f.active = fakeASCII
		return prev, nil
	}
	if len(args) == 2 && args[0] == "restore" {
		f.active = args[1]
		return "", nil
	}
	return "", fmt.Errorf("unexpected helper call: %s", call)
}

func TestInputSourceLifecycle(t *testing.T) {
	fake := &fakeInputSource{active: fakeIME}
	source := &inputSources{run: fake.run}
	m := &inputModeTUI{inputModeModel: inputModeFixture{}, sources: source}
	start := m.Init()
	if len(fake.calls) != 0 {
		t.Fatal("helper blocked Init")
	}
	runSwitch := func(cmd tea.Cmd, want string) {
		t.Helper()
		if cmd == nil {
			t.Fatal("missing switch command")
		}
		if _, next := m.Update(cmd()); next != nil || fake.active != want {
			t.Fatalf("active source = %q, want %q (unexpected follow-up: %v)", fake.active, want, next != nil)
		}
	}
	runSwitch(start, fakeASCII)
	_, enter := m.Update(runeKey('／'))
	if enter != nil || fake.active != fakeASCII {
		t.Fatal("entering a text field should leave the input source alone")
	}
	fake.active = fakeIME // user manually selected the IME in the field
	_, leave := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runSwitch(leave, fakeASCII)
	source.close()
	if fake.active != fakeIME {
		t.Fatalf("exit source = %q, want %q", fake.active, fakeIME)
	}
	source.close()
	want := []string{"ascii", "ascii", "restore " + fakeIME}
	if !slices.Equal(fake.calls, want) {
		t.Fatalf("helper calls = %v, want %v", fake.calls, want)
	}
}

func TestInputSourceExitKeepsStartupSource(t *testing.T) {
	fake := &fakeInputSource{active: fakeASCII}
	source := &inputSources{run: fake.run}
	source.asciiCmd()()
	fake.active = fakeIME
	source.asciiCmd()()
	fake.active = fakeIME
	late := source.asciiCmd()
	source.close()
	late()
	want := []string{"ascii", "ascii", "restore " + fakeASCII}
	if fake.active != fakeASCII || !slices.Equal(fake.calls, want) {
		t.Fatalf("active = %q, calls = %v; want %q, %v", fake.active, fake.calls, fakeASCII, want)
	}
}

func TestInputSourceFocusAndPendingTransitions(t *testing.T) {
	fake := &fakeInputSource{active: fakeIME}
	source := &inputSources{run: fake.run}
	m := &inputModeTUI{inputModeModel: inputModeFixture{}, sources: source}
	start := m.Init()
	_, enter := m.Update(runeKey('/'))
	_, leave := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if enter != nil || leave != nil {
		t.Fatal("overlapping switches were dispatched before the first completed")
	}
	_, pending := m.Update(start())
	if pending == nil {
		t.Fatal("final command mode switch was lost")
	}
	m.Update(pending())
	m.Update(runeKey('/'))
	fake.active = fakeIME // a different app switched sources while editing
	_, focus := m.Update(tea.FocusMsg{})
	m.Update(focus())
	if fake.active != fakeASCII {
		t.Fatalf("terminal focus did not reassert ASCII: %q", fake.active)
	}
}

func TestInputSourceConfig(t *testing.T) {
	if newInputSources("off") != nil {
		t.Fatal("off should disable input-source switching")
	}
	for _, mode := range []string{"", "auto"} {
		if (newInputSources(mode) != nil) != (runtime.GOOS == "darwin") {
			t.Fatalf("mode %q should enable switching only on macOS", mode)
		}
	}
}

func TestInputSourceSkipsLaterSwitchesWhenStartupSourceIsUnknown(t *testing.T) {
	var calls int
	source := &inputSources{run: func(args ...string) (string, error) {
		calls++
		return "", fmt.Errorf("osascript unavailable")
	}}
	source.asciiCmd()()
	source.asciiCmd()()
	source.close()
	if calls != 1 {
		t.Fatalf("ran %d commands, want one startup attempt and no restore", calls)
	}
}
