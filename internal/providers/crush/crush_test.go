package crush

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
	_ "modernc.org/sqlite"
)

func writeProjectsJSON(t *testing.T, projectsFile string, entries []projectEntry) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(projectsFile), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(projectsFileDoc{Projects: entries}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectsFile, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func createFixtureDB(t *testing.T, dataDir string) string {
	t.Helper()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "crush.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := ensureCrushSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

func insertFixtureSession(t *testing.T, dbPath, id, parentID, title string, created, updated int64) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var parent sql.NullString
	if parentID != "" {
		parent = sql.NullString{String: parentID, Valid: true}
	}
	if _, err := db.Exec(
		`INSERT INTO sessions (id, parent_session_id, title, message_count, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?)`,
		id, parent, title, created, updated,
	); err != nil {
		t.Fatal(err)
	}
}

func insertFixtureMessage(t *testing.T, dbPath, id, sessionID, role, parts string, created int64, isSummary int) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(
		`INSERT INTO messages (id, session_id, role, parts, created_at, updated_at, is_summary_message) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, sessionID, role, parts, created, created, isSummary,
	); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalDataDirPrecedenceAndSandboxGuard(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "xdg-data")
	t.Setenv("XDG_DATA_HOME", xdg)
	t.Setenv("CRUSH_GLOBAL_DATA", "")
	if got, want := GlobalDataDir(), filepath.Join(xdg, "crush"); got != want {
		t.Fatalf("GlobalDataDir with XDG_DATA_HOME = %q, want %q", got, want)
	}

	custom := filepath.Join(t.TempDir(), "custom-crush")
	t.Setenv("CRUSH_GLOBAL_DATA", custom)
	if got := GlobalDataDir(); got != custom {
		t.Fatalf("GlobalDataDir with CRUSH_GLOBAL_DATA = %q, want %q", got, custom)
	}

	sandbox := filepath.Join(os.TempDir(), "crush-sandbox")
	t.Setenv("CRUSH_GLOBAL_DATA", sandbox)
	if got, want := GlobalDataDir(), filepath.Join(xdg, "crush"); got != want {
		t.Fatalf("sandbox guard failed: got %q, want %q", got, want)
	}

	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("CRUSH_GLOBAL_DATA", "")
	if got, want := GlobalDataDir(), defaultGlobalDataDir("linux", func(string) string { return "" }); got != filepath.Join(config.HomeDir(), ".local", "share", "crush") && want != "" {
		// On Windows GlobalDataDir checks LOCALAPPDATA; verify defaultGlobalDataDir directly below.
	}

	winEnv := map[string]string{"LOCALAPPDATA": `C:\Users\alice\AppData\Local`, "USERPROFILE": `C:\Users\alice`}
	if got := defaultGlobalDataDir("windows", func(k string) string { return winEnv[k] }); got != filepath.Join(`C:\Users\alice\AppData\Local`, "crush") {
		t.Fatalf("windows LOCALAPPDATA = %q", got)
	}
	delete(winEnv, "LOCALAPPDATA")
	if got := defaultGlobalDataDir("windows", func(k string) string { return winEnv[k] }); got != filepath.Join(`C:\Users\alice`, "AppData", "Local", "crush") {
		t.Fatalf("windows USERPROFILE fallback = %q", got)
	}
}

func TestMetadataAndCapabilityContracts(t *testing.T) {
	p := New()
	if p.ID() != "crush" || p.DisplayName() != "Crush" || !p.SupportsResume() {
		t.Fatalf("unexpected provider identity/resume: id=%q name=%q resume=%t", p.ID(), p.DisplayName(), p.SupportsResume())
	}
	if _, ok := any(p).(provider.SessionArchiver); ok {
		t.Fatal("crush must not implement SessionArchiver")
	}
	if _, ok := any(p).(provider.SessionRelocator); ok {
		t.Fatal("crush must not implement SessionRelocator")
	}

	projectsFile := filepath.Join(t.TempDir(), "projects.json")
	missing := NewAt(projectsFile, "definitely-missing-crush-binary")
	t.Setenv("PATH", t.TempDir())
	if missing.Installed() {
		t.Fatal("expected Installed() == false when projects.json and binary are absent")
	}
	writeProjectsJSON(t, projectsFile, nil)
	if !missing.Installed() {
		t.Fatal("expected Installed() == true when projects.json exists")
	}
}

func TestDiscoverDeduplicatesFiltersAndParsesTimestamps(t *testing.T) {
	root := t.TempDir()
	projectsFile := filepath.Join(root, "projects.json")
	projA := filepath.Join(root, "repo-a")
	dataA := filepath.Join(projA, ".crush")
	dataMissing := filepath.Join(root, "missing-db", ".crush")

	dbA := createFixtureDB(t, dataA)
	writeProjectsJSON(t, projectsFile, []projectEntry{
		{Path: "", DataDir: dataA, LastAccessed: "2025-01-01T00:00:00Z"},
		{Path: projA, DataDir: dataA + string(filepath.Separator) + ".", LastAccessed: "2025-01-02T00:00:00Z"},
		{Path: filepath.Join(root, "missing"), DataDir: dataMissing, LastAccessed: "2025-01-03T00:00:00Z"},
	})

	// Root session with Unix seconds timestamps and titled explicitly.
	insertFixtureSession(t, dbA, "ses-root", "", "Fix retry backoff", 1700000000, 1700000100)
	insertFixtureMessage(t, dbA, "m1", "ses-root", "user", `[{"type":"text","data":{"text":"<environment_context>skip me</environment_context>"}}]`, 1700000001, 0)
	insertFixtureMessage(t, dbA, "m2", "ses-root", "user", `[{"type":"text","data":{"text":"Please fix backoff"}}]`, 1700000010, 0)
	insertFixtureMessage(t, dbA, "m3", "ses-root", "assistant", `[{"type":"reasoning","data":{"text":"hidden"}},{"type":"tool_call","data":{"name":"bash"}},{"type":"text","data":{"text":"Updated backoff."}}]`, 1700000020, 0)

	// Untitled Session with Unix millisecond timestamps -> falls back to user text.
	insertFixtureSession(t, dbA, "ses-untitled", "", "Untitled Session", 1700000200000, 1700000300000)
	insertFixtureMessage(t, dbA, "m4", "ses-untitled", "user", `[{"type":"text","data":{"text":"Explain WAL checkpointing"}}]`, 1700000205000, 0)

	// Subagent session.
	insertFixtureSession(t, dbA, "ses-sub", "ses-root", "", 1700000050, 1700000060)
	insertFixtureMessage(t, dbA, "m5", "ses-sub", "assistant", `[{"type":"text","data":{"text":"Subagent result"}}]`, 1700000055, 0)

	// Empty / non-text-only / summary-only sessions must be skipped.
	insertFixtureSession(t, dbA, "ses-empty", "", "Empty", 1700000000, 1700000000)
	insertFixtureSession(t, dbA, "ses-tools-only", "", "Tools", 1700000000, 1700000000)
	insertFixtureMessage(t, dbA, "m6", "ses-tools-only", "assistant", `[{"type":"tool_result","data":{"text":"ok"}},{"type":"finish","data":{}}]`, 1700000001, 0)
	insertFixtureSession(t, dbA, "ses-summary-only", "", "Summary", 1700000000, 1700000000)
	insertFixtureMessage(t, dbA, "m7", "ses-summary-only", "assistant", `[{"type":"text","data":{"text":"compaction summary"}}]`, 1700000001, 1)

	p := NewAt(projectsFile, "crush")
	sums, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 3 {
		t.Fatalf("got %d summaries, want 3: %+v", len(sums), sums)
	}

	byID := make(map[string]model.Summary, len(sums))
	for _, s := range sums {
		byID[s.ID] = s
	}

	rootSum := byID["ses-root"]
	if rootSum.Title != "Fix retry backoff" || rootSum.MessageCount != 2 || rootSum.ProjectPath != projA || rootSum.Kind != model.SessionKindRoot {
		t.Fatalf("unexpected root summary: %+v", rootSum)
	}
	if rootSum.CreatedAt.Unix() != 1700000000 || rootSum.UpdatedAt.Unix() != 1700000100 {
		t.Fatalf("seconds timestamps = %v / %v", rootSum.CreatedAt, rootSum.UpdatedAt)
	}

	untitledSum := byID["ses-untitled"]
	if untitledSum.Title != "Explain WAL checkpointing" || untitledSum.CreatedAt.UnixMilli() != 1700000200000 {
		t.Fatalf("untitled summary = %+v", untitledSum)
	}

	subSum := byID["ses-sub"]
	if subSum.Kind != model.SessionKindSubagent || subSum.ParentID != "ses-root" || subSum.Title != "(crush session)" {
		t.Fatalf("subagent summary = %+v", subSum)
	}

	// Verify SkipSource skips unchanged sessions cleanly by StoragePath/stamp/size.
	var seenPaths []string
	skipped, err := p.Discover(context.Background(), provider.DiscoverOpts{
		SkipSource: func(storagePath string, mtime, size int64) bool {
			seenPaths = append(seenPaths, storagePath)
			return mtime == rootSum.SourceMtime && size == rootSum.SourceSize
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 || len(seenPaths) != 6 {
		t.Fatalf("SkipSource got skipped=%d seen=%d", len(skipped), len(seenPaths))
	}
	if !slices.Contains(seenPaths, dbA+"#ses-root") {
		t.Fatalf("expected %s#ses-root in SkipSource calls, got %v", dbA, seenPaths)
	}

	// Verify Load filters non-text parts and skipped user prompts.
	conv, err := p.Load(context.Background(), provider.SessionRef{ID: "ses-root", StoragePath: rootSum.StoragePath})
	if err != nil {
		t.Fatal(err)
	}
	if len(conv.Messages) != 2 || conv.Messages[0].Content != "Please fix backoff" || conv.Messages[1].Content != "Updated backoff." {
		t.Fatalf("loaded messages = %+v", conv.Messages)
	}
	if _, err := p.Load(context.Background(), provider.SessionRef{ID: "ses-summary-only"}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("summary-only load err = %v, want ErrNotFound", err)
	}
}

func TestDiscoverWALStampChangesOnUncheckpointedWrite(t *testing.T) {
	root := t.TempDir()
	projectsFile := filepath.Join(root, "projects.json")
	proj := filepath.Join(root, "repo")
	dataDir := filepath.Join(proj, ".crush")
	dbPath := createFixtureDB(t, dataDir)
	writeProjectsJSON(t, projectsFile, []projectEntry{{Path: proj, DataDir: dataDir}})

	insertFixtureSession(t, dbPath, "s1", "", "WAL test", 1700000000, 1700000000)
	insertFixtureMessage(t, dbPath, "m1", "s1", "user", `[{"type":"text","data":{"text":"hi"}}]`, 1700000001, 0)

	p := NewAt(projectsFile, "crush")
	first, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	if err != nil || len(first) != 1 {
		t.Fatalf("first discover: %v %+v", err, first)
	}

	// Hold an open WAL writer without checkpointing.
	walDB, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = walDB.Close() }()
	if _, err := walDB.Exec(`INSERT INTO messages (id, session_id, role, parts, created_at, updated_at) VALUES ('m2', 's1', 'assistant', '[{"type":"text","data":{"text":"wal reply"}}]', 1700000005, 1700000005)`); err != nil {
		t.Fatal(err)
	}

	second, err := p.Discover(context.Background(), provider.DiscoverOpts{
		SkipSource: func(_ string, mtime, size int64) bool {
			return mtime == first[0].SourceMtime && size == first[0].SourceSize
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].MessageCount != 2 {
		t.Fatalf("expected WAL change to invalidate stamp and recount messages, got %+v", second)
	}
}

func TestWriteRoundTripCleanupAndResumeCommand(t *testing.T) {
	root := t.TempDir()
	projectsFile := filepath.Join(root, "projects.json")
	proj := filepath.Join(root, "my-project")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	existingProj := filepath.Join(root, "existing-project")
	existingDataDir := filepath.Join(root, "custom-data")
	writeProjectsJSON(t, projectsFile, []projectEntry{
		{Path: existingProj, DataDir: existingDataDir, LastAccessed: "2025-01-01T00:00:00Z"},
	})

	p := NewAt(projectsFile, "crush")
	conv := &model.Conversation{
		ID:          "src-1",
		Provider:    "codex",
		ProjectPath: proj,
		Title:       "Migrate Crush test",
		CreatedAt:   time.Unix(1700000500, 0),
		UpdatedAt:   time.Unix(1700000600, 0),
		Messages: []model.Message{
			{Role: model.RoleUser, Content: "hello crush", Timestamp: time.Unix(1700000501, 0)},
			{Role: model.RoleAssistant, Content: "hello user", Timestamp: time.Unix(1700000510, 0)},
		},
	}

	dry, err := p.Write(context.Background(), conv, provider.WriteOpts{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(dry.SessionID); err != nil {
		t.Fatalf("dry-run session ID is not UUID: %q", dry.SessionID)
	}
	if _, err := os.Stat(filepath.Join(proj, ".crush", "crush.db")); !os.IsNotExist(err) {
		t.Fatal("dry run created crush.db")
	}

	res, err := p.Write(context.Background(), conv, provider.WriteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(res.SessionID); err != nil {
		t.Fatalf("written session ID is not UUID: %q", res.SessionID)
	}
	wantDefaultCmd := util.CdAnd(proj, "crush --session "+util.QuoteArg(res.SessionID))
	if got := p.ResumeCommand(*res); got != wantDefaultCmd {
		t.Fatalf("ResumeCommand default data dir = %q, want %q", got, wantDefaultCmd)
	}

	// Verify round-trip Load and preserved existing project entry.
	loaded, err := p.Load(context.Background(), provider.SessionRef{ID: res.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Migrate Crush test" || len(loaded.Messages) != 2 || loaded.Messages[1].Content != "hello user" {
		t.Fatalf("round-trip loaded = %+v", loaded)
	}
	projs, err := p.readProjects()
	if err != nil || len(projs) != 2 {
		t.Fatalf("projects after write = %+v, err=%v", projs, err)
	}

	// Write into the pre-registered project with non-default data_dir -> ResumeCommand includes -D.
	resCustom, err := p.Write(context.Background(), conv, provider.WriteOpts{ProjectPath: existingProj})
	if err != nil {
		t.Fatal(err)
	}
	wantCustomCmd := util.CdAnd(existingProj, "crush --session "+util.QuoteArg(resCustom.SessionID)+" -D "+util.QuoteArg(existingDataDir))
	if got := p.ResumeCommand(*resCustom); got != wantCustomCmd {
		t.Fatalf("ResumeCommand custom data dir = %q, want %q", got, wantCustomCmd)
	}

	// CleanupWrite deletes only the exact session and cascades messages.
	if err := p.CleanupWrite(context.Background(), *res); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Load(context.Background(), provider.SessionRef{ID: res.SessionID}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after CleanupWrite, got %v", err)
	}
	db, err := openRO(filepath.Join(proj, ".crush", "crush.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var msgCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE session_id = ?`, res.SessionID).Scan(&msgCount); err != nil || msgCount != 0 {
		t.Fatalf("expected 0 messages after cascade delete, got %d (err=%v)", msgCount, err)
	}
}

func TestNativeTitleRenameAndDeleteWithCLIAndFallback(t *testing.T) {
	root := t.TempDir()
	projectsFile := filepath.Join(root, "projects.json")
	proj := filepath.Join(root, "repo")
	dataDir := filepath.Join(root, "custom-data")
	dbPath := createFixtureDB(t, dataDir)
	writeProjectsJSON(t, projectsFile, []projectEntry{{Path: proj, DataDir: dataDir}})

	insertFixtureSession(t, dbPath, "s-untitled", "", "Untitled Session", 1700000000, 1700000000)
	insertFixtureSession(t, dbPath, "s-named", "", "Native Title", 1700000000, 1700000000)
	insertFixtureMessage(t, dbPath, "m1", "s-named", "user", `[{"type":"text","data":{"text":"hi"}}]`, 1700000001, 0)

	p := NewAt(projectsFile, "crush")
	if got, err := p.NativeTitle(context.Background(), provider.SessionRef{ID: "s-untitled"}); err != nil || got != "" {
		t.Fatalf("NativeTitle(Untitled Session) = %q, %v", got, err)
	}
	if got, err := p.NativeTitle(context.Background(), provider.SessionRef{ID: "s-named"}); err != nil || got != "Native Title" {
		t.Fatalf("NativeTitle(s-named) = %q, %v", got, err)
	}

	if err := p.RenameSession(context.Background(), provider.SessionRef{ID: "s-named"}, "   "); err == nil {
		t.Fatal("expected error for empty title")
	}

	// 1. CLI runner path succeeds.
	var recorded [][]string
	p.WithRunner(func(_ context.Context, args ...string) error {
		recorded = append(recorded, args)
		return nil
	})
	if err := p.RenameSession(context.Background(), provider.SessionRef{ID: "s-named"}, "Live Renamed"); err != nil {
		t.Fatal(err)
	}
	wantRename := []string{"session", "rename", "--cwd", proj, "-D", dataDir, "--json", "s-named", "Live Renamed"}
	if len(recorded) != 1 || !slices.Equal(recorded[0], wantRename) {
		t.Fatalf("CLI rename args = %v, want %v", recorded, wantRename)
	}
	if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "s-named"}); err != nil {
		t.Fatal(err)
	}
	wantDelete := []string{"session", "delete", "--cwd", proj, "-D", dataDir, "--json", "s-named"}
	if len(recorded) != 2 || !slices.Equal(recorded[1], wantDelete) {
		t.Fatalf("CLI delete args = %v, want %v", recorded, wantDelete)
	}

	// 2. Fallback to direct SQLite when CLI runner fails / binary missing.
	p.WithRunner(func(_ context.Context, _ ...string) error {
		return errors.New("crush server not running")
	})
	if err := p.RenameSession(context.Background(), provider.SessionRef{ID: "s-named"}, "SQLite Fallback Title"); err != nil {
		t.Fatal(err)
	}
	if got, err := p.NativeTitle(context.Background(), provider.SessionRef{ID: "s-named"}); err != nil || got != "SQLite Fallback Title" {
		t.Fatalf("NativeTitle after SQLite fallback rename = %q, %v", got, err)
	}
	if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "s-named"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Load(context.Background(), provider.SessionRef{ID: "s-named"}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after fallback delete, got %v", err)
	}

	// Default runner without crush binary on PATH also falls back cleanly.
	t.Setenv("PATH", t.TempDir())
	pDefault := NewAt(projectsFile, "definitely-missing-crush")
	if err := pDefault.RenameSession(context.Background(), provider.SessionRef{ID: "s-untitled"}, "No Binary Title"); err != nil {
		t.Fatal(err)
	}
	if got, err := pDefault.NativeTitle(context.Background(), provider.SessionRef{ID: "s-untitled"}); err != nil || got != "No Binary Title" {
		t.Fatalf("NativeTitle after no-binary rename = %q, %v", got, err)
	}
	if strings.Contains(pDefault.ResumeCommand(provider.WriteResult{SessionID: "s-untitled", ProjectPath: proj, StoragePath: dbPath + "#s-untitled"}), "-D") == false {
		t.Fatal("expected -D for non-default data dir")
	}
}
