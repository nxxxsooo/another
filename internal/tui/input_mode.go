package tui

import tea "github.com/charmbracelet/bubbletea"

type inputModeModel interface {
	tea.Model
	acceptsText() bool
}

// inputModeTUI keeps key normalization and input-source transitions on the
// same boundary. The browser and setup retain their own focus and key handling.
type inputModeTUI struct {
	inputModeModel
	sources *inputSources
	busy    bool
	pending bool
}

func runInputModeTUI(model inputModeModel, inputSourceMode string) (tea.Model, error) {
	sources := newInputSources(inputSourceMode)
	if sources != nil {
		defer sources.close()
	}
	wrapped := &inputModeTUI{inputModeModel: model, sources: sources}
	_, err := tea.NewProgram(wrapped, tea.WithAltScreen(), tea.WithReportFocus()).Run()
	return wrapped.inputModeModel, err
}

func (m *inputModeTUI) Init() tea.Cmd {
	return tea.Batch(m.inputModeModel.Init(), m.requestASCII())
}

func (m *inputModeTUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, done := msg.(inputSourceDoneMsg); done {
		m.busy = false
		return m, m.nextSwitch()
	}
	wasEditing := m.acceptsText()
	if key, ok := msg.(tea.KeyMsg); ok && !wasEditing {
		msg = normalizeCommandKey(key)
	}
	next, cmd := m.inputModeModel.Update(msg)
	m.inputModeModel = next.(inputModeModel)
	editing := m.acceptsText()
	// Entering a field leaves the layout alone. Reassert ASCII after editing
	// or when the terminal returns from another app or a suspend.
	if (wasEditing && !editing) || regainedTerminalFocus(msg) {
		return m, tea.Batch(cmd, m.requestASCII())
	}
	return m, cmd
}

func regainedTerminalFocus(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.FocusMsg, tea.ResumeMsg:
		return true
	}
	return false
}

func (m *inputModeTUI) requestASCII() tea.Cmd {
	if m.sources == nil {
		return nil
	}
	m.pending = true
	return m.nextSwitch()
}

func (m *inputModeTUI) nextSwitch() tea.Cmd {
	if m.busy || !m.pending {
		return nil
	}
	m.pending = false
	m.busy = true
	return m.sources.asciiCmd()
}

func (m modelState) acceptsText() bool {
	if m.searching {
		return true
	}
	if m.loading {
		return false
	}
	switch m.overlay {
	case overlayRename, overlayRelocate:
		return true
	case overlayBatchTitle:
		return m.batchModelEditing || (m.batchModelPicking && !m.batchModelLoading)
	default:
		return false
	}
}

func (m setupModel) acceptsText() bool {
	// Both the list filter and the custom model field accept printable keys.
	return m.page == setupPageModel && !m.modelLoading
}

var cjkCommandPunctuation = map[rune]rune{
	'、': '\\', '。': '.', '【': '[', '】': ']', '《': '<', '》': '>', '·': '`',
}

func normalizeCommandKey(key tea.KeyMsg) tea.KeyMsg {
	// Only a single keystroke can be a shortcut. Leave pasted text and
	// multi-rune IME commits intact.
	if key.Type != tea.KeyRunes || key.Paste || len(key.Runes) != 1 {
		return key
	}
	r := key.Runes[0]
	switch {
	case r >= '\uFF01' && r <= '\uFF5E':
		r -= '\uFEE0'
	case r == '\u3000':
		r = ' '
		key.Type = tea.KeySpace
	default:
		ascii, ok := cjkCommandPunctuation[r]
		if !ok {
			return key
		}
		r = ascii
	}
	key.Runes = []rune{r}
	return key
}
