package tui

import (
	"errors"
	"fmt"

	"github.com/nxxxsooo/another/internal/i18n"
	"github.com/nxxxsooo/another/internal/titler"
)

// uiText is every word another puts on its own screens. It is one flat struct
// rather than a key lookup so that adding a line is a compile-time obligation
// in both languages, and so a typo in a name cannot degrade quietly into a
// missing string at render time.
//
// Fields ending in Fmt are format strings; their verbs and order must match
// across languages. A few fields carry column widths instead of words, because
// a translated label that no longer fits its column is not translated, it is
// truncated.
type uiText struct {
	// Session rows.
	untitled          string
	messageCountFmt   string
	messageCountWidth int

	// Header and scope.
	sourceArrow    string
	targetArrow    string
	headerCountFmt string
	scopeThis      string
	scopeTree      string
	// scopeAll names the project scope and sourceAll names the agent filter.
	// Both were the bare word "all" in one chip style, so the header said it
	// twice and meant something different each time.
	scopeAll  string
	sourceAll string
	// positionFmt is where the cursor sits in the list. positionCapFmt is the
	// same when one page does not hold everything that matched, because a
	// list that counts to 361 while it can only scroll to 200 is describing a
	// scrollbar that does not exist.
	positionFmt    string
	positionCapFmt string
	// groupNoProject names the band holding sessions with no directory on
	// record. They are still sessions, and a band with no label would read as
	// a rendering fault rather than as the one group that cannot be named.
	groupNoProject string
	// The date bands, and the line the g key leaves behind naming the mode it
	// moved to. Three states cannot be told apart on sight the way two can.
	bandToday     string
	bandYesterday string
	bandThisWeek  string
	bandThisMonth string
	bandOlder     string
	bandUnknown   string
	compactNow    string
	groupOff      string
	groupByTree   string
	groupByDate   string

	// Empty states.
	emptySearch  string
	emptyProject string
	// emptyProjectMoved takes the list of directories this project used to
	// live in, each with its session count.
	emptyProjectMoved string
	emptyAll          string

	// Footer.
	working  string
	indexing string
	// sessionCountFmt and sessionCountOneFmt are the same count in the plural
	// and the singular. English needs both — a band reading "1 sessions" is
	// the kind of seam that makes an interface look unfinished — while Chinese
	// counts the same way either way and repeats the one string.
	sessionCountFmt            string
	sessionCountOneFmt         string
	markedFmt                  string
	archiveNoneMarked          string
	deleteNoneMarked           string
	copyNoneMarked             string
	archiveBatchVerbArchived   string
	archiveBatchVerbUnarchived string
	batchVerbDeleted           string
	batchDoneFmt               string
	batchFailedSuffixFmt       string
	copyBatchDoneFmt           string
	deleteConfirmBatchFmt      string
	deleteConfirmBatchBody     string
	migrateNoneMarked          string
	batchSkippedSuffixFmt      string
	noneEligibleFmt            string
	batchVerbArchive           string
	batchVerbDelete            string
	migrateBatchHintFmt        string
	migrateSameAgent           string

	// Status and errors.
	cwdUnreadable        string
	focusedPrefix        string
	archivedPrefix       string
	undoHint             string
	unarchivedPrefix     string
	renamedPrefix        string
	deletedPrefix        string
	undoDeleteHint       string
	historyNotRecorded   string
	restoredPrefix       string
	copyHint             string
	migratedPrefix       string
	alreadyPrefix        string
	warningsFmt          string
	titleEmpty           string
	noSessionSelected    string
	resumeUnsupportedFmt string
	noResumeCommandFmt   string
	projectUnknown       string
	resumeCopied         string
	resumeCopyFailed     string
	cannotArchiveRunning string
	archiveUnsupportedFm string
	cannotRenameRunning  string
	renameUnsupportedFmt string
	cannotDeleteRunning  string
	deleteUnsupportedFmt string
	terminalTooSmall     string

	// Relocate: fork or move a session into another project directory.
	cannotRelocateRunning   string
	relocateUnsupportedFmt  string
	relocateSameDirectory   string
	forkedPrefix            string
	movedPrefix             string
	relocateModalTitle      string
	relocateForkHint        string
	relocateMoveHint        string
	relocatePlaceholder     string
	relocateChoiceFork      string
	relocateChoiceMove      string
	relocateMoveUnsupported string
	// Marked-set relocate and directory creation.
	relocateNoneMarked        string
	relocateBatchTitleFmt     string
	relocateBatchHintFmt      string
	relocateBatchSkippedFmt   string
	relocateCreateOffer       string
	relocateBatchForkedFmt    string
	relocateBatchMovedFmt     string
	relocateBatchFailedFmt    string
	relocateBatchAllFailedFmt string
	relocateTagWorktree       string
	relocateTagProject        string
	// A move the agent queued behind a running turn.
	relocatePendingNote     string
	relocateBatchPendingFmt string

	// Modals.
	sourceModalTitle   string
	sourceModalHint    string
	targetModalTitle   string
	targetModalHint    string
	renameModalTitle   string
	renameModalHint    string
	renamePlaceholder  string
	suggestionLoading  string
	suggestionPrefix   string
	suggestionAccept   string
	suggestionFailed   string
	deleteConfirmTitle string
	deleteConfirmBody  string
	// deleteConfirmBodyUndo is shown only for agents whose sessions another can
	// put back exactly. The two promises must never be swapped.
	deleteConfirmBodyUndo string
	fieldSource           string
	fieldTitle            string
	fieldDirectory        string
	choiceCancel          string
	choiceDelete          string

	// Action history overlay.
	historyModalTitle        string
	historyModalHint         string
	historyEmpty             string
	historyNotRecoverable    string
	historyNoSnapshot        string
	historyRevertUnsupported string
	historyRevertedFmt       string
	historyActionArchived    string
	historyActionUnarchived  string
	historyActionRenamed     string
	historyActionDeleted     string
	historyActionReverted    string
	historyRecoverable       string
	historyPruned            string

	// Batch rename.
	batchNeedsModel      string
	batchNeedsMarks      string
	batchMarksMissing    string
	batchCancelling      string
	batchNothingToRetry  string
	batchCancelFirst     string
	batchNoChanges       string
	batchRetryMissing    string
	batchModelUnchanged  string
	batchPartialFmt      string
	batchRenamedFmt      string
	batchAllFailedFmt    string
	batchSetNoneFmt      string
	batchNoneApplied     string
	someRowsFailed       string
	allRowsFailed        string
	rowNotInList         string
	rowRenameUnsupported string
	rowTitleMismatch     string
	batchTitle           string
	batchModelLabel      string
	batchModelHelp       string
	batchProgressFmt     string
	batchCancelProgress  string
	batchConcurrencyNote string
	batchCountsFmt       string
	batchMoreRowsFmt     string
	batchExpandHint      string
	batchRetryHintFmt    string
	batchModelSource     string
	batchModelTemporary  string
	rowFailed            string
	rowFrozen            string
	rowUnchanged         string
	defaultModel         string

	// Freeze reasons, keyed by the engine's identifier.
	freezeMissingCreatedAt   string
	freezeCancelled          string
	freezeDuplicateTitle     string
	freezeNotIndexed         string
	freezeCurrentSession     string
	freezeRenameUnsupported  string
	freezeSuggestUnsupported string

	// The footer key hints. The list footer is a fixed line of the keys used
	// on every session, because a footer assembled from every supported
	// action outgrew an ordinary terminal and was truncated — which hid
	// search and batch rather than the actions it was lengthened for. The
	// provider-dependent keys moved to the ? overlay, where they are still
	// filtered by what the selected provider actually supports.
	helpSource           string
	helpTarget           string
	helpPreview          string
	helpDelete           string
	helpRenameSuggestion string
	helpRename           string
	helpBatchModelList   string
	helpBatchModelTyped  string
	helpBatchRunning     string
	helpBatchReview      string
	helpSearch           string
	helpResume           string
	helpArchived         string
	helpDeleted          string
	helpFoldedBand       string
	helpHistory          string
	helpKeyWindow        string
	recentWindowChipFmt  string
	recentWindowHoursFmt string
	recentWindowAll      string
	helpListBase         string
	helpListNarrow       string
	helpListRename       string
	helpListArchive      string
	helpListRelocate     string
	helpListDelete       string
	helpRelocate         string
	helpRelocateForkOnly string

	// The ? overlay. Keys themselves are literal and stay untranslated; only
	// what they do is a sentence. The group names are what the person is
	// trying to do, not which part of the code handles the key.
	helpModalTitle   string
	helpModalHint    string
	helpModalClose   string
	helpModalMoreFmt string
	helpGroupBrowse  string
	helpGroupSession string
	helpGroupBatch   string
	helpKeyMove      string
	helpKeySource    string
	helpKeyScope     string
	helpKeySearch    string
	helpKeyRefresh   string
	helpKeyRedraw    string
	helpKeyOpen      string
	helpKeyHerdr     string
	herdrBusy        string
	helpKeyMigrate   string
	helpKeyPreview   string
	helpKeyMark      string
	helpKeyMarkAll   string
	helpKeyBatch     string
	helpKeyQuit      string
	helpKeyGroup     string
	helpKeyFold      string
	helpKeyHistory   string
	helpKeyUndo      string
	helpKeyCopy      string
	helpKeyHelp      string
	helpKeyClear     string

	// Setup, page one.
	setupAgentsTitle string
	setupAgentsHint  string
	setupCLIFound    string
	setupCLIMissing  string
	setupCLIWidth    int
	setupSessionsFmt string
	// setupSessionsCounting is the row before its count lands. A first run
	// has an empty index, so the number is read off the agent's own storage
	// while the page is up rather than reported as zero.
	setupSessionsCounting string
	setupNoData           string
	setupNameWidth        int
	setupUnavailable      string
	setupPickOne          string
	setupAgentsHelp       string
	setupFoldExpand       string
	setupFoldCollapse     string
	setupFoldLabelFmt     string
	// setupFoldLabelOneFmt is the same line when the fold holds exactly
	// one agent. English needs it; Chinese repeats the plural form.
	setupFoldLabelOneFmt string
	setupFoldHintFmt     string
	setupInterface       string

	// Setup, page two.
	setupTitleTitle     string
	setupTitleHint      string
	setupTitleNone      string
	setupTitleNoneHelp  string
	setupTitleOff       string
	setupTitleLanguage  string
	setupTitlePolicy    string
	setupTitleHelpModel string
	setupTitleHelpSave  string

	// The adapter rows. another writes a file into another agent's
	// configuration directory only when a row says so, so each row names the
	// directory it would write to and what is there now. The toggle key is a
	// number because the rows come and go with the agent selection, and a
	// row that prints its own digit cannot leave a stale key behind.
	setupPluginLabel         string
	setupPluginLabelPi       string
	setupPluginLabelAgy      string
	setupPluginLabelQwen     string
	setupPluginLabelClaude   string
	setupPluginLabelCrush    string
	setupPluginLabelOMP      string
	setupPluginLabelGrok     string
	setupRecallLabelClaude   string
	setupRecallLabelOpenCode string
	setupRecallLabelQwen     string
	setupPluginKey           string
	setupPluginName          string
	setupPluginState         string
	setupPluginPath          string
	setupPluginSaveHint      string
	setupPluginEnableHint    string
	setupPluginReviewHint    string
	setupPluginChecking      string
	setupPluginMissing       string
	setupPluginCurrent       string
	setupPluginOutdated      string
	setupPluginModified      string
	setupPluginAdoptable     string
	setupPluginForeign       string
	setupPluginKeep          string

	// Setup, page three, shared with the batch model picker.
	setupModelTitle       string
	setupModelHintFmt     string
	setupModelLoadingFmt  string
	setupModelBack        string
	setupModelLabel       string
	setupModelHelpBack    string
	setupModelHelpList    string
	setupModelMoreFmt     string
	setupMoreRowsFmt      string
	setupModelCustom      string
	setupModelFilter      string
	setupModelHelp        string
	modelListUnsupported  string
	modelListNoTitles     string
	modelListNotInstalled string
	modelListTimedOut     string
	modelListEmpty        string
	modelListFailedFmt    string
	suggestNoCreatedAt    string
	suggestNoTitles       string
	suggestNotInstalled   string
	suggestTimedOut       string
	suggestNoMatch        string
	suggestEmpty          string
	suggestDeclined       string
	suggestFailedFmt      string
	modelPlaceholder      string
}

// englishText is the default. It is also the reference: a new line is written
// here first, and the Chinese entry is a translation of it rather than the
// other way around, so the two never drift into different features.
var englishText = uiText{
	untitled:          "(untitled)",
	messageCountFmt:   "%d msg",
	messageCountWidth: 9,

	sourceArrow:    "← source ",
	targetArrow:    "target →",
	headerCountFmt: "  │   %s   │  ",
	scopeThis:      "this project",
	scopeTree:      "this tree",
	scopeAll:       "all projects",
	sourceAll:      "all agents",
	positionFmt:    "%s/%d",
	positionCapFmt: "%s/%d of %d",
	groupNoProject: "no directory",
	bandToday:      "Today",
	bandYesterday:  "Yesterday",
	bandThisWeek:   "Earlier this week",
	bandThisMonth:  "Earlier this month",
	bandOlder:      "Older",
	bandUnknown:    "undated",
	compactNow:     "now",
	groupOff:       "  Not grouped",
	groupByTree:    "  Grouped by directory",
	groupByDate:    "  Grouped by date",

	emptySearch:       "\n  No session matches",
	emptyProject:      "\n  No sessions in this project\n  Press f to see all",
	emptyProjectMoved: "  Earlier sessions are still under %s\n  Run `another paths` to follow them here",
	emptyAll:          "\n  No sessions",

	working:                    " working…",
	indexing:                   "indexing…",
	sessionCountFmt:            "%d sessions",
	sessionCountOneFmt:         "%d session",
	markedFmt:                  "%d marked · r rename · m move · a archive · d delete · → carry · esc",
	archiveNoneMarked:          "None of the marked sessions can be archived by its agent",
	deleteNoneMarked:           "None of the marked sessions can be deleted by its agent",
	copyNoneMarked:             "None of the marked sessions could be turned into a resume command",
	archiveBatchVerbArchived:   "Archived",
	archiveBatchVerbUnarchived: "Unarchived",
	batchVerbDeleted:           "Deleted",
	batchDoneFmt:               "%s %d",
	batchFailedSuffixFmt:       "  ·  failed %d: %s · failed rows stay marked",
	copyBatchDoneFmt:           "Copied %d resume commands",
	deleteConfirmBatchFmt:      "Delete %d sessions?",
	deleteConfirmBatchBody:     "Each session is deleted inside its own agent. Sessions another can restore are listed in the action history (h).",
	migrateNoneMarked:          "None of the marked sessions can be carried: they are all running now",
	batchSkippedSuffixFmt:      "  ·  %d skipped: %s could not",
	noneEligibleFmt:            "None of the marked sessions can be %s: %s could not",
	batchVerbArchive:           "archived",
	batchVerbDelete:            "deleted",
	migrateBatchHintFmt:        "%d marked sessions go to one agent. Nothing changes in the source until the target has them.",
	migrateSameAgent:           "already in that agent",

	cwdUnreadable:        "Could not read the current directory, showing every session: ",
	focusedPrefix:        "Opened ",
	archivedPrefix:       "Archived ",
	undoDeleteHint:       "  ·  u undo",
	historyNotRecorded:   "  ·  not recorded in history",
	restoredPrefix:       "Restored ",
	undoHint:             "  ·  u undo",
	unarchivedPrefix:     "Unarchived ",
	renamedPrefix:        "Renamed to ",
	deletedPrefix:        "Deleted ",
	copyHint:             "  ·  c copy",
	migratedPrefix:       "Migrated to ",
	alreadyPrefix:        "Already on ",
	warningsFmt:          "  ·  %d warning(s)",
	titleEmpty:           "A title cannot be empty",
	noSessionSelected:    "No session selected",
	resumeUnsupportedFmt: "%s cannot be opened directly",
	noResumeCommandFmt:   "%s has no resume command",
	projectUnknown:       "Could not determine the current project",
	resumeCopied:         "Resume command copied",
	resumeCopyFailed:     "No clipboard available; the command is on screen",
	cannotArchiveRunning: "The session running right now cannot be archived",
	archiveUnsupportedFm: "%s does not support archiving",
	cannotRenameRunning:  "The session running right now cannot be renamed",
	renameUnsupportedFmt: "%s does not support renaming",
	cannotDeleteRunning:  "The session running right now cannot be deleted",
	deleteUnsupportedFmt: "%s does not support deleting",
	terminalTooSmall:     "Terminal too small — resize to at least 48x20",

	cannotRelocateRunning:     "The session running right now cannot be relocated",
	relocateUnsupportedFmt:    "%s does not support relocating sessions",
	relocateSameDirectory:     "The session is already in that directory",
	forkedPrefix:              "Forked into ",
	movedPrefix:               "Moved to ",
	relocateModalTitle:        "Relocate session",
	relocateForkHint:          "Copy this session into another directory. The original stays where it is.",
	relocateMoveHint:          "Carry this session into another directory. The old directory no longer has it.",
	relocatePlaceholder:       "Target project directory",
	relocateChoiceFork:        "Fork",
	relocateChoiceMove:        "Move",
	relocateMoveUnsupported:   "%s cannot move a session",
	relocateNoneMarked:        "None of the marked sessions can be relocated by its agent",
	relocateBatchTitleFmt:     "Relocate %d sessions",
	relocateBatchHintFmt:      "%d marked sessions go to one directory. Press tab to fork or move.",
	relocateBatchSkippedFmt:   "%d marked sessions skipped: their agent cannot relocate",
	relocateCreateOffer:       "That directory does not exist — press enter again to create it",
	relocateBatchForkedFmt:    "Forked %d into %s",
	relocateBatchMovedFmt:     "Moved %d to %s",
	relocateBatchFailedFmt:    "  ·  failed %d: %s · failed rows stay marked, m retries",
	relocateBatchAllFailedFmt: "Relocate failed on %d: %s · marks kept, m retries",
	relocateTagWorktree:       "worktree",
	relocateTagProject:        "project",
	relocatePendingNote:       "queued: lands when the running turn ends",
	relocateBatchPendingFmt:   "  ·  %d queued: land when their running turn ends",

	sourceModalTitle:      "Source",
	sourceModalHint:       "Which agent is this session from?",
	targetModalTitle:      "Target",
	targetModalHint:       "Which agent should carry this session?",
	renameModalTitle:      "Rename session",
	renameModalHint:       "Written back as the source agent's own native title",
	renamePlaceholder:     "New session title",
	suggestionLoading:     "asking for a title…",
	suggestionPrefix:      "suggested ",
	suggestionAccept:      "  · tab accepts",
	suggestionFailed:      "no suggestion: ",
	deleteConfirmTitle:    "Delete session?",
	deleteConfirmBody:     "This deletes the original session inside the source agent. It cannot be undone.",
	deleteConfirmBodyUndo: "This deletes the original session inside the source agent. Press u to undo it now, or restore it later from the action history (h).",
	fieldSource:           "Source",
	fieldTitle:            "Title",
	fieldDirectory:        "Directory",
	choiceCancel:          "Cancel",
	choiceDelete:          "Delete",

	historyModalTitle:        "Action history",
	historyModalHint:         "Newest first. enter reverts the selected change.",
	historyEmpty:             "Nothing has been archived, renamed or deleted yet.",
	historyNotRecoverable:    "This change can no longer be reversed.",
	historyNoSnapshot:        "The deleted session's bytes are gone; it cannot be brought back.",
	historyRevertUnsupported: "This agent cannot reverse that change.",
	historyRevertedFmt:       "Reverted %s",
	historyActionArchived:    "archived",
	historyActionUnarchived:  "unarchived",
	historyActionRenamed:     "renamed",
	historyActionDeleted:     "deleted",
	historyActionReverted:    "reverted",
	historyRecoverable:       "reversible",
	historyPruned:            "no longer recoverable",

	batchNeedsModel:      "Configure a title model in setup before renaming in bulk",
	batchNeedsMarks:      "Mark sessions with x, then press r",
	batchMarksMissing:    "None of the marked sessions are in this list",
	batchCancelling:      "Cancelling the remaining rows…",
	batchNothingToRetry:  "No row is worth retrying",
	batchCancelFirst:     "Press esc to stop generating, then change the model",
	batchNoChanges:       "No title change to apply",
	batchRetryMissing:    "The rows to retry are no longer in this batch",
	batchModelUnchanged:  "Same model — keeping the current results",
	batchPartialFmt:      "Renamed %d, failed %d: %s · failed rows stay marked, r retries",
	batchRenamedFmt:      "Renamed %d",
	batchAllFailedFmt:    "Batch rename failed on %d: %s · marks kept, r retries",
	batchSetNoneFmt:      "%s none: %d failed, %s · marks kept",
	batchNoneApplied:     "No title change was applied",
	someRowsFailed:       "some rows failed",
	allRowsFailed:        "every row failed",
	rowNotInList:         "session is no longer in the list",
	rowRenameUnsupported: "source does not support renaming",
	rowTitleMismatch:     "title read back did not match",
	batchTitle:           "Rename sessions in bulk",
	batchModelLabel:      "Model",
	batchModelHelp:       "enter reruns on this model  ·  esc cancel",
	batchProgressFmt:     "generating %d/%d · esc cancels",
	batchCancelProgress:  "cancelling %d/%d · waiting for the rest to stop",
	batchConcurrencyNote: "4 at a time · every row is its own agent call, so slow is normal.",
	batchCountsFmt:       "%d to apply · %d frozen · %d failed · %d unchanged",
	batchMoreRowsFmt:     "+ %d more",
	batchExpandHint:      "e expands the rest",
	batchRetryHintFmt:    "r retries %d",
	batchModelSource:     "Written by",
	batchModelTemporary:  "  this run only",
	rowFailed:            "failed ",
	rowFrozen:            "frozen ",
	rowUnchanged:         "unchanged ",
	defaultModel:         "default model",

	freezeMissingCreatedAt:   "no creation time",
	freezeCancelled:          "cancelled",
	freezeDuplicateTitle:     "duplicate title in this batch",
	freezeNotIndexed:         "no longer in the index",
	freezeCurrentSession:     "this session is not renamed",
	freezeRenameUnsupported:  "source does not support renaming",
	freezeSuggestUnsupported: "agent cannot suggest titles",

	helpSource:           " ↑↓ source · →/enter apply · esc cancel",
	helpTarget:           " ↑↓ target · enter migrate · esc cancel",
	helpPreview:          " ↑↓ scroll · esc close",
	helpDelete:           " ←→ choose · enter confirm · esc cancel",
	helpRenameSuggestion: " type a title · tab uses the suggestion · enter save · esc cancel",
	helpRename:           " type a title · enter save · esc cancel",
	helpBatchModelList:   " ↑↓ model · type to filter · enter rerun · esc cancel",
	helpBatchModelTyped:  " type a model · enter rerun · esc cancel",
	helpBatchRunning:     " generating · esc stops the rest",
	helpBatchReview:      " enter apply · r retry failures · m change model · e expand rest · esc close",
	helpSearch:           " enter search · esc cancel",
	helpResume:           " enter open that agent · c copy command · esc keep browsing · q quit",
	helpArchived:         " a archive next · u undo · esc close · q quit",
	helpDeleted:          " u undo delete · esc keep it deleted · ↑↓ keep browsing",
	helpFoldedBand:       " z opens the group · ↑↓ move · ? keys",
	helpHistory:          " ↑↓ change · enter revert · esc close",
	helpKeyWindow:        "window: 90d → 24h, then all · T widens",
	recentWindowChipFmt:  "last %d days",
	recentWindowHoursFmt: "last %dh",
	recentWindowAll:      "all time",
	helpListBase:         " ↑↓ session · enter open · → other agent · space preview · / search · ? keys",
	helpListNarrow:       " enter open · → other agent · / search · ? keys",
	helpListRename:       "rename it (marked set if any)",
	helpListArchive:      "archive it (marked set if any)",
	helpListRelocate:     "send to another directory (marked set if any)",
	helpListDelete:       "delete it (marked set if any)",
	helpRelocate:         " type a directory · ↑↓ pick · → fill · tab fork/move · enter confirm · esc cancel",
	helpRelocateForkOnly: " type a directory · ↑↓ pick · → fill · enter fork · esc cancel",

	helpModalTitle:   "Keys",
	helpModalHint:    "Actions the selected agent cannot do are left out.",
	helpModalClose:   " ↑↓ scroll · esc close",
	helpModalMoreFmt: "↑↓  %d more",
	helpGroupBrowse:  "Browse",
	helpGroupSession: "This session",
	helpGroupBatch:   "Several at once",
	helpKeyMove:      "move through the list",
	helpKeySource:    "filter by agent",
	helpKeyScope:     "project or all projects",
	helpKeySearch:    "search titles and text · path:folder narrows",
	helpKeyRefresh:   "refresh",
	helpKeyRedraw:    "redraw screen",
	helpKeyOpen:      "open it where it lives",
	helpKeyHerdr:     "open in Herdr · local OpenCode only",
	herdrBusy:        "Opening in Herdr; wait before changing or resuming sessions",
	helpKeyMigrate:   "carry it to another agent",
	helpKeyPreview:   "preview the conversation",
	helpKeyMark:      "mark this one",
	helpKeyMarkAll:   "mark range from last mark, or toggle page",
	helpKeyBatch:     "retitle the marked ones",
	helpKeyQuit:      "quit",
	helpKeyGroup:     "group: off, date, dir",
	helpKeyFold:      "fold the group it is in",
	helpKeyHistory:   "action history",
	helpKeyUndo:      "undo archive / delete",
	helpKeyCopy:      "copy resume command",
	helpKeyHelp:      "open / close this keymap",
	helpKeyClear:     "clear marks / close",

	setupAgentsTitle:      "Choose your agents",
	setupAgentsHint:       "Space toggles an agent; Shift+↑↓ reorders them.",
	setupCLIFound:         "CLI found",
	setupCLIMissing:       "no CLI",
	setupCLIWidth:         11,
	setupSessionsFmt:      "%d sessions",
	setupSessionsCounting: "counting sessions…",
	setupNoData:           "no session data",
	setupNameWidth:        16,
	setupUnavailable:      "%s: no CLI and no session data found",
	setupPickOne:          "Choose at least one agent",
	setupAgentsHelp:       "↑↓ move  ·  space toggle  ·  enter next  ·  esc cancel",
	setupFoldExpand:       "expand",
	setupFoldCollapse:     "collapse",
	setupFoldLabelFmt:     "%s %d adapters, not tested each release",
	setupFoldLabelOneFmt:  "%s %d adapter, not tested each release",
	setupFoldHintFmt:      "  ·  space %s",
	setupInterface:        "Interface",

	setupTitleTitle:     "AI title suggestions",
	setupTitleHint:      "Which installed agent writes a title when you press r.",
	setupTitleNone:      "None of the selected agents has a CLI that can write titles, so this stays off.",
	setupTitleNoneHelp:  "enter save  ·  esc back",
	setupTitleOff:       "Off",
	setupTitleLanguage:  "Title language",
	setupTitlePolicy:    "Suggestions are off; the language is still shared with O2 and Pi native naming.",
	setupTitleHelpModel: "↑↓ agent  ·  ←→ language  ·  enter model  ·  esc back",
	setupTitleHelpSave:  "↑↓ agent  ·  ←→ language  ·  enter save  ·  esc back",

	setupPluginLabel:         "OpenCode title plugin",
	setupPluginLabelPi:       "Pi title extension",
	setupPluginLabelAgy:      "Antigravity title hooks",
	setupPluginLabelQwen:     "Qwen Code title hooks",
	setupPluginLabelClaude:   "Claude Code title hook",
	setupPluginLabelCrush:    "Crush title hook",
	setupPluginLabelOMP:      "OMP title extension",
	setupPluginLabelGrok:     "Grok Build title hook",
	setupRecallLabelClaude:   "Claude Code session @ mentions",
	setupRecallLabelOpenCode: "OpenCode session @ mentions",
	setupRecallLabelQwen:     "Qwen Code session @ mentions",
	setupPluginKey:           "Key",
	setupPluginName:          "Integration",
	setupPluginState:         "State",
	setupPluginPath:          "Path",
	setupPluginSaveHint:      "Save to update enabled integrations.",
	setupPluginEnableHint:    "Enable the integration, then save.",
	setupPluginReviewHint:    "Review edited integrations in the CLI.",
	setupPluginChecking:      "checking",
	setupPluginMissing:       "not installed",
	setupPluginCurrent:       "installed",
	setupPluginOutdated:      "update available",
	setupPluginModified:      "edited on disk; leaving it alone",
	setupPluginAdoptable:     "installed by hand; another can keep it current",
	setupPluginForeign:       "another plugin is already there",
	setupPluginKeep:          "installed; remove it with 'another integrations remove'",

	setupModelTitle:       "Which model writes the titles",
	setupModelHintFmt:     "The models %s reports; the default leaves the choice to that CLI.",
	setupModelLoadingFmt:  "asking %s for its models…",
	setupModelBack:        "esc back",
	setupModelLabel:       "Model",
	setupModelHelpBack:    "enter save  ·  esc back one step",
	setupModelHelpList:    "enter save  ·  esc back to the list",
	setupModelMoreFmt:     "+ %d more, keep typing to filter",
	setupMoreRowsFmt:      "  + %d more, ↑↓ scrolls",
	setupModelCustom:      "a model name you type",
	setupModelFilter:      "filter: ",
	setupModelHelp:        "↑↓ model  ·  type to filter  ·  enter save  ·  esc back",
	modelListUnsupported:  "%s cannot list its models",
	modelListNoTitles:     "%s cannot write titles",
	modelListNotInstalled: "%s is not installed",
	modelListTimedOut:     "%s took too long to answer",
	modelListEmpty:        "%s named no models",
	modelListFailedFmt:    "%s: %s",
	suggestNoCreatedAt:    "the session has no creation time",
	suggestNoTitles:       "%s cannot write titles",
	suggestNotInstalled:   "%s is not installed",
	suggestTimedOut:       "%s took too long to answer",
	suggestNoMatch:        "%s returned no title matching the policy",
	suggestEmpty:          "%s returned empty output",
	suggestDeclined:       "%s chose to keep the current title",
	suggestFailedFmt:      "%s: %s",
	modelPlaceholder:      "empty uses that CLI's default model",
}

// chineseText is the interface another shipped with before it had a second
// language. Full-width punctuation is deliberate: these are Chinese sentences,
// not English sentences with Chinese words in them.
var chineseText = uiText{
	untitled:          "(未命名)",
	messageCountFmt:   "%d条",
	messageCountWidth: 7,

	sourceArrow:    "← 来源 ",
	targetArrow:    "去向 →",
	headerCountFmt: "  │   %s   │  ",
	scopeThis:      "当前项目",
	scopeTree:      "本目录树",
	scopeAll:       "全部项目",
	sourceAll:      "全部 agent",
	positionFmt:    "%s/%d",
	positionCapFmt: "%s/%d，共 %d",
	groupNoProject: "无目录",
	bandToday:      "今天",
	bandYesterday:  "昨天",
	bandThisWeek:   "本周早些时候",
	bandThisMonth:  "本月早些时候",
	bandOlder:      "更早",
	bandUnknown:    "无日期",
	compactNow:     "刚刚",
	groupOff:       "  不分组",
	groupByTree:    "  按目录分组",
	groupByDate:    "  按日期分组",

	emptySearch:       "\n  没有匹配的会话",
	emptyProject:      "\n  当前项目没有会话\n  按 f 查看全部",
	emptyProjectMoved: "  早期会话还留在 %s\n  运行 `another paths` 把它们接回来",
	emptyAll:          "\n  没有会话",

	working:                    " 处理中…",
	indexing:                   "正在建立索引…",
	sessionCountFmt:            "%d 个会话",
	sessionCountOneFmt:         "%d 个会话",
	markedFmt:                  "已标记 %d 个 · r 重命名 · m 换目录 · a 归档 · d 删除 · → 交接 · esc 清除",
	archiveNoneMarked:          "标记的会话里没有能被其 agent 归档的",
	deleteNoneMarked:           "标记的会话里没有能被其 agent 删除的",
	copyNoneMarked:             "标记的会话都没能生成 resume 命令",
	archiveBatchVerbArchived:   "已归档",
	archiveBatchVerbUnarchived: "已取消归档",
	batchVerbDeleted:           "已删除",
	batchDoneFmt:               "%s %d",
	batchFailedSuffixFmt:       "  ·  失败 %d：%s · 失败的行保持标记",
	copyBatchDoneFmt:           "已复制 %d 条 resume 命令",
	deleteConfirmBatchFmt:      "删除 %d 条会话？",
	deleteConfirmBatchBody:     "每条都在它自己的 agent 里删除。another 能恢复的那些会出现在操作历史（h）中。",
	migrateNoneMarked:          "标记的会话都无法交接：它们都正在运行",
	batchSkippedSuffixFmt:      "  ·  跳过 %d 条：%s 做不到",
	noneEligibleFmt:            "标记的会话都无法%s：%s 做不到",
	batchVerbArchive:           "归档",
	batchVerbDelete:            "删除",
	migrateBatchHintFmt:        "已标记的 %d 条会话一起交给同一个 agent。目标拿到之前，来源不会被改动。",
	migrateSameAgent:           "已在该 agent 中",

	cwdUnreadable:        "无法读取当前目录，已显示全部会话：",
	focusedPrefix:        "已打开 ",
	archivedPrefix:       "已归档 ",
	undoDeleteHint:       "  ·  u 撤销",
	historyNotRecorded:   "  ·  未记入历史",
	restoredPrefix:       "已恢复 ",
	undoHint:             "  ·  u 撤销",
	unarchivedPrefix:     "已取消归档 ",
	renamedPrefix:        "已重命名为 ",
	deletedPrefix:        "已删除 ",
	copyHint:             "  ·  c 复制",
	migratedPrefix:       "已迁移到 ",
	alreadyPrefix:        "已存在于 ",
	warningsFmt:          "  ·  %d 条警告",
	titleEmpty:           "标题不能为空",
	noSessionSelected:    "没有选中的会话",
	resumeUnsupportedFmt: "%s 不支持直接进入",
	noResumeCommandFmt:   "%s 没有可用的 resume 命令",
	projectUnknown:       "无法确定当前项目",
	resumeCopied:         "已复制 resume 命令",
	resumeCopyFailed:     "没有可用剪贴板，命令已显示在屏幕上",
	cannotArchiveRunning: "不能归档当前正在运行的会话",
	archiveUnsupportedFm: "%s 不支持归档",
	cannotRenameRunning:  "不能重命名当前正在运行的会话",
	renameUnsupportedFmt: "%s 不支持重命名",
	cannotDeleteRunning:  "不能删除当前正在运行的会话",
	deleteUnsupportedFmt: "%s 不支持删除",
	terminalTooSmall:     "终端太小 — 请调整到至少 48x20",

	cannotRelocateRunning:     "不能移动当前正在运行的会话",
	relocateUnsupportedFmt:    "%s 不支持换目录",
	relocateSameDirectory:     "会话已经在这个目录里",
	forkedPrefix:              "已复制到 ",
	movedPrefix:               "已移动到 ",
	relocateModalTitle:        "会话换目录",
	relocateForkHint:          "把这条会话复制到另一个目录，原会话保持不动。",
	relocateMoveHint:          "把这条会话本身搬到另一个目录，原目录不再有它。",
	relocatePlaceholder:       "目标项目目录",
	relocateChoiceFork:        "复制",
	relocateChoiceMove:        "移动",
	relocateMoveUnsupported:   "%s 不支持移动",
	relocateNoneMarked:        "标记的会话都不支持换目录",
	relocateBatchTitleFmt:     "%d 条会话换目录",
	relocateBatchHintFmt:      "已标记的 %d 条会话一起换到同一个目录。tab 切换复制/移动。",
	relocateBatchSkippedFmt:   "跳过 %d 条：其 agent 不支持换目录",
	relocateCreateOffer:       "这个目录不存在 — 再按一次 enter 创建",
	relocateBatchForkedFmt:    "已复制 %d 条到 %s",
	relocateBatchMovedFmt:     "已移动 %d 条到 %s",
	relocateBatchFailedFmt:    "  ·  失败 %d 条：%s · 失败行仍有标记，m 重试",
	relocateBatchAllFailedFmt: "换目录失败 %d 条：%s · 标记保留，m 重试",
	relocateTagWorktree:       "worktree",
	relocateTagProject:        "项目",
	relocatePendingNote:       "已排队：当前这一轮结束后生效",
	relocateBatchPendingFmt:   "  ·  %d 条已排队：当前这一轮结束后生效",

	sourceModalTitle:      "选择来源",
	sourceModalHint:       "会话来自哪个 agent？",
	targetModalTitle:      "选择去向",
	targetModalHint:       "把这条会话带到哪个 agent？",
	renameModalTitle:      "重命名会话",
	renameModalHint:       "写回来源 agent 的原生标题",
	renamePlaceholder:     "新的会话标题",
	suggestionLoading:     "AI 建议生成中…",
	suggestionPrefix:      "建议 ",
	suggestionAccept:      "  · tab 接受",
	suggestionFailed:      "建议不可用：",
	deleteConfirmTitle:    "删除会话？",
	deleteConfirmBody:     "该操作会删除来源 agent 中的原始会话，无法撤销。",
	deleteConfirmBodyUndo: "该操作会删除来源 agent 中的原始会话。现在按 u 可撤销，之后也可以在操作历史（h）里恢复。",
	fieldSource:           "来源",
	fieldTitle:            "标题",
	fieldDirectory:        "目录",
	choiceCancel:          "取消",
	choiceDelete:          "删除",

	historyModalTitle:        "操作历史",
	historyModalHint:         "最新在前。回车撤销所选改动。",
	historyEmpty:             "还没有归档、重命名或删除过。",
	historyNotRecoverable:    "这条改动已无法撤销。",
	historyNoSnapshot:        "被删除会话的字节已不在，无法恢复。",
	historyRevertUnsupported: "该 agent 无法撤销这条改动。",
	historyRevertedFmt:       "已撤销 %s",
	historyActionArchived:    "归档",
	historyActionUnarchived:  "取消归档",
	historyActionRenamed:     "重命名",
	historyActionDeleted:     "删除",
	historyActionReverted:    "已撤销",
	historyRecoverable:       "可撤销",
	historyPruned:            "已无法恢复",

	batchNeedsModel:      "先在设置里配置标题模型，才能批量命名",
	batchNeedsMarks:      "x 标记会话后，再按 r 批量命名",
	batchMarksMissing:    "标记的会话都不在当前列表中",
	batchCancelling:      "正在取消剩余任务…",
	batchNothingToRetry:  "没有可重试的行",
	batchCancelFirst:     "先 esc 取消生成，再换模型",
	batchNoChanges:       "没有可应用的标题变更",
	batchRetryMissing:    "重试的会话都不在这批里了",
	batchModelUnchanged:  "模型未变，保留现有结果",
	batchPartialFmt:      "已重命名 %d 条，失败 %d 条：%s · 失败行仍有标记，按 r 重试",
	batchRenamedFmt:      "已重命名 %d 条",
	batchAllFailedFmt:    "批量重命名失败 %d 条：%s · 标记保留，按 r 重试",
	batchSetNoneFmt:      "%s 0 条：%d 条失败，%s · 标记保留",
	batchNoneApplied:     "没有应用任何标题变更",
	someRowsFailed:       "部分行失败",
	allRowsFailed:        "全部失败",
	rowNotInList:         "会话已不在列表中",
	rowRenameUnsupported: "该来源不支持重命名",
	rowTitleMismatch:     "回读标题不一致",
	batchTitle:           "批量命名会话",
	batchModelLabel:      "模型",
	batchModelHelp:       "enter 换模型并重跑  ·  esc 取消",
	batchProgressFmt:     "正在生成 %d/%d · esc 取消",
	batchCancelProgress:  "正在取消 %d/%d · 等待剩余任务退出",
	batchConcurrencyNote: "4 路并发 · 每条都是独立的 agent 调用，慢是正常的。",
	batchCountsFmt:       "可应用 %d 条 · 冻结 %d · 失败 %d · 无变化 %d",
	batchMoreRowsFmt:     "+ 还有 %d 条",
	batchExpandHint:      "e 展开其余行",
	batchRetryHintFmt:    "r 重试 %d 行",
	batchModelSource:     "模型来源",
	batchModelTemporary:  "  本次临时",
	rowFailed:            "失败 ",
	rowFrozen:            "冻结 ",
	rowUnchanged:         "无变化 ",
	defaultModel:         "默认模型",

	freezeMissingCreatedAt:   "缺少创建时间",
	freezeCancelled:          "已取消",
	freezeDuplicateTitle:     "批内标题重复",
	freezeNotIndexed:         "会话已不在索引中",
	freezeCurrentSession:     "当前会话不改名",
	freezeRenameUnsupported:  "该来源不支持重命名",
	freezeSuggestUnsupported: "该 agent 不支持标题建议",

	helpSource:           " ↑↓ 选来源 · →/enter 应用 · esc 取消",
	helpTarget:           " ↑↓ 选去向 · enter 迁移 · esc 取消",
	helpPreview:          " ↑↓ 滚动 · esc 关闭",
	helpDelete:           " ←→ 选择 · enter 确认 · esc 取消",
	helpRenameSuggestion: " 输入新标题 · tab 用建议 · enter 保存 · esc 取消",
	helpRename:           " 输入新标题 · enter 保存 · esc 取消",
	helpBatchModelList:   " ↑↓ 选模型 · 输入过滤 · enter 换模型重跑 · esc 取消",
	helpBatchModelTyped:  " 输入模型名 · enter 换模型重跑 · esc 取消",
	helpBatchRunning:     " 生成中 · esc 取消剩余任务",
	helpBatchReview:      " enter 应用变更 · r 重试失败 · m 换模型 · e 展开其余 · esc 关闭",
	helpSearch:           " enter 搜索 · esc 取消",
	helpResume:           " enter 进入该 agent · c 复制命令 · esc 继续浏览 · q 退出",
	helpArchived:         " a 继续归档 · u 撤销 · esc 返回列表 · q 退出",
	helpDeleted:          " u 撤销删除 · esc 保持删除 · ↑↓ 继续浏览",
	helpFoldedBand:       " z 展开该分组 · ↑↓ 移动 · ? 快捷键",
	helpHistory:          " ↑↓ 选择 · 回车撤销 · esc 关闭",
	helpKeyWindow:        "时间窗：90 天 → 24 小时，再按全部 · T 放宽",
	recentWindowChipFmt:  "最近 %d 天",
	recentWindowHoursFmt: "最近 %d 小时",
	recentWindowAll:      "全部时间",
	helpListBase:         " ↑↓ 选会话 · enter 进入 · → 跨 agent · space 预览 · / 搜索 · ? 快捷键",
	helpListNarrow:       " enter 进入 · → 跨 agent · / 搜索 · ? 快捷键",
	helpListRename:       "重命名（有标记时批量）",
	helpListArchive:      "归档（有标记时批量）",
	helpListRelocate:     "换到另一个目录（有标记时按标记集）",
	helpListDelete:       "删除（有标记时批量）",
	helpModalTitle:       "快捷键",
	helpModalHint:        "当前 agent 不支持的操作不会列出。",
	helpModalClose:       " ↑↓ 滚动 · esc 关闭",
	helpModalMoreFmt:     "↑↓  还有 %d 行",
	helpGroupBrowse:      "浏览",
	helpGroupSession:     "当前会话",
	helpGroupBatch:       "批量",
	helpKeyMove:          "上下选会话",
	helpKeySource:        "按 agent 筛选",
	helpKeyScope:         "本项目或全部项目",
	helpKeySearch:        "搜索标题和消息 · path:目录再收窄",
	helpKeyRefresh:       "刷新",
	helpKeyRedraw:        "重绘画面",
	helpKeyOpen:          "在原 agent 里打开",
	helpKeyHerdr:         "在 Herdr 打开 · 仅本机 OpenCode",
	herdrBusy:            "正在 Herdr 打开；请等待后再修改或恢复会话",
	helpKeyMigrate:       "迁移到另一个 agent",
	helpKeyPreview:       "预览对话",
	helpKeyMark:          "标记这一条",
	helpKeyMarkAll:       "从上次标记处选一段，或全选／全清当前屏",
	helpKeyBatch:         "给标记的会话重起标题",
	helpKeyQuit:          "退出",
	helpKeyGroup:         "分组：关 / 日期 / 目录",
	helpKeyFold:          "折叠它所在的分组",
	helpKeyHistory:       "操作历史",
	helpKeyUndo:          "撤销归档 / 删除",
	helpKeyCopy:          "复制 resume 命令",
	helpKeyHelp:          "打开 / 关闭这份键表",
	helpKeyClear:         "清除标记 / 关闭",

	helpRelocate:         " 输入目录 · ↑↓ 选择 · → 填入 · tab 复制/移动 · enter 确认 · esc 取消",
	helpRelocateForkOnly: " 输入目录 · ↑↓ 选择 · → 填入 · enter 复制 · esc 取消",

	setupAgentsTitle:      "选择你使用的 agent",
	setupAgentsHint:       "Space 开关 agent；Shift+↑↓ 调整显示顺序。",
	setupCLIFound:         "CLI 已安装",
	setupCLIMissing:       "CLI 未安装",
	setupCLIWidth:         12,
	setupSessionsFmt:      "%d 个会话",
	setupSessionsCounting: "正在统计会话…",
	setupNoData:           "无会话数据",
	setupNameWidth:        16,
	setupUnavailable:      "%s 未检测到 CLI 或会话数据",
	setupPickOne:          "至少选择一个 agent",
	setupAgentsHelp:       "↑↓ 移动  ·  space 开关  ·  enter 下一步  ·  esc 取消",
	setupFoldExpand:       "展开",
	setupFoldCollapse:     "收起",
	setupFoldLabelFmt:     "%s 其他 %d 个兼容适配（非每次发布实测）",
	setupFoldLabelOneFmt:  "%s 其他 %d 个兼容适配（非每次发布实测）",
	setupFoldHintFmt:      "  ·  space %s",
	setupInterface:        "界面语言",

	setupTitleTitle:     "重命名时的 AI 标题建议",
	setupTitleHint:      "按 r 时调用哪个已装 agent 生成候选标题。",
	setupTitleNone:      "已选的 agent 里没有能生成标题的 CLI，此功能保持关闭。",
	setupTitleNoneHelp:  "enter 保存  ·  esc 返回",
	setupTitleOff:       "不启用",
	setupTitleLanguage:  "标题语言",
	setupTitlePolicy:    "建议模型关闭；语言仍供 O2／Pi 原生命名共用。",
	setupTitleHelpModel: "↑↓ 选 agent  ·  ←→ 选语言  ·  enter 选模型  ·  esc 返回",
	setupTitleHelpSave:  "↑↓ 选 agent  ·  ←→ 选语言  ·  enter 保存  ·  esc 返回",

	setupPluginLabel:         "OpenCode 标题插件",
	setupPluginLabelPi:       "Pi 标题扩展",
	setupPluginLabelAgy:      "Antigravity 标题钩子",
	setupPluginLabelQwen:     "Qwen Code 标题钩子",
	setupPluginLabelClaude:   "Claude Code 标题钩子",
	setupPluginLabelCrush:    "Crush 标题钩子",
	setupPluginLabelOMP:      "OMP 标题扩展",
	setupPluginLabelGrok:     "Grok Build 标题钩子",
	setupRecallLabelClaude:   "Claude Code 会话 @ 引用",
	setupRecallLabelOpenCode: "OpenCode 会话 @ 引用",
	setupRecallLabelQwen:     "Qwen Code 会话 @ 引用",
	setupPluginKey:           "键",
	setupPluginName:          "集成",
	setupPluginState:         "状态",
	setupPluginPath:          "路径",
	setupPluginSaveHint:      "保存后更新已启用的集成。",
	setupPluginEnableHint:    "启用集成后保存。",
	setupPluginReviewHint:    "请在命令行检查已改动的集成。",
	setupPluginChecking:      "检测中",
	setupPluginMissing:       "未安装",
	setupPluginCurrent:       "已安装",
	setupPluginOutdated:      "有更新",
	setupPluginModified:      "文件已被改动，保持原样",
	setupPluginAdoptable:     "此前手工安装，可交给 another 维护",
	setupPluginForeign:       "该目录已有别的插件",
	setupPluginKeep:          "仍在，可用 another integrations remove 移除",

	setupModelTitle:       "用哪个模型写标题",
	setupModelHintFmt:     "%s 报告的可用模型，留在默认即由该 CLI 自己决定。",
	setupModelLoadingFmt:  "正在向 %s 获取模型列表…",
	setupModelBack:        "esc 返回",
	setupModelLabel:       "模型",
	setupModelHelpBack:    "enter 保存  ·  esc 返回上一步",
	setupModelHelpList:    "enter 保存  ·  esc 回到列表",
	setupModelMoreFmt:     "+ 还有 %d 个，继续输入可过滤",
	setupMoreRowsFmt:      "  + 还有 %d 个，↑↓ 滚动",
	setupModelCustom:      "自定义模型名",
	setupModelFilter:      "过滤：",
	setupModelHelp:        "↑↓ 选模型  ·  输入过滤  ·  enter 保存  ·  esc 返回",
	modelListUnsupported:  "%s 不支持列出模型",
	modelListNoTitles:     "%s 不能生成标题",
	modelListNotInstalled: "%s 未安装",
	modelListTimedOut:     "%s 获取模型超时",
	modelListEmpty:        "%s 没有返回可用模型",
	modelListFailedFmt:    "%s：%s",
	suggestNoCreatedAt:    "会话缺少创建时间",
	suggestNoTitles:       "%s 不能生成标题",
	suggestNotInstalled:   "%s 未安装",
	suggestTimedOut:       "%s 生成超时",
	suggestNoMatch:        "%s 未返回符合标题规则的建议",
	suggestEmpty:          "%s 未返回任何输出",
	suggestDeclined:       "%s 选择保留原有标题",
	suggestFailedFmt:      "%s：%s",
	modelPlaceholder:      "留空用该 CLI 的默认模型",
}

// txt is what every screen reads. It is a package-level value for the same
// reason the resolved language is: the words are needed in delegates, free
// functions, and two separate Bubble Tea programs, and a parameter threaded
// through all of them would only restate what one process-wide preference
// already decided.
var txt = &englishText

// SetLanguage resolves the stored preference into the language every screen
// and the Pi bridge turn will speak. It is called once, on startup, with
// whatever configuration held — including nothing at all, which is auto.
func SetLanguage(preference string) {
	applyLanguage(i18n.Lang(preference))
}

// applyLanguage points the interface at one of the catalogs. It returns the
// previous language so a caller that switches temporarily — a test rendering
// both, mostly — can put it back.
func applyLanguage(l i18n.Lang) i18n.Lang {
	previous := i18n.SetCurrent(l)
	switch i18n.Current() {
	case i18n.LangChinese:
		txt = &chineseText
	default:
		txt = &englishText
	}
	return previous
}

// listErrorText says why a model listing failed, in the current language. An
// error from anywhere else is shown as itself: the picker's own failures are
// the ones another wrote, and a CLI's message is the CLI's to word.
func listErrorText(err error) string {
	var listErr *titler.ListError
	if !errors.As(err, &listErr) {
		return err.Error()
	}
	switch listErr.Reason {
	case titler.ListUnsupported:
		return fmt.Sprintf(txt.modelListUnsupported, listErr.Command)
	case titler.ListNoTitles:
		return fmt.Sprintf(txt.modelListNoTitles, listErr.Command)
	case titler.ListNotInstalled:
		return fmt.Sprintf(txt.modelListNotInstalled, listErr.Command)
	case titler.ListTimedOut:
		return fmt.Sprintf(txt.modelListTimedOut, listErr.Command)
	case titler.ListEmpty:
		return fmt.Sprintf(txt.modelListEmpty, listErr.Command)
	default:
		return fmt.Sprintf(txt.modelListFailedFmt, listErr.Command, listErr.Detail)
	}
}

// suggestErrorText says why one title suggestion failed, in the current
// language. It is shown under the rename box and beside a failed batch row.
func suggestErrorText(err error) string {
	var suggestErr *titler.SuggestError
	if !errors.As(err, &suggestErr) {
		return err.Error()
	}
	switch suggestErr.Reason {
	case titler.SuggestNoCreatedAt:
		return txt.suggestNoCreatedAt
	case titler.SuggestNoTitles:
		return fmt.Sprintf(txt.suggestNoTitles, suggestErr.Command)
	case titler.SuggestNotInstalled:
		return fmt.Sprintf(txt.suggestNotInstalled, suggestErr.Command)
	case titler.SuggestTimedOut:
		return fmt.Sprintf(txt.suggestTimedOut, suggestErr.Command)
	case titler.SuggestNoMatchingTitle:
		return fmt.Sprintf(txt.suggestNoMatch, suggestErr.Command)
	case titler.SuggestEmptyOutput:
		return fmt.Sprintf(txt.suggestEmpty, suggestErr.Command)
	case titler.SuggestDeclined:
		return fmt.Sprintf(txt.suggestDeclined, suggestErr.Command)
	default:
		return fmt.Sprintf(txt.suggestFailedFmt, suggestErr.Command, suggestErr.Detail)
	}
}

// freezeText says why a row was refused, in the current language. An
// identifier with no translation is shown as itself rather than dropped: a row
// with a blank reason would look like a bug in the batch rather than in this
// table.
func freezeText(reason titler.FreezeReason) string {
	switch reason {
	case titler.FreezeMissingCreatedAt:
		return txt.freezeMissingCreatedAt
	case titler.FreezeCancelled:
		return txt.freezeCancelled
	case titler.FreezeDuplicateTitle:
		return txt.freezeDuplicateTitle
	case titler.FreezeNotIndexed:
		return txt.freezeNotIndexed
	case titler.FreezeCurrentSession:
		return txt.freezeCurrentSession
	case titler.FreezeRenameUnsupported:
		return txt.freezeRenameUnsupported
	case titler.FreezeSuggestUnsupported:
		return txt.freezeSuggestUnsupported
	default:
		return string(reason)
	}
}
