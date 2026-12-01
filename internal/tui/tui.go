package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/herdr"
	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/migrate"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/registry"
	"github.com/nxxxsooo/another/internal/titler"
	"github.com/nxxxsooo/another/internal/util"
)

// maxShowAllPage caps one fetch. The list scrolls, so there is no user-facing
// pagination; this only keeps a pathological index from being loaded whole.
const maxShowAllPage = 200

// Overlays are transient panels drawn on top of the session list. They are not
// stages: closing one returns to exactly the row the user was on.
const (
	overlayNone = iota
	overlaySource
	overlayTarget
	overlayPreview
	overlayDelete
	overlayRename
	overlayRelocate
	overlayBatchTitle
	// overlayHelp is the full keymap. The footer carries only the keys used
	// on every session; the rest are here, so a narrow terminal stops
	// deciding which actions the person is allowed to find out about.
	overlayHelp
	// overlayHistory is the action journal: what another archived, renamed,
	// or deleted, and what can still be reversed.
	overlayHistory
)

// The list is either flat, banded by when the work happened, or banded by the
// tree it happened in. One key cycles them, in that order: off is where a new
// user starts, and dates come first because "when" is the question a list
// sorted by recency is already answering — the trees are the narrower one.
const (
	groupNone = iota
	groupDate
	groupTree
	groupModes
)

type scopeMode int

const (
	scopeModeAll   scopeMode = iota // all projects
	scopeModeExact                  // this project (Git) or this folder (non-Git)
	scopeModeTree                   // all subfolders (non-Git only)
)

type modelState struct {
	herdrClient  herdr.Client
	herdrLive    map[string][]string
	herdrOpening bool

	reg    *registry.Registry
	idx    *index.Store
	engine *migrate.Engine

	sessions      list.Model
	sourceList    list.Model
	targets       list.Model
	historyList   list.Model
	preview       viewport.Model
	searchInput   textinput.Model
	renameInput   textinput.Model
	relocateInput textinput.Model
	spinner       spinner.Model

	sources      []sourceChip
	sourceIdx    int
	overlay      int
	deleteChoice int // 0 cancel, 1 delete
	// helpOffset scrolls the ? overlay on a terminal too short to hold the
	// whole keymap. It resets every time the overlay opens.
	helpOffset int

	// relocateMove resets to move whenever the overlay opens, provided every
	// selected session supports it; fork-only selections stay on fork.
	relocateMove bool
	// relocateCanMove records whether the selected provider owns a native
	// move, so the toggle is not offered where it cannot be honoured.
	relocateCanMove bool
	// relocateBatch is the marked set the box acts on when m was pressed
	// with marks; empty means the single selected session. relocateSkipped
	// counts marked sessions dropped up front because their agent cannot
	// relocate, so the count the box shows is honest.
	relocateBatch   []model.Summary
	relocateSkipped int
	// relocateCreatePending is set after enter on a directory that does not
	// exist: the next enter on the same text creates it. Any edit clears it.
	relocateCreatePending bool
	relocateCreateFor     string
	// relocateSuggest is the destination list under the input and
	// relocateCursor the highlighted row, -1 for none. relocateRecent is the
	// index's project directories, read once when the box opens, and
	// relocatePrefill the text the box opened with: until it changes, nothing
	// has been typed and the list is not filtered by it.
	relocateSuggest []pathSuggestion
	relocateCursor  int
	relocateRecent  []string
	relocatePrefill string

	// titleCfg is empty unless setup picked an agent to write suggestions.
	titleCfg   titler.Config
	suggesting bool
	suggestion string
	suggestErr string
	suggestFor string

	// marked holds the session IDs chosen for a batch action, keyed by ID
	// rather than list index: filtering and page reloads rebuild the rows, and
	// an index-keyed selection would silently follow a different session.
	// sessionSpacing is the blank line the row delegate puts between records,
	// decided by layout because it depends on how much height there is to
	// spend.
	// scopeProjects is how many directories the current scope covers, counted
	// without the source filter. The directory column is decided from it so
	// that choosing an agent cannot add or remove a column.
	scopeProjects  int
	sessionSpacing int
	marked         map[string]bool
	markAnchor     string // ID to extend from with X

	// batch* carries the bulk-rename flow. Items keep mark order, results
	// stream in out of order, and total counts both from the moment the
	// engine starts. The channel and cancel func are nil outside a run.
	batchItems      []model.Summary
	batchByID       map[string]model.Summary
	batchMissing    []titler.BatchResult
	batchResults    []titler.BatchResult
	batchTotal      int
	batchCh         <-chan titler.BatchResult
	batchCancel     context.CancelFunc
	batchRunning    bool
	batchCancelling bool
	batchExpanded   bool
	// batchCfg is titleCfg plus any model chosen for this batch alone. The
	// override is deliberately not persisted: a cheap model for forty old
	// sessions should not become the default for the next single rename.
	batchCfg          titler.Config
	batchModelInput   textinput.Model
	batchModelEditing bool
	// batchModel* is the same picker setup uses, pulled from the agent's own
	// CLI so a temporary override cannot be a name that CLI would reject.
	batchModelPicking bool
	batchModelLoading bool
	batchModelOpts    []string
	batchModelCursor  int
	batchModelFilter  string
	batchModelErr     string
	// batchGen orphans a superseded run. Re-running on a different model
	// leaves the previous engine draining in the background, and its results
	// must not land in the new list.
	batchGen uint64

	selected *sessionItem
	// focus is the session a deep link (`another tui <id>`) opened on. Until
	// the first key press it stays in the list and under the cursor, whatever
	// the scope or window would otherwise leave out, so a background reload
	// cannot move the person off the session they came for.
	focus           *model.Summary
	loading         bool
	indexing        bool
	contentIndexing bool
	searching       bool
	searchQuery     string
	// folderDisplay is the raw path: fragment and folderRoots its resolved
	// absolute roots. The filter narrows list and search together, stays
	// inside the current scope, and clears with the query.
	folderDisplay string
	folderRoots   []string
	totalSessions int
	cwd           string
	movedAway     []string
	projectScope  util.ProjectScope
	scopeMode     scopeMode
	// pathBase is what a globally-listed row is read against, from
	// ui.path_base, and pathDepth is how many segments of it a row keeps, from
	// ui.path_depth. Both are display only: neither ever filters a row out, so
	// the global scope stays global and only the spelling of a path changes.
	pathBase  string
	pathDepth int
	// recentDays is the display window: sessions whose last message is older
	// are not listed, and are not deleted either. 0 is no window. It is a view
	// of the index, the way scope and grouping are, so widening it is instant.
	recentDays int
	// groupMode bands the list: by tree, one band per worktree with sessions
	// under the band they started in, or by date, one band per stretch of time.
	// ungrouped is the page as the index returned it, in recency order, kept so
	// turning grouping off restores that order rather than the order the bands
	// left behind.
	groupMode int
	// folded holds the bands whose sessions are hidden, keyed by the band's own
	// identity so a fold survives a regroup. It is a view of the page already
	// loaded, like grouping itself.
	folded       map[string]bool
	ungrouped    []list.Item
	pageGen      uint64
	lastResume   string
	lastArchived *model.Summary
	// lastDeleted and restoreDeleted are the one-step undo for a delete. They
	// live only as long as this list does, and only for providers that can put
	// the very same session back.
	deleteBatch      []model.Summary
	deleteBatchSkip  batchSkip
	migrateBatch     []model.Summary
	migrateBatchSkip batchSkip
	lastDeleted      *model.Summary
	restoreDeleted   provider.SessionRestore
	// lastDeletedEntryID is the journal entry the pending delete recorded, so
	// the one-step undo marks that delete reversed instead of leaving a stale
	// claim in the history.
	lastDeletedEntryID string
	contextMode        migrate.ContextMode
	err                string
	indexErr           error
	status             string
	// launch is the resume command the caller should exec after the program
	// exits. Running it from inside bubbletea would fight over the terminal.
	launch         string
	launchTarget   string
	launchProject  string
	width          int
	height         int
	recovery       screenRecovery
	ctx            context.Context
	cancel         context.CancelFunc
	previewContent string
}

func Run(reg *registry.Registry, idx *index.Store, engine *migrate.Engine, contextMode migrate.ContextMode) error {
	return run(reg, idx, engine, nil, nil, contextMode)
}

// RunFocused opens the browser with one session selected, for links from other
// tools that want to hand the person straight to that session's actions.
func RunFocused(reg *registry.Registry, idx *index.Store, engine *migrate.Engine, sessionID, from string, contextMode migrate.ContextMode) error {
	sm, _, err := migrate.ResolveSession(context.Background(), reg, idx, sessionID, from)
	if err != nil {
		return err
	}
	return run(reg, idx, engine, nil, sm, contextMode)
}

// RunMigrate opens the picker with a session preselected and its target overlay
// already up.
func RunMigrate(reg *registry.Registry, idx *index.Store, engine *migrate.Engine, sessionID, from string, contextMode migrate.ContextMode) error {
	var selected *model.Summary
	if sessionID != "" {
		sm, _, err := migrate.ResolveSession(context.Background(), reg, idx, sessionID, from)
		if err != nil {
			return err
		}
		selected = sm
	}
	return run(reg, idx, engine, selected, nil, contextMode)
}

func run(reg *registry.Registry, idx *index.Store, engine *migrate.Engine, initial, focus *model.Summary, contextMode migrate.ContextMode) error {
	cwd, err := os.Getwd()
	if err == nil {
		cwd = util.NormalizeProjectPath(cwd)
	}
	projectScope := util.DiscoverProjectScope(context.Background(), cwd)

	// Settings are read here rather than threaded through every caller: the
	// suggestion agent is a TUI-only concern and an unreadable config simply
	// leaves the feature off. The last-used view is read from the same place
	// so the browser can open where it was left.
	var titleCfg titler.Config
	var uiCfg config.UI
	var last *config.LastView
	if settings, err := config.LoadSettings(); err == nil {
		uiCfg = settings.UI
		last = settings.UI.Last
		if settings.TitleModel != nil {
			titleCfg = titler.Config{
				Provider: settings.TitleModel.Provider,
				Model:    settings.TitleModel.Model,
				Language: titler.NormalizeLanguage(titler.Language(settings.TitleModel.Language)),
			}
		}
	}
	pathBase := configuredPathBase(uiCfg)
	pathDepth := configuredPathDepth(uiCfg)
	recentDays := lastRecentDays(last, uiCfg)

	initialOpts := index.ListOpts{IncludeSubagents: false}
	initialScope := lastScope(last, projectScope)
	applyProjectScope(&initialOpts, projectScope, initialScope)
	counts, _ := idx.CountByProviderFiltered(initialOpts)

	// One map instance is shared with the delegate; see sessionDelegate.
	marked := map[string]bool{}
	sessList := newSessionList(nil, marked)
	sources := sourceChips(reg, counts)
	sourceList := newSourceList(sourceItems(sources))
	targetList := newTargetList(nil)
	historyList := newHistoryList(nil)

	vp := viewport.New(64, 20)
	search := textinput.New()
	search.Prompt = "/ "
	search.Placeholder = "search titles and messages · path:folder"
	rename := textinput.New()
	rename.Prompt = ""
	rename.Placeholder = txt.renamePlaceholder
	rename.CharLimit = 200
	relocate := textinput.New()
	relocate.Prompt = ""
	relocate.Placeholder = txt.relocatePlaceholder
	relocate.CharLimit = 1024
	sp := newWaitSpinner()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := modelState{
		reg: reg, idx: idx, engine: engine,
		titleCfg: titleCfg,
		marked:   marked, folded: map[string]bool{},
		sessions: sessList, sourceList: sourceList, targets: targetList,
		historyList: historyList,
		preview:     vp, searchInput: search, renameInput: rename, relocateInput: relocate, spinner: sp,
		sources: sources, sourceIdx: lastSource(sources, last), cwd: cwd,
		projectScope: projectScope, scopeMode: initialScope,
		pathBase: pathBase, pathDepth: pathDepth, recentDays: recentDays,
		groupMode: lastGroup(last),
		indexing:  true, pageGen: 1,
		ctx: ctx, cancel: cancel, contextMode: contextMode,
		movedAway: movedAwayDirectories(idx, initialOpts.ProjectRoots),
	}
	if err != nil {
		m.err = txt.cwdUnreadable + err.Error()
	}
	// The source drawer is a view of the same selection the header reads;
	// pointing it at the restored filter keeps the two in step before the
	// drawer is ever opened.
	m.sourceList.Select(m.sourceIdx)
	if initial != nil {
		sel := sessionItem{summary: *initial}
		m.selected = &sel
		m.setSessionItems([]list.Item{sel})
		m.targets.SetItems(targetItems(reg, initial.Provider))
		m.overlay = overlayTarget
	}
	if focus != nil {
		m.focus = focus
		m.setSessionItems([]list.Item{sessionItem{summary: *focus}})
		m.showFocus()
		sel := sessionItem{summary: *focus}
		m.selected = &sel
		m.loading = true
	}
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithReportFocus())
	restoreInputSource := temporarilyUseASCIIInputSource()
	defer restoreInputSource()
	final, runErr := p.Run()
	restoreInputSource()
	if runErr != nil {
		return runErr
	}
	done, ok := final.(modelState)
	if ok {
		// One write on the way out, before a resume replaces this process, so
		// the next launch opens where this one was left. A failed write is
		// not worth stopping the exit over: the browser already worked.
		saveLastView(done)
	}
	if ok && done.launch != "" {
		// Handing the terminal to another agent: no goodbye screen, or it
		// lands as noise right before that agent paints its own startup. The
		// title goes with the terminal, so it names the agent taking over
		// rather than staying on another for that agent's whole session.
		setWindowTitle(os.Stdout, registry.DisplayName(reg, done.launchTarget))
		return launchResume(done.launch, done.launchTarget, done.launchProject)
	}
	restoreWindowTitle(os.Stdout)
	if ok {
		playFarewell(os.Stdout, done.width, done.height, true)
	}
	return nil
}

// launchResume replaces this process with the target agent. Claude Code is the
// one exception: accepting a project's first trust prompt records the decision
// and exits instead of resuming. For that exact transition we run it once more;
// a normal Claude exit never restarts.
func launchResume(command, target, project string) error {
	shell := defaultShell()
	fmt.Fprintln(os.Stderr, command)
	if target != "claude-code" {
		return replaceProcess(shell, command)
	}

	configPath := filepath.Join(config.HomeDir(), ".claude.json")
	trustedBefore := claudeProjectTrusted(configPath, project)
	cmd := shellCommand(shell, command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if trustedBefore || !claudeProjectTrusted(configPath, project) {
		return nil
	}
	fmt.Fprintln(os.Stderr, "Workspace trusted; resuming Claude Code…")
	return replaceProcess(shell, command)
}

func claudeProjectTrusted(configPath, project string) bool {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	var state struct {
		Projects map[string]struct {
			Trusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if json.Unmarshal(data, &state) != nil {
		return false
	}
	if state.Projects[project].Trusted {
		return true
	}
	return state.Projects[util.NormalizeProjectPath(project)].Trusted
}

func (m modelState) sourceID() string {
	if m.sourceIdx < 0 || m.sourceIdx >= len(m.sources) {
		return ""
	}
	return m.sources[m.sourceIdx].id
}

func (m modelState) currentSource() sourceChip {
	if m.sourceIdx < 0 || m.sourceIdx >= len(m.sources) {
		return sourceChip{name: "all", count: m.totalSessions}
	}
	return m.sources[m.sourceIdx]
}

func (m *modelState) updateSourceCounts(counts map[string]int) {
	selectedID := m.sourceID()
	m.sources = sourceChips(m.reg, counts)
	m.sourceIdx = 0
	for i := range m.sources {
		if m.sources[i].id == selectedID {
			m.sourceIdx = i
			break
		}
	}
	m.sourceList.SetItems(sourceItems(m.sources))
	m.sourceList.Select(m.sourceIdx)
}

func (m modelState) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.HideCursor, tea.SetWindowTitle(windowTitle), m.spinner.Tick, probeSizeCmd(0), screenCheckCmd(), loadSessionsPageCmd(m, m.pageGen), m.herdrProbeCmd()}
	if cmd := m.focusPreviewCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	// Show the cached list immediately, but even a fresh cache can predate
	// a native archive or deletion performed outside another.
	cmds = append(cmds, backgroundIndexCmd(m.ctx, m.reg, m.idx))
	return tea.Batch(cmds...)
}

// focusPreviewCmd opens a deep-linked session the way space would: the person
// asked for that conversation, so they land reading it, with the list and its
// actions one esc away.
func (m modelState) focusPreviewCmd() tea.Cmd {
	if m.focus == nil {
		return nil
	}
	return loadPreviewCmd(m.ctx, m.reg, *m.focus)
}

// newWaitSpinner builds the one animation another waits with, so every wait
// looks the same wherever it is drawn. OpenCode 2's compact braille spinner
// stays one cell wide, so the progress counter and modal never shift between
// animation frames.
func newWaitSpinner() spinner.Model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = accentStyle
	return sp
}
