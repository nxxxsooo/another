package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/titler"
	"github.com/nxxxsooo/another/internal/util"
)

// Update routes every message to one handler. Async results are matched by
// type, key presses go through updateKey, and anything else feeds the
// component that currently owns the screen.
func (m modelState) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if cmd, handled := m.recovery.update(msg); handled {
		return m, cmd
	}
	switch msg := msg.(type) {
	case herdrSnapshotMsg:
		m.herdrLive = msg.live
		selected, _ := m.sessions.SelectedItem().(sessionItem)
		m.setSessionItems(m.ungrouped)
		m.selectSession(selected.summary.ID)
		return m, nil
	case herdrOpenedMsg:
		m.herdrOpening = false
		if msg.err != nil {
			m.status = ""
			m.err = msg.err.Error()
		} else {
			m.err = ""
			m.status = msg.status
		}
		return m, m.herdrProbeCmd()
	case tea.WindowSizeMsg:
		return m.onWindowSize(msg)
	case sizeProbeMsg:
		return m, onSizeProbe(msg)
	case sessionsPageMsg:
		return m.onSessionsPage(msg)
	case previewLoadedMsg:
		return m.onPreviewLoaded(msg)
	case archiveDoneMsg:
		return m.onArchiveDone(msg)
	case titleSuggestionMsg:
		return m.onTitleSuggestion(msg)
	case renameDoneMsg:
		return m.onRenameDone(msg)
	case batchReadyMsg:
		return m.onBatchReady(msg)
	case batchResultMsg:
		return m.onBatchResult(msg)
	case batchFinishedMsg:
		return m.onBatchFinished(msg)
	case batchModelsMsg:
		return m.onBatchModels(msg)
	case batchAppliedMsg:
		return m.onBatchApplied(msg)
	case deleteDoneMsg:
		return m.onDeleteDone(msg)
	case restoreDoneMsg:
		return m.onRestoreDone(msg)
	case historyRevertedMsg:
		return m.onHistoryReverted(msg)
	case relocateDoneMsg:
		return m.onRelocateDone(msg)
	case relocateBatchDoneMsg:
		return m.onRelocateBatchDone(msg)
	case migrateDoneMsg:
		return m.onMigrateDone(msg)
	case migrateBatchDoneMsg:
		return m.onMigrateBatchDone(msg)
	case archiveBatchDoneMsg:
		return m.onArchiveBatchDone(msg)
	case deleteBatchDoneMsg:
		return m.onDeleteBatchDone(msg)
	case copyBatchDoneMsg:
		return m.onCopyBatchDone(msg)
	case indexRefreshedMsg:
		return m.onIndexRefreshed(msg)
	case contentIndexedMsg:
		return m.onContentIndexed(msg)
	case searchResultsMsg:
		return m.onSearchResults(msg)
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return m.updateComponents(msg)
}

func (m modelState) onWindowSize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	// Bubble Tea already invalidates its render cache on WindowSizeMsg.
	// An unchanged size needs no relayout or explicit screen clear.
	if msg.Width == m.width && msg.Height == m.height {
		return m, nil
	}
	m.width, m.height = msg.Width, msg.Height
	m.layout()
	// Bubbletea only erases the tail of a line it believes is shorter than
	// the terminal, so a frame drawn for the old size can survive under the
	// new one: an old border column, a count from a row that has moved.
	// Clearing on resize costs one frame and makes the screen the only
	// thing on screen.
	return m, tea.ClearScreen
}

func (m modelState) onSessionsPage(msg sessionsPageMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.pageGen {
		return m, nil
	}
	m.loading = false
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	m.setSessionItems(msg.items)
	m.showFocus()
	m.totalSessions = msg.total
	m.scopeProjects = msg.scopeProjects
	m.updateSourceCounts(msg.counts)
	m.layout()
	return m, nil
}

func (m modelState) onPreviewLoaded(msg previewLoadedMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	m.previewContent = msg.content
	m.overlay = overlayPreview
	m.preview.GotoTop()
	m.layout()
	return m, nil
}

func (m modelState) onArchiveDone(msg archiveDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	if msg.archived {
		summary := msg.summary
		m.lastDeleted = nil
		m.restoreDeleted = nil
		m.lastArchived = &summary
		m.status = okStyle.Render(txt.archivedPrefix+truncateDisplay(msg.summary.Title, 48)) + mutedStyle.Render(txt.undoHint)
	} else {
		m.lastArchived = nil
		m.status = okStyle.Render(txt.unarchivedPrefix + truncateDisplay(msg.summary.Title, 48))
	}
	var cmd tea.Cmd
	m, cmd = dispatchPageLoad(m)
	return m, cmd
}

func (m modelState) onTitleSuggestion(msg titleSuggestionMsg) (tea.Model, tea.Cmd) {
	// A suggestion is only meaningful for the box that asked for it.
	if m.overlay != overlayRename || m.suggestFor == "" || m.suggestFor != msg.sessionID {
		return m, nil
	}
	m.suggesting = false
	switch {
	case msg.err != nil:
		m.suggestErr = suggestErrorText(msg.err)
	case msg.title == "":
		m.suggestErr = suggestErrorText(&titler.SuggestError{Reason: titler.SuggestDeclined, Command: titler.Command(m.titleCfg.Provider)})
	default:
		m.suggestion = msg.title
	}
	return m, nil
}

func (m modelState) onRenameDone(msg renameDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.overlay = overlayNone
	m.renameInput.Blur()
	m.clearSuggestion()
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	m.status = okStyle.Render(txt.renamedPrefix + truncateDisplay(msg.title, 56))
	if msg.caveat != nil {
		m.status += mutedStyle.Render("  ·  " + caveatText(msg.caveat))
	}
	var cmd tea.Cmd
	m, cmd = dispatchPageLoad(m)
	return m, cmd
}

func (m modelState) onBatchReady(msg batchReadyMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.batchGen {
		return m, nil
	}
	m.batchResults = append(m.batchResults, msg.frozen...)
	if len(msg.items) == 0 {
		m.finalizeBatch()
		return m, nil
	}
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	m.batchCancel = cancel
	m.batchTotal = len(m.batchResults) + len(msg.items)
	m.batchCh = titler.SuggestBatch(ctx, m.batchConfig(), msg.items, titler.DefaultConcurrency)
	m.batchRunning = true
	return m, tea.Batch(m.spinner.Tick, batchNextCmd(m.batchGen, m.batchCh))
}

func (m modelState) onBatchResult(msg batchResultMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.batchGen {
		return m, nil
	}
	m.batchResults = append(m.batchResults, msg.res)
	if m.batchCh != nil && len(m.batchResults) < m.batchTotal {
		return m, batchNextCmd(m.batchGen, m.batchCh)
	}
	m.finalizeBatch()
	return m, nil
}

func (m modelState) onBatchFinished(msg batchFinishedMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.batchGen || !m.batchRunning {
		return m, nil
	}
	m.finalizeBatch()
	return m, nil
}

func (m modelState) onBatchModels(msg batchModelsMsg) (tea.Model, tea.Cmd) {
	if m.overlay != overlayBatchTitle || msg.provider != m.batchConfig().Provider {
		return m, nil
	}
	m.batchModelLoading = false
	if msg.err != nil {
		// A CLI that cannot answer right now is not a dead end: the
		// overlay says why and falls back to typing a name.
		m.batchModelErr = listErrorText(msg.err)
		m.batchModelPicking = false
		m.batchModelEditing = true
		m.batchModelInput.Focus()
		return m, textinput.Blink
	}
	m.batchModelOpts = msg.models
	m.batchModelCursor = modelCursorFor(modelRowsFor(msg.models, ""), m.batchConfig().Model)
	return m, nil
}

func (m modelState) onBatchApplied(msg batchAppliedMsg) (tea.Model, tea.Cmd) {
	m.removeMarks(msg.appliedIDs...)
	m.overlay = overlayNone
	m.resetBatch()
	switch {
	case msg.applied > 0 && msg.failed > 0:
		detail := msg.detail
		if detail == "" {
			detail = txt.someRowsFailed
		}
		// Only the applied rows lose their mark, so r reopens the
		// batch on exactly the rows that failed.
		m.err = fmt.Sprintf(txt.batchPartialFmt, msg.applied, msg.failed, detail)
	case msg.applied > 0:
		m.status = okStyle.Render(fmt.Sprintf(txt.batchRenamedFmt, msg.applied))
	case msg.failed > 0:
		detail := msg.detail
		if detail == "" {
			detail = txt.allRowsFailed
		}
		m.err = fmt.Sprintf(txt.batchAllFailedFmt, msg.failed, detail)
	default:
		m.status = txt.batchNoneApplied
	}
	var cmd tea.Cmd
	m, cmd = dispatchPageLoad(m)
	return m, cmd
}

func (m modelState) onDeleteDone(msg deleteDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.overlay = overlayNone
	m.deleteChoice = 0
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	deleted := m.selected
	m.lastArchived = nil
	m.selected = nil
	m.lastResume = ""
	m.status = okStyle.Render(txt.deletedPrefix + truncateDisplay(msg.title, 48))
	m.lastDeletedEntryID = msg.entryID
	if msg.restore != nil && deleted != nil {
		summary := deleted.summary
		m.lastDeleted = &summary
		m.restoreDeleted = msg.restore
		m.status += mutedStyle.Render(txt.undoDeleteHint)
	} else {
		m.lastDeleted = nil
		m.restoreDeleted = nil
		m.lastDeletedEntryID = ""
	}
	if msg.warning != "" {
		m.status += errStyle.Render(txt.historyNotRecorded)
	}
	m.sources = sourceChips(m.reg, msg.counts)
	if m.sourceIdx >= len(m.sources) {
		m.sourceIdx = 0
	}
	m.sourceList.SetItems(sourceItems(m.sources))
	m.sourceList.Select(m.sourceIdx)
	var cmd tea.Cmd
	m, cmd = dispatchPageLoad(m)
	return m, cmd
}

func (m modelState) onRestoreDone(msg restoreDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	// The offer is spent either way: a restore that failed will not start
	// working on a second press, and the reason belongs on screen.
	m.lastDeleted = nil
	m.restoreDeleted = nil
	m.lastDeletedEntryID = ""
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	m.status = okStyle.Render(txt.restoredPrefix + truncateDisplay(msg.title, 48))
	if msg.counts != nil {
		m.sources = sourceChips(m.reg, msg.counts)
		if m.sourceIdx >= len(m.sources) {
			m.sourceIdx = 0
		}
		m.sourceList.SetItems(sourceItems(m.sources))
		m.sourceList.Select(m.sourceIdx)
	}
	var restoreCmd tea.Cmd
	m, restoreCmd = dispatchPageLoad(m)
	return m, restoreCmd
}

func (m modelState) onRelocateDone(msg relocateDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.overlay = overlayNone
	m.relocateInput.Blur()
	if msg.err != nil && msg.resume == "" {
		m.err = msg.err.Error()
		return m, nil
	}
	verb := txt.forkedPrefix
	if msg.moved {
		verb = txt.movedPrefix
	}
	m.status = okStyle.Render(verb + elidePath(util.TildePath(msg.directory), 48))
	if msg.pending {
		m.status += mutedStyle.Render("  ·  " + txt.relocatePendingNote)
	}
	if msg.err != nil {
		m.status += mutedStyle.Render("  ·  " + msg.err.Error())
	}
	// The resume line points at the relocated session, which is the whole
	// point of the action: the next thing the user does is run it there.
	m.lastResume = msg.resume
	m.launchTarget = msg.providerID
	m.launchProject = msg.directory
	var cmd tea.Cmd
	m, cmd = dispatchPageLoad(m)
	return m, cmd
}

func (m modelState) onMigrateDone(msg migrateDoneMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.overlay = overlayNone
	if msg.err != nil {
		m.err = msg.err.Error()
		m.lastResume = ""
		return m, nil
	}
	m.lastResume = msg.res.Resume
	m.launchTarget = msg.targetID
	if msg.res.Write != nil {
		m.launchProject = msg.res.Write.ProjectPath
	}
	target := msg.res.TargetName
	if target == "" {
		target = "target"
	}
	verb := txt.migratedPrefix
	if msg.res.AlreadyExists {
		verb = txt.alreadyPrefix
	}
	m.status = okStyle.Render(verb+target) + mutedStyle.Render(txt.copyHint)
	if len(msg.res.Warnings) > 0 {
		m.status += mutedStyle.Render(fmt.Sprintf(txt.warningsFmt, len(msg.res.Warnings)))
	}
	m.layout()
	return m, nil
}

func (m modelState) onIndexRefreshed(msg indexRefreshedMsg) (tea.Model, tea.Cmd) {
	m.indexing = false
	m.loading = false
	var partial *index.ScanFailure
	if errors.Is(msg.err, context.Canceled) && !errors.As(msg.err, &partial) {
		return m, nil
	}
	m.indexErr = refreshedIndexError(m.indexErr, msg)
	if msg.err != nil {
		if !msg.reloadPage || !errors.As(msg.err, &partial) {
			return m, nil
		}
	}
	if msg.project != nil {
		m.projectScope = *msg.project
	}
	m.updateSourceCounts(msg.counts)
	if msg.reloadPage {
		m.contentIndexing = true
		var cmd tea.Cmd
		m, cmd = dispatchPageLoad(m)
		return m, tea.Batch(cmd, contentIndexCmd(m.ctx, m.reg, m.idx))
	}
	m.status = fmt.Sprintf("Index updated (%d sessions)", msg.updated)
	m.layout()
	return m, nil
}

// A provider-specific refresh can only replace that provider's failure.
func refreshedIndexError(previous error, msg indexRefreshedMsg) error {
	var prior *index.ScanFailure
	if msg.provider == "" || !errors.As(previous, &prior) {
		return msg.err
	}
	var remaining []error
	for _, err := range prior.Errors {
		var failed *index.ProviderScanError
		if errors.As(err, &failed) && failed.Provider != msg.provider {
			remaining = append(remaining, err)
		}
	}
	if len(remaining) == 0 {
		return msg.err
	}
	var current *index.ScanFailure
	if errors.As(msg.err, &current) {
		remaining = append(remaining, current.Errors...)
	} else if msg.err != nil {
		remaining = append(remaining, msg.err)
	}
	return &index.ScanFailure{Errors: remaining}
}

func (m modelState) onContentIndexed(msg contentIndexedMsg) (tea.Model, tea.Cmd) {
	m.contentIndexing = false
	if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
		m.err = "content index: " + msg.err.Error()
	}
	// Index health is not news. Surface it only while work is outstanding.
	if msg.status.Pending > 0 {
		m.status = mutedStyle.Render(fmt.Sprintf("content indexing… %d pending", msg.status.Pending))
	}
	m.layout()
	if m.searchQuery != "" {
		return m, searchCmd(m.ctx, m.reg, m.idx, searchOptsFor(m, m.searchQuery), providerCountOpts(m))
	}
	return m, nil
}

func (m modelState) onSearchResults(msg searchResultsMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if msg.err != nil {
		m.err = msg.err.Error()
		return m, nil
	}
	m.setSessionItems(msg.items)
	m.searchQuery = msg.query
	m.totalSessions = len(msg.items)
	m.updateSourceCounts(msg.counts)
	m.status = fmt.Sprintf("%d results for %q", len(msg.items), msg.query)
	if msg.status.Pending > 0 {
		m.status += mutedStyle.Render(fmt.Sprintf(" · %d sessions not indexed yet", msg.status.Pending))
	}
	m.layout()
	return m, nil
}

// updateKey dispatches a key press to the search box, the active overlay, or
// the session list, in that order of ownership.
func (m modelState) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// From the first key on, the person is driving: the list follows their
	// scope and search again, not the link they arrived by.
	m.focus = nil
	if m.herdrOpening && m.herdrConflictingKey(msg) {
		m.status = txt.herdrBusy
		return m, nil
	}
	if m.searching {
		return m.updateSearching(msg)
	}
	// An undo offer is transient feedback, not a mode. Dismiss it before
	// search/selection handling, even while its completed action refreshes
	// the list. The native operation has already finished at this point.
	if msg.String() == "esc" && m.overlay == overlayNone && (m.lastArchived != nil || m.lastDeleted != nil) {
		m.lastArchived = nil
		m.lastDeleted = nil
		m.restoreDeleted = nil
		m.status = ""
		m.err = ""
		return m, nil
	}
	if m.loading && !navigationKey(msg) {
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
		return m, nil
	}
	if m.overlay != overlayNone {
		return m.updateOverlay(msg)
	}
	return m.updateList(msg)
}

// updateComponents forwards messages that are neither keys nor results, such
// as spinner ticks and cursor blinks, to whichever component owns the screen.
func (m modelState) updateComponents(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.loading || m.batchRunning {
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	// The rename box animates and blinks at the same time. A tick belongs to
	// the suggestion spinner; everything else still reaches the text input, so
	// the cursor keeps blinking while the agent is being asked.
	if _, ok := msg.(spinner.TickMsg); ok && m.suggesting {
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	switch m.overlay {
	case overlaySource:
		m.sourceList, cmd = m.sourceList.Update(msg)
	case overlayHistory:
		m.historyList, cmd = m.historyList.Update(msg)
	case overlayTarget:
		m.targets, cmd = m.targets.Update(msg)
	case overlayPreview:
		m.preview, cmd = m.preview.Update(msg)
	case overlayRename:
		m.renameInput, cmd = m.renameInput.Update(msg)
	case overlayRelocate:
		m.relocateInput, cmd = m.relocateInput.Update(msg)
	case overlayBatchTitle:
		// The batch overlay owns its keys; ticks and cursor blinks die here
		// instead of leaking into the session list underneath. The model
		// override field is the one part that needs its cursor to blink.
		if m.batchModelEditing {
			m.batchModelInput, cmd = m.batchModelInput.Update(msg)
			return m, cmd
		}
		return m, nil
	default:
		m.sessions, cmd = m.sessions.Update(msg)
	}
	return m, cmd
}

func (m modelState) updateSearching(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		if m.searchQuery != "" || m.folderDisplay != "" {
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.folderDisplay = ""
			m.folderRoots = nil
			return dispatchPageLoadModel(m)
		}
		m.layout()
		return m, nil
	case "enter":
		query := strings.TrimSpace(m.searchInput.Value())
		if query == "" {
			return m, nil
		}
		m.searching = false
		m.searchInput.Blur()
		m.loading = true
		frag, text := parseFolderQuery(query)
		if frag != "" {
			m.folderDisplay = frag
			m.folderRoots = resolveFolderRoots(m.projectScope, m.scopeMode, frag, m.cwd)
		} else {
			m.folderDisplay = ""
			m.folderRoots = nil
		}
		if text == "" {
			m.searchQuery = ""
			return dispatchPageLoadModel(m)
		}
		return m, tea.Batch(m.spinner.Tick, searchCmd(m.ctx, m.reg, m.idx, searchOptsFor(m, text), providerCountOpts(m)))
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	return m, cmd
}

func (m modelState) updateOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.overlay == overlayBatchTitle {
		return m.updateBatchOverlay(msg)
	}
	if m.overlay == overlayHistory {
		return m.updateHistory(msg)
	}
	if m.overlay == overlayRename {
		switch msg.String() {
		case "ctrl+c":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "esc":
			m.overlay = overlayNone
			m.renameInput.Blur()
			m.clearSuggestion()
			return m, tea.HideCursor
		case "tab":
			if m.suggestion == "" {
				return m, nil
			}
			m.renameInput.SetValue(m.suggestion)
			m.renameInput.CursorEnd()
			return m, nil
		case "enter":
			title := strings.TrimSpace(m.renameInput.Value())
			if title == "" {
				m.err = txt.titleEmpty
				return m, nil
			}
			if m.selected == nil {
				m.err = txt.noSessionSelected
				return m, nil
			}
			if title == strings.TrimSpace(m.selected.summary.Title) {
				m.overlay = overlayNone
				m.renameInput.Blur()
				m.clearSuggestion()
				return m, tea.HideCursor
			}
			m.loading = true
			m.err = ""
			return m, tea.Batch(m.spinner.Tick,
				renameSessionCmd(m.ctx, m.reg, m.idx, m.selected.summary, title))
		}
		var cmd tea.Cmd
		m.renameInput, cmd = m.renameInput.Update(msg)
		return m, cmd
	}
	if m.overlay == overlayRelocate {
		switch msg.String() {
		case "ctrl+c":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "esc":
			m.overlay = overlayNone
			m.relocateInput.Blur()
			return m, tea.HideCursor
		case "tab":
			// Fork and move differ only in whether the source survives, so
			// they share one box and one keystroke rather than two keys a
			// Shift apart.
			if m.relocateCanMove {
				m.relocateMove = !m.relocateMove
			}
			return m, nil
		case "down", "ctrl+n":
			if m.relocateCursor < len(m.relocateSuggest)-1 {
				m.relocateCursor++
			}
			return m, nil
		case "up", "ctrl+p":
			// Up from the first row hands the highlight back to the input.
			if m.relocateCursor >= 0 {
				m.relocateCursor--
			}
			return m, nil
		case "right":
			if m.relocateCursor >= 0 {
				m.fillRelocateSuggestion()
				return m, nil
			}
		case "enter":
			// A highlighted row is filled, not submitted: the destination
			// has to be read in the box before anything moves.
			if m.relocateCursor >= 0 {
				m.fillRelocateSuggestion()
				return m, nil
			}
			return m.confirmRelocate()
		}
		before := m.relocateInput.Value()
		var cmd tea.Cmd
		m.relocateInput, cmd = m.relocateInput.Update(msg)
		if m.relocateInput.Value() != before {
			m.refreshRelocateSuggestions()
		}
		if m.relocateCreatePending && m.relocateInput.Value() != m.relocateCreateFor {
			m.relocateCreatePending = false
			m.err = ""
		}
		return m, cmd
	}
	switch msg.String() {
	case "ctrl+c", "q":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "esc":
		m.overlay = overlayNone
		m.err = ""
		m.layout()
		return m, nil
	case "?":
		// The key that opens the keymap closes it again. Anywhere else it
		// falls through, so a "?" typed into a rename stays text.
		if m.overlay == overlayHelp {
			m.overlay = overlayNone
			m.layout()
			return m, nil
		}
	case "up", "down", "pgup", "pgdown":
		if m.overlay == overlayHelp {
			step := 1
			if msg.String() == "pgup" || msg.String() == "pgdown" {
				step = 5
			}
			if msg.String() == "up" || msg.String() == "pgup" {
				step = -step
			}
			m.helpOffset = min(max(0, m.helpOffset+step), m.helpMaxScroll())
			return m, nil
		}
	case "left", "right":
		if m.overlay == overlayDelete {
			m.deleteChoice = 1 - m.deleteChoice
			return m, nil
		}
		if msg.String() == "left" && m.overlay == overlaySource {
			m.overlay = overlayNone
			m.layout()
			return m, nil
		}
		if msg.String() == "right" && m.overlay == overlaySource {
			return m.applySource()
		}
	case "enter":
		switch m.overlay {
		case overlaySource:
			return m.applySource()
		case overlayTarget:
			if tgt, ok := m.targets.SelectedItem().(targetItem); ok {
				if len(m.migrateBatch) > 0 {
					todo, skip := m.migrateBatch, m.migrateBatchSkip
					m.loading = true
					m.err = ""
					return m, tea.Batch(m.spinner.Tick,
						migrateMarkedCmd(m.ctx, m.engine, todo, tgt.id, m.contextMode, skip))
				}
				if m.selected != nil {
					m.loading = true
					m.err = ""
					return m, tea.Batch(m.spinner.Tick,
						migrateCmd(m.ctx, m.engine, m.selected.summary, tgt.id, m.contextMode))
				}
			}
		case overlayDelete:
			if m.deleteChoice == 0 {
				m.overlay = overlayNone
				m.deleteBatch = nil
				m.layout()
				return m, nil
			}
			if len(m.deleteBatch) > 0 {
				// The set stays on the modal while the work runs: clearing it
				// here left the single-session branch to draw, with nothing
				// selected, which is what "No session selected" was.
				todo, skip := m.deleteBatch, m.deleteBatchSkip
				m.loading = true
				m.err = ""
				return m, tea.Batch(m.spinner.Tick, deleteMarkedCmd(m.ctx, m.reg, m.idx, todo, skip))
			}
			if m.selected != nil {
				m.loading = true
				m.err = ""
				return m, tea.Batch(m.spinner.Tick,
					deleteSessionCmd(m.ctx, m.reg, m.idx, m.selected.summary))
			}
		}
		return m, nil
	}
	var cmd tea.Cmd
	switch m.overlay {
	case overlaySource:
		m.sourceList, cmd = m.sourceList.Update(msg)
	case overlayTarget:
		m.targets, cmd = m.targets.Update(msg)
	default:
		m.preview, cmd = m.preview.Update(msg)
	}
	return m, cmd
}

func (m modelState) openCurrentSession() (tea.Model, tea.Cmd) {
	it, ok := m.sessions.SelectedItem().(sessionItem)
	if !ok {
		return m, nil
	}
	p, err := m.reg.Get(it.summary.Provider)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	if !p.SupportsResume() {
		m.err = fmt.Sprintf(txt.resumeUnsupportedFmt, p.DisplayName())
		return m, nil
	}
	result := provider.WriteResult{
		SessionID: it.summary.ID, StoragePath: it.summary.StoragePath, ProjectPath: it.summary.ProjectPath,
	}
	if blocker, ok := p.(provider.ResumeBlocker); ok {
		if reason := blocker.ResumeUnavailableReason(result); reason != "" {
			m.err = reason
			return m, nil
		}
	}
	command := p.ResumeCommand(result)
	if command == "" {
		m.err = fmt.Sprintf(txt.noResumeCommandFmt, p.DisplayName())
		return m, nil
	}
	m.launch = command
	m.launchTarget = it.summary.Provider
	m.launchProject = it.summary.ProjectPath
	if m.cancel != nil {
		m.cancel()
	}
	return m, tea.Quit
}

func (m modelState) openTargetDrawer() (tea.Model, tea.Cmd) {
	if len(m.marked) > 0 {
		return m.openTargetDrawerForMarked()
	}
	if m.lastResume != "" {
		m.launch = m.lastResume
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	}
	it, ok := m.sessions.SelectedItem().(sessionItem)
	if !ok {
		return m, nil
	}
	sel := it
	m.selected = &sel
	m.targets.SetItems(targetItems(m.reg, it.summary.Provider))
	m.targets.Select(0)
	m.overlay = overlayTarget
	m.layout()
	return m, tea.Batch(tea.HideCursor, tea.ClearScreen)
}

// openTargetDrawerForMarked is the same drawer over the whole marked set. The
// target list is read from the first row's agent, which is the one whose
// sessions the reader was looking at when the set was marked; a member that
// cannot follow is reported per session rather than hidden here.
func (m modelState) openTargetDrawerForMarked() (tea.Model, tea.Cmd) {
	split := m.markedSplit(func(model.Summary) bool { return true })
	if len(split.todo) == 0 {
		m.err = txt.migrateNoneMarked
		return m, nil
	}
	todo := split.todo
	sel := sessionItem{summary: todo[0]}
	m.selected = &sel
	m.migrateBatch = todo
	m.migrateBatchSkip = m.skipOf(split.skipped)
	m.targets.SetItems(targetItems(m.reg, todo[0].Provider))
	m.targets.Select(0)
	m.overlay = overlayTarget
	m.layout()
	return m, tea.Batch(tea.HideCursor, tea.ClearScreen)
}

func (m modelState) applySource() (tea.Model, tea.Cmd) {
	chip, ok := m.sourceList.SelectedItem().(sourceChip)
	if !ok {
		return m, nil
	}
	for i := range m.sources {
		if m.sources[i].id == chip.id {
			m.sourceIdx = i
			break
		}
	}
	m.overlay = overlayNone
	m.searchQuery = ""
	m.searchInput.SetValue("")
	m.lastResume = ""
	m.status = ""
	return dispatchPageLoadModel(m)
}

func (m modelState) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "left":
		if len(m.sources) == 0 {
			return m, nil
		}
		m.sourceList.SetItems(sourceItems(m.sources))
		m.sourceList.Select(m.sourceIdx)
		m.overlay = overlaySource
		m.layout()
		return m, tea.Batch(tea.HideCursor, tea.ClearScreen)
	case "right":
		return m.openTargetDrawer()
	case "/":
		m.searching = true
		m.searchInput.Focus()
		m.layout()
		return m, textinput.Blink
	case "?":
		m.overlay = overlayHelp
		m.helpOffset = 0
		m.layout()
		return m, tea.Batch(tea.HideCursor, tea.ClearScreen)
	case "h":
		return m.openHistory()
	case "H":
		return m.openInHerdr()
	case "esc":
		m.err = ""
		if m.lastResume != "" {
			m.lastResume = ""
			m.launchTarget = ""
			m.launchProject = ""
			m.status = ""
			return m, nil
		}
		if m.searchQuery != "" || m.folderDisplay != "" {
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.folderDisplay = ""
			m.folderRoots = nil
			return dispatchPageLoadModel(m)
		}
		// Esc clears the entire selection, including marks on other pages.
		if len(m.marked) > 0 {
			clear(m.marked)
			m.markAnchor = ""
			m.status = ""
			return m, nil
		}
		m.lastArchived = nil
		m.lastDeleted = nil
		m.restoreDeleted = nil
		m.lastDeletedEntryID = ""
		m.status = ""
		return m, nil
	case "u":
		// Archive and delete share one undo key and one most-recent offer.
		// Their action keys always act on the currently selected session.
		if m.lastArchived != nil {
			summary := *m.lastArchived
			m.loading = true
			m.err = ""
			return m, tea.Batch(m.spinner.Tick, archiveSessionCmd(m.ctx, m.reg, m.idx, summary, false))
		}
		if m.lastDeleted == nil || m.restoreDeleted == nil {
			return m, nil
		}
		summary, restore := *m.lastDeleted, m.restoreDeleted
		m.loading = true
		m.err = ""
		return m, tea.Batch(m.spinner.Tick, restoreSessionCmd(m.ctx, m.reg, m.idx, summary, restore, m.lastDeletedEntryID))
	case "f":
		if m.cwd == "" {
			m.err = txt.projectUnknown
			return m, nil
		}
		m.scopeMode = m.nextScopeMode()
		m.applySessionDelegate()
		m.err = ""
		m.status = ""
		m.lastResume = ""
		if m.searchQuery != "" {
			m.loading = true
			return m, tea.Batch(m.spinner.Tick,
				searchCmd(m.ctx, m.reg, m.idx, searchOptsFor(m, m.searchQuery), providerCountOpts(m)))
		}
		return dispatchPageLoadModel(m)
	case "t", "T":
		// The window is a view of the index, like scope and grouping: nothing
		// is deleted and nothing is re-fetched from an agent, so narrowing and
		// widening are both instant. t narrows; T widens.
		if msg.String() == "T" {
			m.recentDays = prevRecentWindow(m.recentDays)
		} else {
			m.recentDays = nextRecentWindow(m.recentDays)
		}
		m.err = ""
		m.status = ""
		m.lastResume = ""
		if m.searchQuery != "" {
			m.loading = true
			return m, tea.Batch(m.spinner.Tick,
				searchCmd(m.ctx, m.reg, m.idx, searchOptsFor(m, m.searchQuery), providerCountOpts(m)))
		}
		return dispatchPageLoadModel(m)
	case "z":
		// Folding is a view of the page in hand, like grouping: nothing is
		// queried, and every session is still there behind a band that keeps
		// saying how many it holds.
		m = m.toggleFold()
		return m, nil
	case "g":
		// Grouping is a view of the page already loaded, not another query:
		// every session the list can show is in hand, so the bands appear
		// without a round trip and the cursor keeps the session it was on.
		m.groupMode = (m.groupMode + 1) % groupModes
		selected, _ := m.sessions.SelectedItem().(sessionItem)
		m.sessions.SetItems(m.groupedItems())
		m.selectSession(selected.summary.ID)
		m.applySessionDelegate()
		m.status = groupModeStatus(m.groupMode)
		return m, nil
	case "enter":
		// Enter is the default action on the current object: resume it in its
		// native agent. Crossing to another agent is spatially mapped to right.
		if m.lastResume != "" {
			m.launch = m.lastResume
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
		return m.openCurrentSession()
	case " ":
		if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
			sel := it
			m.selected = &sel
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, loadPreviewCmd(m.ctx, m.reg, sel.summary))
		}
		return m, nil
	case "c":
		if len(m.marked) > 0 {
			return m.copyMarked()
		}
		if m.lastResume != "" {
			// A headless Linux box has no clipboard utility at all, and
			// atotto/clipboard says so instead of copying. Reporting "copied"
			// there sends the user to paste something that is not on the
			// clipboard.
			if err := clipboard.WriteAll(m.lastResume); err != nil {
				m.status = errStyle.Render(txt.resumeCopyFailed)
			} else {
				m.status = okStyle.Render(txt.resumeCopied)
			}
		}
		return m, nil
	// Shift means one thing in this list: the same action over the whole page.
	// Archive and select-all used to sit on a and A, two unrelated actions one
	// Shift apart, with only one of them in the footer.
	case "a":
		// The marked set is the same set the other batch actions take: one
		// session marked is a set of one, and archive has nothing to preview.
		if len(m.marked) > 0 {
			return m.archiveMarked()
		}
		if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
			if isCurrentSession(it.summary) {
				m.err = txt.cannotArchiveRunning
				return m, nil
			}
			p, err := m.reg.Get(it.summary.Provider)
			if err != nil {
				m.err = err.Error()
				return m, nil
			}
			if !capabilitiesFor(p, it.summary).Archive {
				m.err = fmt.Sprintf(txt.archiveUnsupportedFm, p.DisplayName())
				return m, nil
			}
			m.loading = true
			m.err = ""
			return m, tea.Batch(m.spinner.Tick, archiveSessionCmd(m.ctx, m.reg, m.idx, it.summary, true))
		}
		return m, nil
	case "x":
		// x rather than space: space already opens the preview, which is the
		// primary browsing action and must keep it.
		if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
			if m.marked[it.summary.ID] {
				m.removeMarks(it.summary.ID)
			} else {
				m.marked[it.summary.ID] = true
				m.markAnchor = it.summary.ID
			}
			m.status = m.markStatus()
		}
		return m, nil
	case "X":
		if !m.extendMarks() {
			m.togglePageMarks()
		}
		m.status = m.markStatus()
		return m, nil
	case "r":
		// One key for one row and for the set: marked sessions open the
		// batch flow the way m/a/→ already do.
		if len(m.marked) > 0 {
			return m.startBatch()
		}
		return m.openRenameBox()
	case "ctrl+r":
		// Hidden alias, frozen on the old single-only behavior.
		return m.openRenameBox()
	case "ctrl+t":
		// Hidden alias, frozen on the old batch-only behavior: without
		// marks it hints rather than opening the single box.
		return m.startBatch()
	case "m":
		// Relocate is deliberately its own action rather than a migration to
		// the same agent: the provider moves or copies its own session, so
		// nothing is re-rendered and nothing is lost.
		if len(m.marked) > 0 {
			return m.openRelocateForMarked()
		}
		if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
			if isCurrentSession(it.summary) {
				m.err = txt.cannotRelocateRunning
				return m, nil
			}
			p, err := m.reg.Get(it.summary.Provider)
			if err != nil {
				m.err = err.Error()
				return m, nil
			}
			_, ok := p.(provider.SessionRelocator)
			caps := capabilitiesFor(p, it.summary)
			if !ok || !caps.RelocateFork {
				m.err = fmt.Sprintf(txt.relocateUnsupportedFmt, p.DisplayName())
				return m, nil
			}
			sel := it
			m.selected = &sel
			m.relocateBatch, m.relocateSkipped = nil, 0
			return m.openRelocateBox(caps.RelocateMove, it.summary.ProjectPath)
		}
		return m, nil
	case "d", "ctrl+d":
		if len(m.marked) > 0 {
			return m.deleteConfirm()
		}
		if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
			if isCurrentSession(it.summary) {
				m.err = txt.cannotDeleteRunning
				return m, nil
			}
			p, err := m.reg.Get(it.summary.Provider)
			if err != nil {
				m.err = err.Error()
				return m, nil
			}
			if !capabilitiesFor(p, it.summary).Delete {
				m.err = fmt.Sprintf(txt.deleteUnsupportedFmt, p.DisplayName())
				return m, nil
			}
			sel := it
			m.selected = &sel
			m.deleteChoice = 0
			m.overlay = overlayDelete
			m.layout()
		}
		return m, nil
	case "s":
		// Refresh lives here so r can rename: the frequent verb keeps the
		// easy key and the rare re-fetch keeps the mnemonic one.
		if m.indexing {
			return m, nil
		}
		m.indexing = true
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, refreshIndexCmd(m.ctx, m.reg, m.idx, m.sourceID(), m.cwd, true), m.herdrProbeCmd())
	}
	var cmd tea.Cmd
	m.sessions, cmd = m.sessions.Update(msg)
	// The list moved the cursor by rows and does not know a band is not one.
	m.skipGroupHeader(!headerSkipUpward(msg.String()))
	return m, cmd
}

// openRenameBox opens the single-session rename box on the row under the
// cursor. It is shared by r (with nothing marked) and the hidden ctrl+r
// alias; the batch flow stays on r-with-marks and the ctrl+t alias.
func (m modelState) openRenameBox() (tea.Model, tea.Cmd) {
	if it, ok := m.sessions.SelectedItem().(sessionItem); ok {
		if isCurrentSession(it.summary) {
			m.err = txt.cannotRenameRunning
			return m, nil
		}
		p, err := m.reg.Get(it.summary.Provider)
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		if !capabilitiesFor(p, it.summary).Rename {
			m.err = fmt.Sprintf(txt.renameUnsupportedFmt, p.DisplayName())
			return m, nil
		}
		sel := it
		m.selected = &sel
		m.renameInput.SetValue(it.summary.Title)
		m.renameInput.CursorEnd()
		m.renameInput.Focus()
		m.overlay = overlayRename
		m.layout()
		// The box opens on the original title immediately; the suggestion
		// lands later, or never, without ever blocking typing.
		m.suggestion, m.suggestErr, m.suggesting, m.suggestFor = "", "", false, ""
		if m.titleCfg.Enabled() {
			m.suggesting = true
			m.suggestFor = it.summary.ID
			return m, tea.Batch(textinput.Blink, m.spinner.Tick,
				suggestTitleCmd(m.ctx, m.reg, m.titleCfg, it.summary))
		}
		return m, textinput.Blink
	}
	return m, nil
}

// navigationKey stays live while a fetch is in flight. Swallowing arrows during
// a load makes a second press vanish, which reads as a dropped keystroke.
func navigationKey(msg tea.KeyMsg) bool {
	switch msg.String() {
	case "up", "down", "left", "right", "pgup", "pgdown", "home", "end", "j", "k":
		return true
	}
	return false
}

// clearSuggestion drops suggestion state so a stale proposal cannot reappear
// over the next rename.
func (m *modelState) clearSuggestion() {
	m.suggesting = false
	m.suggestion = ""
	m.suggestErr = ""
	m.suggestFor = ""
}

// nextScopeMode is the next scope this directory offers, wrapping around. The
// list comes from the directory rather than from a fixed cycle: a home or a
// repository has two states, and walking a third that is not there would step
// off the end of what the directory can say.
func (m modelState) nextScopeMode() scopeMode {
	modes := scopeModes(m.projectScope)
	for i, mode := range modes {
		if mode == m.scopeMode {
			return modes[(i+1)%len(modes)]
		}
	}
	return modes[0]
}
