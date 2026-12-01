package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/registry"
	"github.com/nxxxsooo/another/internal/util"
)

// markStatus describes the batch selection, and yields the status line back to
// ordinary messages once nothing is marked.
func (m modelState) markStatus() string {
	if len(m.marked) == 0 {
		return ""
	}
	return mutedStyle.Render(fmt.Sprintf(txt.markedFmt, len(m.marked)))
}

// The band is how wide the browser draws itself, however wide the terminal is.
// Every column on a session row is bounded except the title, which takes
// whatever is left and then pads it — so on an ultrawide terminal the row
// became a title on the left, a path on the right, and a hundred and thirty
// cells of nothing between them.
//
// Up to contentBandFloor the browser is the terminal, which is every ordinary
// window and the layout that was already reviewed there. Past it the band
// takes contentBandPercent of the width instead of all of it: a proportion
// keeps the browser growing with the screen — a wider terminal is still a
// wider list — while handing the rest back as margin. A fixed cap would stop
// growing entirely and make a 300-column terminal show exactly what a
// 133-column one does.
//
// The band is centred, so the cells it gives up become margin on both sides,
// which reads as space around a panel rather than as a gap torn open inside
// every record.
var (
	contentBandFloor   = 132
	contentBandPercent = 80
)

// bandWidth is the width every rendered thing is measured against. It is what
// m.width used to mean everywhere below; m.width itself stays the terminal,
// and is still what decides whether the terminal is too small at all.
func (m modelState) bandWidth() int {
	width := max(1, m.width)
	if width <= contentBandFloor {
		return width
	}
	// The proportion is what the terminal offers; naturalRowWidth is what the
	// columns can still use. The browser stops growing at the point where more
	// width would only be padding, so a 400-column terminal shows a full row
	// and a wide margin rather than a stretched one.
	return min(max(contentBandFloor, width*contentBandPercent/100), max(contentBandFloor, naturalRowWidth()))
}

// narrowBand reports whether the browser is laid out for a phone-width
// terminal; see narrowBandWidth.
func (m modelState) narrowBand() bool { return m.bandWidth() < narrowBandWidth }

// narrowList is a narrow band tall enough to spend a footer line on the
// selected title. It depends on the size alone: a footer whose height followed
// the overlay or the cursor would resize the list without a relayout, and cut
// off its bottom row. A short terminal needs that line for its modals.
func (m modelState) narrowList() bool { return m.narrowBand() && m.height >= 16 }

// bandLeft is the left margin that centres the band. Odd leftovers go to the
// right, which is where a truncation would already have taken them.
func (m modelState) bandLeft() int { return max(0, (m.width-m.bandWidth())/2) }

func (m *modelState) layout() {
	if m.width < 40 || m.height < 12 {
		return
	}
	width := m.bandWidth()
	m.searchInput.Width = max(8, width-4)
	m.renameInput.Width = max(18, min(60, width-20))
	// A path is longer than the box that holds it, so the field scrolls
	// rather than widening the modal past the terminal. bubbles recomputes
	// that scrolling window only when the cursor moves, so a width set after
	// the value was filled in would render the whole path and tear the modal
	// open until the next keystroke.
	m.relocateInput.Width = max(18, min(60, width-20))
	m.relocateInput.SetCursor(m.relocateInput.Position())
	m.batchModelInput.Width = max(12, min(40, width-24))
	frameW, frameH := paneStyle.GetHorizontalFrameSize(), paneStyle.GetVerticalFrameSize()
	headerH := lipgloss.Height(m.headerView())
	footerH := lipgloss.Height(m.footerView())
	paneOuterH := max(frameH+1, m.height-headerH-footerH)
	contentH := max(1, paneOuterH-frameH)
	// A short terminal spends every line on sessions; a tall one can afford
	// the blank line that keeps fifty rows from reading as one block.
	m.sessionSpacing = 0
	if width >= 80 && contentH >= 14 {
		m.sessionSpacing = 1
	}
	m.applySessionDelegate()
	m.sessions.SetSize(max(1, width-frameW), contentH)

	modalInnerW := modalInnerWidth(width)
	modalListH := max(1, min(10, max(1, contentH-8)))
	m.sourceList.SetSize(modalInnerW, min(len(m.sourceList.Items()), modalListH))
	// historyList is built in run(); a model assembled directly (tests) may
	// leave it zero, and sizing a zero list panics.
	if len(m.historyList.Items()) > 0 {
		m.historyList.SetSize(modalInnerW, min(len(m.historyList.Items()), modalListH))
	}
	// The target box is the one modal with a width of its own, and lipgloss
	// counts padding inside it. Sizing the list to the box would let a row wrap
	// and make the modal a line taller than the pane it sits in.
	m.targets.SetSize(max(1, targetModalWidth(width)-modalStyle.GetHorizontalPadding()),
		min(len(m.targets.Items()), modalListH))

	previewH := max(3, contentH-4)
	m.preview.Width = max(10, width-modalStyle.GetHorizontalFrameSize())
	m.preview.Height = previewH
	y := m.preview.YOffset
	m.preview.SetContent(ansi.Hardwrap(m.previewContent, max(1, m.preview.Width), false))
	m.preview.SetYOffset(y)
}

func modalInnerWidth(width int) int {
	return max(24, min(56, width-12)-modalStyle.GetHorizontalFrameSize())
}

// targetModalWidth keeps the box and the list inside it on one number: the
// picker names agents, so it never needs to be as wide as the source drawer.
func targetModalWidth(width int) int { return min(40, modalInnerWidth(width)) }

// modalSubtitle is the explanatory line under a modal's title. It disappears
// on a short terminal: the title and the control are what the modal is for,
// and a sentence that pushes the box past the bottom of the screen has taken
// the modal away to explain it. The length of that sentence depends on the
// language, so the decision is made on the height available, not on the words.
func (m modelState) modalSubtitle(text string) string {
	if m.height < 16 {
		return ""
	}
	return "\n" + mutedStyle.Render(text)
}

// textModalWidth bounds a modal whose content is prose. Sentence length is a
// property of the language, not of the layout, so a box sized by its text
// grows past the terminal in one language and not the other; past it, the
// right border is cut off and the modal stops looking like a modal. Bounding
// it instead makes the sentence wrap, which is what a sentence should do.
//
// The number is what lipgloss Width() means — content plus padding, without
// the border — while modalInnerWidth is the text area inside it.
func textModalWidth(width int) int {
	return modalInnerWidth(width) + modalStyle.GetHorizontalPadding()
}

func (m modelState) View() string {
	if m.width < 40 || m.height < 12 {
		return ansi.Truncate("Terminal too small — resize to at least 40x12", max(1, m.width), "")
	}
	width := m.bandWidth()
	header := m.headerView()
	footer := m.footerView()
	frameH := paneStyle.GetVerticalFrameSize()
	paneOuterH := max(frameH+1, m.height-lipgloss.Height(header)-lipgloss.Height(footer))
	contentH := max(1, paneOuterH-frameH)
	// lipgloss Width() covers content plus padding; the border adds two more
	// columns on top. Passing the full frame size here would shrink the content
	// area below the list width and wrap every row.
	paneW := max(1, width-paneStyle.GetHorizontalBorderSize())
	listView := m.sessions.View()
	if len(m.sessions.Items()) == 0 && !m.loading {
		listView = m.emptySessionsView()
	}
	pane := paneStyle.
		Width(paneW).Height(contentH).
		MaxWidth(width).MaxHeight(contentH + frameH).
		Render(listView)

	switch m.overlay {
	case overlaySource:
		box := sourceModalStyle.Render(accentStyle.Render(txt.sourceModalTitle) + m.modalSubtitle(txt.sourceModalHint) + "\n\n" + m.sourceList.View())
		pane = overlay(pane, box, width)
	case overlayTarget:
		hint := txt.targetModalHint
		if len(m.migrateBatch) > 0 {
			hint = fmt.Sprintf(txt.migrateBatchHintFmt, len(m.migrateBatch))
		}
		box := targetModalStyle.Width(targetModalWidth(width)).Render(okStyle.Render(txt.targetModalTitle) + m.modalSubtitle(hint) + "\n\n" + m.targets.View())
		pane = overlay(pane, box, width)
	case overlayPreview:
		box := modalStyle.Render(m.preview.View())
		pane = overlay(pane, box, width)
	case overlayDelete:
		box := modalStyle.Width(textModalWidth(width)).Render(m.deleteView())
		pane = overlay(pane, box, width)
	case overlayRename:
		box := modalStyle.Width(textModalWidth(width)).Render(titleStyle.Render(txt.renameModalTitle) +
			m.modalSubtitle(txt.renameModalHint) + "\n\n" + m.renameInput.View() +
			m.suggestionLine())
		pane = overlay(pane, box, width)
	case overlayRelocate:
		box := modalStyle.Width(textModalWidth(width)).Render(m.relocateView())
		pane = overlay(pane, box, width)
	case overlayBatchTitle:
		box := modalStyle.Render(m.batchView())
		pane = overlay(pane, box, width)
	case overlayHelp:
		box := modalStyle.Width(m.helpModalWidth()).Render(m.helpModalView())
		pane = overlay(pane, box, width)
	case overlayHistory:
		box := sourceModalStyle.Render(accentStyle.Render(txt.historyModalTitle) + m.modalSubtitle(txt.historyModalHint) + "\n\n" + m.historyList.View())
		pane = overlay(pane, box, width)
	}
	return centerBlock(lipgloss.JoinVertical(lipgloss.Left, header, pane, footer), m.bandLeft(), m.width)
}

// centerBlock puts a rendered block at column left and pads the row out to the
// full terminal width. The margins are plain spaces carrying no style, so the
// terminal's own backdrop shows through them — and writing the whole row means
// a resize repaints the cells the band used to occupy instead of leaving the
// previous frame's border standing in them.
func centerBlock(block string, left, total int) string {
	if left <= 0 && total <= 0 {
		return block
	}
	lines := strings.Split(block, "\n")
	pad := strings.Repeat(" ", max(0, left))
	for i, line := range lines {
		line = pad + line
		lines[i] = line + strings.Repeat(" ", max(0, total-ansi.StringWidth(line)))
	}
	return strings.Join(lines, "\n")
}

// overlay centres a box over the existing pane. Cutting each covered row with
// the ANSI-aware helper keeps the session context visible on both sides while
// replacing only the cells occupied by the modal itself.
func overlay(background, box string, width int) string {
	bgLines := strings.Split(background, "\n")
	boxLines := strings.Split(box, "\n")
	if len(boxLines) > len(bgLines) {
		return box
	}
	boxW := 0
	for _, line := range boxLines {
		boxW = max(boxW, ansi.StringWidth(line))
	}
	boxW = min(boxW, width)
	x := max(0, (width-boxW)/2)
	y := max(0, (len(bgLines)-len(boxLines))/2)
	for i, boxLine := range boxLines {
		row := y + i
		if row >= len(bgLines) {
			break
		}
		boxLine = fitLeft(boxLine, boxW)
		// ansi.Cut cannot split a double-width character, so a cut that lands
		// inside one comes back a cell short or a cell long. Left uncorrected
		// that shifts the modal and every background cell after it, and the
		// row tears — visibly at some terminal widths and not others, because
		// the width decides whether the cut lands mid-character at all.
		left := fitLeft(ansi.Cut(bgLines[row], 0, x), x)
		right := cutRight(bgLines[row], x+boxW, width)
		bgLines[row] = left + boxLine + right
	}
	return strings.Join(bgLines, "\n")
}

// fitLeft returns s in exactly cells columns, keeping its start. The padding
// goes where the lost half-character was: at the end.
func fitLeft(s string, cells int) string {
	if cells <= 0 {
		return ""
	}
	if w := ansi.StringWidth(s); w > cells {
		s = ansi.Truncate(s, cells, "")
	}
	return s + strings.Repeat(" ", max(0, cells-ansi.StringWidth(s)))
}

// cutRight returns columns from..to of line in exactly to-from columns. When
// the cut starts inside a double-width character ansi.Cut keeps the whole of
// it and hands back one column too many, so the slice is taken one column
// later and the character's lost half becomes padding. Padding on the left is
// what keeps the rest of the row in the columns it was drawn in.
func cutRight(line string, from, to int) string {
	cells := to - from
	if cells <= 0 {
		return ""
	}
	s := ansi.Cut(line, from, to)
	if ansi.StringWidth(s) > cells {
		s = ansi.Cut(line, from+1, to)
	}
	if w := ansi.StringWidth(s); w > cells {
		return fitLeft(s, cells)
	}
	return strings.Repeat(" ", max(0, cells-ansi.StringWidth(s))) + s
}

// suggestionLine keeps a normal suggestion on one row. Diagnostics wrap so a
// command name and exit status do not crowd the useful stderr out of the box.
func (m modelState) suggestionLine() string {
	inner := modalInnerWidth(m.bandWidth())
	var line string
	switch {
	case m.suggesting:
		// The same spinner the batch draws: one session or fifty, waiting on
		// an agent looks the same, and a still line reads as a hang.
		line = m.spinner.View() + " " + mutedStyle.Render(txt.suggestionLoading)
	case m.suggestion != "":
		line = okStyle.Render(txt.suggestionPrefix) + m.suggestion + mutedStyle.Render(txt.suggestionAccept)
	case m.suggestErr != "":
		maxLines := 3
		if m.height < 16 {
			maxLines = 2
		}
		lines := strings.SplitN(ansi.Wrap(txt.suggestionFailed+m.suggestErr, inner, ""), "\n", maxLines+1)
		if len(lines) > maxLines {
			lines = lines[:maxLines]
			lines[maxLines-1] = ansi.Truncate(lines[maxLines-1]+"…", inner, "…")
		}
		return "\n" + mutedStyle.Render(strings.Join(lines, "\n"))
	default:
		return ""
	}
	return "\n" + ansi.Truncate(line, inner, "…")
}

// keyRow is one line of the ? overlay: a literal key and what it does. The key
// is not translated; only the sentence beside it is.
type keyRow struct{ key, label string }

type keyGroup struct {
	name string
	rows []keyRow
}

const (
	// keyLabelGap separates a key from its sentence, and helpColumnGap
	// separates the overlay's two columns. The second is wider so the columns
	// read as two lists rather than as four ragged ones.
	keyLabelGap   = 2
	helpColumnGap = 4
)

// keyHelpColumns is the whole keymap, split into the two columns the overlay
// draws. The session group is filtered by what the selected provider can
// actually do — the same capability question the footer used to ask, moved to
// the one surface with room to answer it.
func (m modelState) keyHelpColumns() (left, right []keyGroup) {
	session := []keyRow{
		{"enter", txt.helpKeyOpen},
		{"H", txt.helpKeyHerdr},
		{"→", txt.helpKeyMigrate},
		{"space", txt.helpKeyPreview},
		{"u", txt.helpKeyUndo},
		{"c", txt.helpKeyCopy},
	}
	caps := m.selectedSessionCapabilities()
	if caps.rename {
		session = append(session, keyRow{"r", txt.helpListRename})
	}
	if caps.archive {
		session = append(session, keyRow{"a", txt.helpListArchive})
	}
	if caps.relocate {
		session = append(session, keyRow{"m", txt.helpListRelocate})
	}
	if caps.delete {
		session = append(session, keyRow{"d", txt.helpListDelete})
	}
	left = []keyGroup{
		{txt.helpGroupBrowse, []keyRow{
			{"↑↓", txt.helpKeyMove},
			{"←", txt.helpKeySource},
			{"f", txt.helpKeyScope},
			{"g", txt.helpKeyGroup},
			{"z", txt.helpKeyFold},
			{"h", txt.helpKeyHistory},
			{"t", txt.helpKeyWindow},
			{"/", txt.helpKeySearch},
			{"s", txt.helpKeyRefresh},
			{"ctrl+l", txt.helpKeyRedraw},
			{"?", txt.helpKeyHelp},
			{"esc", txt.helpKeyClear},
			{"q", txt.helpKeyQuit},
		}},
		{txt.helpGroupBatch, []keyRow{
			{"x", txt.helpKeyMark},
			{"X", txt.helpKeyMarkAll},
			{"r", txt.helpKeyBatch},
		}},
	}
	return left, []keyGroup{{txt.helpGroupSession, session}}
}

// keyWidth is the widest key in these groups. It is measured across both
// columns at once so the sentences start in the same place on both sides.
func keyWidth(groups ...[]keyGroup) int {
	widest := 0
	for _, set := range groups {
		for _, g := range set {
			for _, row := range g.rows {
				widest = max(widest, ansi.StringWidth(row.key))
			}
		}
	}
	return widest
}

// keyColumnWidth is what a column needs: its widest row, or its widest group
// name when a heading is longer than anything under it.
func keyColumnWidth(groups []keyGroup, keyW int) int {
	width := 0
	for _, g := range groups {
		if len(g.rows) == 0 {
			continue
		}
		width = max(width, ansi.StringWidth(g.name))
		for _, row := range g.rows {
			width = max(width, keyW+keyLabelGap+ansi.StringWidth(row.label))
		}
	}
	return width
}

// renderKeyGroups draws one column in exactly colW cells. Every line is padded
// so the column beside it starts on a straight edge whatever the labels do.
func renderKeyGroups(groups []keyGroup, keyW, colW int) string {
	labelW := max(1, colW-keyW-keyLabelGap)
	var lines []string
	for _, g := range groups {
		if len(g.rows) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, mutedStyle.Render(g.name))
		for _, row := range g.rows {
			lines = append(lines, accentStyle.Render(padRight(row.key, keyW))+
				strings.Repeat(" ", keyLabelGap)+ansi.Truncate(row.label, labelW, "…"))
		}
	}
	for i := range lines {
		lines[i] = padRight(lines[i], colW)
	}
	return strings.Join(lines, "\n")
}

// helpBodyWidth is how wide the ? overlay's content may be. It is allowed past
// the ordinary modal cap because it holds a two-column table rather than
// prose: that cap exists to make a sentence wrap, and folding a keymap into
// one tall column is the thing this overlay is avoiding.
func helpBodyWidth(width int) int { return max(24, width-10) }

// paneOuterHeight is how many lines the list pane occupies, border included.
// It is what an overlay has to fit inside, and it is derived here rather than
// recomputed at each call site so the view and the layout cannot disagree
// about how much room a modal has.
func (m modelState) paneOuterHeight() int {
	frameH := paneStyle.GetVerticalFrameSize()
	return max(frameH+1, m.height-lipgloss.Height(m.headerView())-lipgloss.Height(m.footerView()))
}

// helpModalView draws the keymap. Two columns when they fit, one when they do
// not, and scrolled when the terminal is shorter than the list of keys — this
// browser supports terminals down to 40x12, where no keymap fits at all, and a
// panel that silently ran off the bottom would be the bug it was written to
// fix rather than a smaller version of the fix.
func (m modelState) helpModalView() string {
	head := titleStyle.Render(txt.helpModalTitle) + m.modalSubtitle(txt.helpModalHint)
	lines, room := m.helpBody()
	if len(lines) > room {
		offset := min(max(0, m.helpOffset), len(lines)-room)
		hidden := len(lines) - room - offset
		lines = lines[offset : offset+room]
		if hidden > 0 {
			lines = append(lines, mutedStyle.Render(fmt.Sprintf(txt.helpModalMoreFmt, hidden)))
		}
	}
	return head + "\n\n" + strings.Join(lines, "\n")
}

// helpBody lays the keymap out for this terminal and reports how many of its
// lines there is room to draw. Two columns when they fit side by side, one
// when they do not.
func (m modelState) helpBody() (lines []string, room int) {
	left, right := m.keyHelpColumns()
	keyW := keyWidth(left, right)
	leftW, rightW := keyColumnWidth(left, keyW), keyColumnWidth(right, keyW)
	available := helpBodyWidth(m.bandWidth())

	body := ""
	if leftW+helpColumnGap+rightW <= available {
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			renderKeyGroups(left, keyW, leftW),
			strings.Repeat(" ", helpColumnGap),
			renderKeyGroups(right, keyW, rightW))
	} else {
		// Stacked, the session keys come first: they are what the person is
		// looking at when they open this.
		stacked := append(append([]keyGroup{}, right...), left...)
		body = renderKeyGroups(stacked, keyW, min(available, keyColumnWidth(stacked, keyW)))
	}

	head := titleStyle.Render(txt.helpModalTitle) + m.modalSubtitle(txt.helpModalHint)
	// The head, the blank line under it, and the modal's own border and
	// padding are all spoken for before a single key is drawn.
	lines = strings.Split(body, "\n")
	room = max(1, m.paneOuterHeight()-modalStyle.GetVerticalFrameSize()-lipgloss.Height(head)-1)
	if len(lines) > room {
		room = max(1, room-1) // one line goes to the more-indicator
	}
	return lines, room
}

// helpMaxScroll is how far the keymap can be moved at this size. It is zero
// whenever the whole thing already fits, which is what stops ↑↓ from scrolling
// a panel that has nothing further to show.
func (m modelState) helpMaxScroll() int {
	lines, room := m.helpBody()
	return max(0, len(lines)-room)
}

// helpModalWidth sizes the box around that content. lipgloss Width() counts
// content plus padding, so the border is not part of the number.
func (m modelState) helpModalWidth() int {
	return lipgloss.Width(m.helpModalView()) + modalStyle.GetHorizontalPadding()
}

// field pads a label in the delete confirmation so the values line up. The
// labels are translated and "Directory" is not the width of "目录", so the
// column is measured rather than written into the strings themselves.
func field(label string) string {
	width := 0
	for _, l := range []string{txt.fieldSource, txt.fieldTitle, txt.fieldDirectory, "ID"} {
		width = max(width, ansi.StringWidth(l))
	}
	return padRight(label, width+2)
}

func (m modelState) deleteView() string {
	// A batch asks the same question about a set, so the overlay carries the
	// count instead of the one title it is about to delete, and promises what
	// a batch can keep: nothing.
	if len(m.deleteBatch) > 0 {
		title := errStyle.Render(fmt.Sprintf(txt.deleteConfirmBatchFmt, len(m.deleteBatch)))
		cancel := chipActive.Render(txt.choiceCancel)
		remove := chipMuted.Render(txt.choiceDelete)
		if m.deleteChoice == 1 {
			cancel = chipMuted.Render(txt.choiceCancel)
			remove = dangerChoice.Render(txt.choiceDelete)
		}
		if m.height < 18 {
			return title + "\n" + cancel + "   " + remove
		}
		return title + "\n" + mutedStyle.Render(txt.deleteConfirmBatchBody) + "\n\n" +
			cancel + "   " + remove
	}
	if m.selected == nil {
		return errStyle.Render(txt.noSessionSelected)
	}
	sm := m.selected.summary
	title := truncateDisplay(sm.Title, 64)
	project := elidePath(util.TildePath(sm.ProjectPath), 64)
	cancel := chipActive.Render(txt.choiceCancel)
	remove := chipMuted.Render(txt.choiceDelete)
	if m.deleteChoice == 1 {
		cancel = chipMuted.Render(txt.choiceCancel)
		remove = dangerChoice.Render(txt.choiceDelete)
	}
	if m.height < 18 {
		return errStyle.Render(txt.deleteConfirmTitle) + "\n" +
			title + "\n" + mutedStyle.Render(sm.ID) + "\n" + cancel + "   " + remove
	}
	// The two agents differ in what they promise, so the modal says which one
	// the person is standing in front of.
	body := txt.deleteConfirmBody
	if m.selectedDeleteIsReversible() {
		body = txt.deleteConfirmBodyUndo
	}
	return errStyle.Render(txt.deleteConfirmTitle) + "\n" +
		mutedStyle.Render(body) + "\n\n" +
		mutedStyle.Render(field(txt.fieldSource)) + registry.DisplayName(m.reg, sm.Provider) + "\n" +
		mutedStyle.Render(field(txt.fieldTitle)) + title + "\n" +
		mutedStyle.Render(field(txt.fieldDirectory)) + project + "\n" +
		mutedStyle.Render(field("ID")) + sm.ID + "\n\n" +
		cancel + "   " + remove
}

func (m modelState) relocateView() string {
	// A batch asks the same question about a set, so the overlay carries the
	// count instead of the one title it is about to delete, and promises what
	// a batch can keep: nothing.
	if len(m.deleteBatch) > 0 {
		title := errStyle.Render(fmt.Sprintf(txt.deleteConfirmBatchFmt, len(m.deleteBatch)))
		cancel := chipActive.Render(txt.choiceCancel)
		remove := chipMuted.Render(txt.choiceDelete)
		if m.deleteChoice == 1 {
			cancel = chipMuted.Render(txt.choiceCancel)
			remove = dangerChoice.Render(txt.choiceDelete)
		}
		if m.height < 18 {
			return title + "\n" + cancel + "   " + remove
		}
		return title + "\n" + mutedStyle.Render(txt.deleteConfirmBatchBody) + "\n\n" +
			cancel + "   " + remove
	}
	if m.selected == nil {
		return errStyle.Render(txt.noSessionSelected)
	}
	sm := m.selected.summary
	fork := chipActive.Render(txt.relocateChoiceFork)
	move := chipMuted.Render(txt.relocateChoiceMove)
	if m.relocateMove {
		fork = chipMuted.Render(txt.relocateChoiceFork)
		move = dangerChoice.Render(txt.relocateChoiceMove)
	}
	modes := fork + "   " + move
	if !m.relocateCanMove {
		// A provider that cannot move must not be shown a move it would only
		// refuse; the fork chip alone states what will happen.
		modes = fork + mutedStyle.Render("   "+fmt.Sprintf(txt.relocateMoveUnsupported, registry.DisplayName(m.reg, sm.Provider)))
	}
	hint := txt.relocateForkHint
	if m.relocateMove {
		hint = txt.relocateMoveHint
	}
	title := txt.relocateModalTitle
	if n := len(m.relocateBatch); n > 0 {
		title = fmt.Sprintf(txt.relocateBatchTitleFmt, n)
		hint = fmt.Sprintf(txt.relocateBatchHintFmt, n)
		if m.relocateSkipped > 0 {
			hint += "\n" + fmt.Sprintf(txt.relocateBatchSkippedFmt, m.relocateSkipped)
		}
	}
	var head string
	switch {
	case m.height < 18:
		return titleStyle.Render(title) + "\n" +
			m.relocateInput.View() + "\n" + modes
	case len(m.relocateBatch) > 0:
		head = titleStyle.Render(title) + "\n" +
			mutedStyle.Render(hint) + "\n\n"
	default:
		head = titleStyle.Render(title) + "\n" +
			mutedStyle.Render(hint) + "\n\n" +
			mutedStyle.Render(field(txt.fieldTitle)) + truncateDisplay(sm.Title, 64) + "\n" +
			mutedStyle.Render(field(txt.fieldDirectory)) + elidePath(util.TildePath(sm.ProjectPath), 64) + "\n\n"
	}
	tail := "\n\n" + modes
	base := head + m.relocateInput.View() + tail
	// The list takes only the rows the pane has left, so the box never
	// grows past the screen; on a short terminal it simply is not there.
	room := m.paneOuterHeight() - lipgloss.Height(modalStyle.Render(base))
	return head + m.relocateInput.View() + m.relocateSuggestView(room) + tail
}

// relocateSuggestView draws at most rows suggestion lines under the input.
func (m modelState) relocateSuggestView(rows int) string {
	rows = min(rows, len(m.relocateSuggest))
	if rows <= 0 {
		return ""
	}
	// Keep the highlighted row on screen when the room is shorter than the
	// list.
	start := max(0, m.relocateCursor-rows+1)
	width := max(12, modalInnerWidth(m.bandWidth())-14)
	var b strings.Builder
	for i := start; i < start+rows; i++ {
		s := m.relocateSuggest[i]
		path := elidePath(util.TildePath(s.path), width)
		tag := ""
		switch s.kind {
		case suggestWorktree:
			tag = txt.relocateTagWorktree
		case suggestProject:
			tag = txt.relocateTagProject
		}
		b.WriteString("\n")
		if i == m.relocateCursor {
			b.WriteString(okStyle.Render("› " + path))
		} else {
			b.WriteString("  " + path)
		}
		if tag != "" {
			b.WriteString(mutedStyle.Render("  " + tag))
		}
	}
	return b.String()
}

// listPosition is where the cursor sits and how far the list goes. One page is
// capped, so the loaded rows and the number of sessions that matched are not
// always the same, and the capped form says both rather than promising a list
// that cannot be scrolled to.
func (m modelState) listPosition() string {
	// Bands are counted out. They are rows in the list, but "3 of 13" where
	// three of the thirteen are headings counts something nobody is looking at.
	sessions, at := 0, 0
	for i, item := range m.sessions.Items() {
		if _, ok := item.(sessionItem); !ok {
			continue
		}
		sessions++
		// The first session at or past the cursor. Asking for the row the
		// cursor is exactly on reports nothing while it sits on a band, and a
		// band is where it lands before skipGroupHeader moves it along.
		if at == 0 && i >= m.sessions.Index() {
			at = sessions
		}
	}
	if sessions == 0 {
		return fmt.Sprintf(txt.sessionCountFmt, m.totalSessions)
	}
	if at == 0 {
		at = sessions
	}
	// The cursor's number is padded to the width of the number it counts
	// towards, so scrolling does not reflow the header. Unpadded, moving from
	// row 9 to row 10 widened this by a cell and shoved the target chip and
	// the scope along with it — the list moving under the cursor is the point,
	// the chrome around it moving is not.
	shown := padLeft(strconv.Itoa(at), len(strconv.Itoa(sessions)))
	if m.totalSessions > sessions {
		return fmt.Sprintf(txt.positionCapFmt, shown, sessions, m.totalSessions)
	}
	return fmt.Sprintf(txt.positionFmt, shown, sessions)
}

// positionSlotWidth is the fixed width the position is drawn in. The position
// is the most changeable thing in the header — `1/59` under one scope and
// `12/200 of 361` under another — and everything after it, the target chip
// first, moved with it. Drawn in a slot cut for the widest count the browser
// will plausibly show, it changes inside its cell and moves nothing.
//
// The slot depends on the band and on nothing else. A narrow band gets a
// narrower slot so the header can still name the project directory; a count
// that outgrows it pushes the line, which at that width it always did.
func positionSlotWidth(width int) int {
	if width < contentBandFloor {
		return ansi.StringWidth(fmt.Sprintf(txt.positionCapFmt, "99", 99, 999))
	}
	return ansi.StringWidth(fmt.Sprintf(txt.positionCapFmt, "999", 999, 9999))
}

// sourceLabel is the agent filter's name, padded to the widest name among the
// agents on this machine so that stepping through them with ←/→ does not move
// the rest of the header either.
func (m modelState) sourceLabel() string {
	name := func(chip sourceChip) string {
		if chip.name == "all" {
			return txt.sourceAll
		}
		return chip.name
	}
	widest := 0
	for _, chip := range m.sources {
		widest = max(widest, ansi.StringWidth(name(chip)))
	}
	return padRight(name(m.currentSource()), widest)
}

func (m modelState) headerView() string {
	brand := accentStyle.Render(" another ")
	sourceName := m.sourceLabel()
	left := brand + "  " + mutedStyle.Render(txt.sourceArrow) + sourceChipStyle.Render(sourceName)
	right := targetChipStyle.Render(txt.targetArrow)
	width := m.bandWidth()

	// Widest form that fits, rather than a width threshold. The threshold was
	// a single number covering a line whose length depends on the language,
	// the agent's name, the position, and the project path, so at some sizes
	// it chose a layout that then had to be truncated — and what it cut was
	// the target chip, the one thing in the header naming a key.
	// The chips already carry a cell of padding on each side, so the format
	// adds the rest of an equal three: `chip   │   count   │   chip`.
	count := strings.TrimSpace(m.listPosition())
	countPadding := max(0, positionSlotWidth(width)-ansi.StringWidth(count))
	slot := strings.Repeat(" ", countPadding/2) + count + strings.Repeat(" ", countPadding-countPadding/2)
	position := mutedStyle.Render(fmt.Sprintf(txt.headerCountFmt, slot))
	separator := mutedStyle.Render("   │   ")
	// The brand goes before the count does. The window title already says
	// which program this is, while the position is the only thing on screen
	// that says how far the list goes.
	bare := mutedStyle.Render(txt.sourceArrow) + sourceChipStyle.Render(sourceName)
	// Below that the padding goes before anything it separates does. The scope
	// is worth more than the space around it: it decides which sessions are on
	// screen at all, so it outlives the wide separators and the brand.
	tight := mutedStyle.Render(" " + slot + " ")
	// Choose one layout for both scopes. The scope label changes when f is
	// pressed, but must not decide whether the prefix loses its brand or gaps.
	scopeFits := func(showPath, showWindow bool) string {
		maxWidth := 0
		modes := scopeModes(m.projectScope)
		for _, mode := range modes {
			variant := m
			variant.scopeMode = mode
			w := ansi.StringWidth(variant.scopeView(showPath, showWindow))
			if w > maxWidth {
				maxWidth = w
			}
		}
		return padRight(m.scopeView(showPath, showWindow), maxWidth)
	}
	compactSep := mutedStyle.Render(" │ ")
	first := ""
	for _, candidate := range []string{
		left + position + right + separator + scopeFits(true, true),
		left + position + right + separator + scopeFits(false, true),
		bare + position + right + separator + scopeFits(false, true),
		bare + position + right + compactSep + scopeFits(false, true),
		bare + tight + right + compactSep + scopeFits(false, true),
		// The window goes before the scope does. It is the same width at
		// every t, so which of these lines is drawn depends on the terminal
		// alone, never on the window chosen.
		bare + tight + right + compactSep + scopeFits(false, false),
		bare + position + right,
	} {
		if ansi.StringWidth(candidate) <= width {
			first = candidate
			break
		}
	}
	if first == "" {
		// No room for the brand or the count: the scope and the agent filter
		// are what change what is on screen, and the target chip names a key.
		compact := m.scopeView(false, false) + " " + mutedStyle.Render(txt.sourceArrow) + sourceChipStyle.Render(sourceName)
		compact = ansi.Truncate(compact, max(0, width-ansi.StringWidth(right)-2), "…")
		gap := max(2, width-ansi.StringWidth(compact)-ansi.StringWidth(right))
		first = ansi.Truncate(compact+strings.Repeat(" ", gap)+right, width, "…")
	}
	lines := []string{first}
	if m.searching {
		lines = append(lines, m.searchInput.View())
	}
	return strings.Join(lines, "\n")
}

func (m modelState) scopeView(showPath, showWindow bool) string {
	path := m.projectScope.Root
	if path == "" {
		path = m.cwd
	}
	path = util.TildePath(path)
	// Not the source chip's violet. Violet means source in this interface, and
	// the scope is a filter over directories, not an agent — painted the same
	// way, the header showed two identical chips that meant different things.
	// Two labels for two states: where you are, and everywhere. The narrow one
	// names the directory's own shape — a repository, or the tree under a plain
	// directory — because that is the difference between the two cases.
	var label string
	switch {
	case m.scopeMode == scopeModeAll:
		label = txt.scopeAll
	case m.projectScope.Git:
		label = txt.scopeThis
	default:
		label = txt.scopeTree
	}
	line := scopeChipStyle.Render(label)
	// The count in the header is the count of what the window leaves, so the
	// window has to be part of what explains it.
	// The window always takes its place, "all time" included, and is padded
	// to the widest label t can step through: a chip that vanished or changed
	// length on t moved the header around the count it explains.
	if showWindow {
		line += mutedStyle.Render("  ·  " + m.recentWindowLabel())
	}
	if showPath && path != "" && m.scopeMode != scopeModeAll {
		line += mutedStyle.Render("  ·  " + path)
	}
	if m.folderDisplay != "" {
		line += mutedStyle.Render("  ·  path:" + m.folderDisplay)
	}
	return line
}

// recentWindowLabel names the display window in a slot as wide as any window
// t can reach from here, so stepping through them never resizes the header.
func (m modelState) recentWindowLabel() string {
	label := func(days int) string {
		if days <= 0 {
			return txt.recentWindowAll
		}
		if days <= hourWindowDays {
			return fmt.Sprintf(txt.recentWindowHoursFmt, days*24)
		}
		return fmt.Sprintf(txt.recentWindowChipFmt, days)
	}
	widest := ansi.StringWidth(label(m.recentDays))
	for _, days := range recentWindowPresets {
		widest = max(widest, ansi.StringWidth(label(days)))
	}
	return padRight(label(m.recentDays), widest)
}

// movedAwayDirectories finds directories that once held this project and no
// longer exist. It runs once, at startup, so an index full of dead paths never
// costs a redraw.
func movedAwayDirectories(idx *index.Store, roots []string) []string {
	dirs, err := idx.MissingDirectoriesFor(roots)
	if err != nil {
		return nil
	}
	var out []string
	for _, dir := range dirs {
		out = append(out, fmt.Sprintf("%s (%d)", util.TildePath(dir.Path), dir.Sessions))
		if len(out) == 3 {
			break
		}
	}
	return out
}

func (m modelState) emptySessionsView() string {
	if m.searchQuery != "" {
		return mutedStyle.Render(txt.emptySearch)
	}
	if m.scopeMode != scopeModeAll {
		body := txt.emptyProject
		// A project that was renamed or relocated looks empty here while its
		// sessions sit under the directory the agents recorded.
		if len(m.movedAway) > 0 {
			body += "\n" + fmt.Sprintf(txt.emptyProjectMoved, strings.Join(m.movedAway, ", "))
		}
		return mutedStyle.Render(body)
	}
	return mutedStyle.Render(txt.emptyAll)
}

func (m modelState) footerView() string {
	var lines []string
	switch {
	case m.err != "":
		lines = append(lines, errStyle.Render("✗ "+m.err))
	case m.indexErr != nil:
		lines = append(lines, errStyle.Render("✗ "+m.indexErr.Error()))
	case m.loading:
		lines = append(lines, m.spinner.View()+mutedStyle.Render(txt.working))
	case m.lastResume != "":
		// `c` is only offered while a resume command is on screen, so a status
		// that lost to this case was a status nobody could ever see — the copy
		// confirmation, and the headless-Linux report that there was no
		// clipboard to copy into, both fell here.
		if m.status != "" {
			lines = append(lines, m.status)
		}
		lines = append(lines, accentStyle.Render(m.lastResume))
	case m.status != "":
		lines = append(lines, m.status)
	default:
		switch {
		case m.narrowList():
			lines = append(lines, m.selectionTitleLines()...)
		case m.bandWidth() < 92:
			lines = append(lines, mutedStyle.Render(m.selectionSummary()))
		}
	}
	help := m.help()
	if m.narrowList() {
		// The status area keeps two lines whatever fills it, so moving the
		// cursor between a short title and a long one never resizes the pane.
		for len(lines) < narrowStatusLines {
			lines = append(lines, "")
		}
		if help == txt.helpListBase {
			help = txt.helpListNarrow
		}
	}
	lines = append(lines, footerStyle.Render(help))
	// The footer stays inside the band, so it starts and ends where the pane
	// does. It used to be allowed past the right edge because the keymap was
	// assembled from every supported action and did not fit otherwise — the
	// keys moved to the ? overlay, and what is left is short enough to line up
	// with the rows it describes.
	width := m.bandWidth()
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m modelState) selectionSummary() string {
	it, ok := m.sessions.SelectedItem().(sessionItem)
	if !ok {
		if m.indexing {
			return txt.indexing
		}
		return sessionCountText(m.totalSessions)
	}
	proj := util.TildePath(it.summary.ProjectPath)
	return fmt.Sprintf(" %s · %s", proj, it.summary.ShortID())
}

// narrowStatusLines is the height of the footer's status area on a narrow
// band: room for a title wrapped once.
const narrowStatusLines = 2

// selectionTitleLines is the footer on a narrow band. A row there holds only
// the start of a title, so the selected one is spelled out in full below the
// list, over two lines; a title that fits in one leaves the second to the
// directory and ID the wider footer shows instead.
func (m modelState) selectionTitleLines() []string {
	it, ok := m.sessions.SelectedItem().(sessionItem)
	if !ok {
		return []string{mutedStyle.Render(m.selectionSummary())}
	}
	width := max(1, m.bandWidth()-1)
	title := it.displayTitle()
	first, _, wrapped := strings.Cut(ansi.Wrap(title, width, ""), "\n")
	if !wrapped {
		return []string{" " + first, mutedStyle.Render(m.selectionSummary())}
	}
	// The rest is cut from the title rather than rejoined from the wrapped
	// lines, which would put a space into every place a word was hard-broken.
	rest := strings.TrimSpace(ansi.Cut(title, ansi.StringWidth(first), ansi.StringWidth(title)))
	return []string{" " + first, " " + ansi.Truncate(rest, width, "…")}
}

func (m modelState) help() string {
	switch m.overlay {
	case overlaySource:
		return txt.helpSource
	case overlayTarget:
		return txt.helpTarget
	case overlayPreview:
		return txt.helpPreview
	case overlayDelete:
		return txt.helpDelete
	case overlayRename:
		if m.suggestion != "" {
			return txt.helpRenameSuggestion
		}
		return txt.helpRename
	case overlayRelocate:
		if m.relocateCanMove {
			return txt.helpRelocate
		}
		return txt.helpRelocateForkOnly
	case overlayHelp:
		return txt.helpModalClose
	case overlayHistory:
		return txt.helpHistory
	case overlayBatchTitle:
		if m.batchModelPicking {
			return txt.helpBatchModelList
		}
		if m.batchModelEditing {
			return txt.helpBatchModelTyped
		}
		if m.batchRunning {
			return txt.helpBatchRunning
		}
		return txt.helpBatchReview
	}
	if m.searching {
		return txt.helpSearch
	}
	if m.lastResume != "" {
		return txt.helpResume
	}
	if m.lastArchived != nil {
		return txt.helpArchived
	}
	if m.lastDeleted != nil {
		return txt.helpDeleted
	}
	if m.selectedFoldedBand() {
		// The cursor rests on a closed band, where the keys bound to a session
		// do nothing. The footer says what does work instead of advertising
		// keys this screen cannot use.
		return txt.helpFoldedBand
	}
	// A fixed line. Assembled from capabilities it reached 175 cells, which no
	// ordinary terminal can show: the truncation fell exactly on the tail, so
	// the keys it grew to advertise pushed search and batch off the screen
	// instead. The provider-dependent keys are in the ? overlay now.
	return txt.helpListBase
}

// selectedDeleteIsReversible reports whether deleting the session in the open
// confirmation can be taken back. It asks the provider rather than assuming,
// so a provider that loses the capability stops promising an undo.
func (m modelState) selectedDeleteIsReversible() bool {
	if m.selected == nil || m.reg == nil {
		return false
	}
	p, err := m.reg.Get(m.selected.summary.Provider)
	if err != nil {
		return false
	}
	_, ok := p.(provider.ReversibleSessionDeleter)
	return ok
}

// sessionCapabilities is what the selected provider can actually do. The footer
// is assembled from it so an unsupported action is never advertised.
type sessionCapabilities struct {
	rename   bool
	archive  bool
	relocate bool
	delete   bool
}

func (m modelState) selectedSessionCapabilities() sessionCapabilities {
	it, ok := m.sessions.SelectedItem().(sessionItem)
	if !ok || m.reg == nil {
		return sessionCapabilities{}
	}
	p, err := m.reg.Get(it.summary.Provider)
	if err != nil {
		return sessionCapabilities{}
	}
	actual := capabilitiesFor(p, it.summary)
	return sessionCapabilities{rename: actual.Rename, archive: actual.Archive, relocate: actual.RelocateFork, delete: actual.Delete}
}

func capabilitiesFor(p provider.Provider, sm model.Summary) provider.SessionCapabilities {
	ref := provider.SessionRef{ID: sm.ID, Provider: sm.Provider, StoragePath: sm.StoragePath, ProjectPath: sm.ProjectPath}
	if dynamic, ok := p.(provider.SessionCapabilityProvider); ok {
		return dynamic.Capabilities(ref)
	}
	var caps provider.SessionCapabilities
	_, caps.Rename = p.(provider.SessionRenamer)
	_, caps.Archive = p.(provider.SessionArchiver)
	_, caps.Delete = p.(provider.SessionDeleter)
	_, caps.ReversibleDelete = p.(provider.ReversibleSessionDeleter)
	if relocator, ok := p.(provider.SessionRelocator); ok {
		caps.RelocateFork = relocator.SupportsRelocate(provider.RelocateFork)
		caps.RelocateMove = relocator.SupportsRelocate(provider.RelocateMove)
	}
	return caps
}

func isCurrentSession(sm model.Summary) bool { return provider.IsCurrentSession(sm) }

// selectedFoldedBand reports whether the cursor is resting on a closed band,
// which is the one place the session actions do nothing.
func (m modelState) selectedFoldedBand() bool {
	head, ok := m.sessions.SelectedItem().(groupHeader)
	return ok && head.folded
}

// caveatText strips the sentinel from a partial result so the status line reads
// as the one sentence that matters rather than as a wrapped error chain.
func caveatText(err error) string {
	text := err.Error()
	if _, rest, found := strings.Cut(text, provider.ErrPartial.Error()+": "); found {
		return rest
	}
	return text
}
