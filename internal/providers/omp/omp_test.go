package omp

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
)

func TestAgentDirPrecedenceAndSandboxGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(ProfileEnv, "")
	t.Setenv(LegacyProfileEnv, "")
	t.Setenv(ConfigDirEnv, "")
	t.Setenv(AgentDirEnv, "")

	if got, want := AgentDir(), filepath.Join(home, ".omp", "agent"); got != want {
		t.Fatalf("default AgentDir = %q, want %q", got, want)
	}

	t.Setenv(ConfigDirEnv, ".omp-custom")
	if got, want := AgentDir(), filepath.Join(home, ".omp-custom", "agent"); got != want {
		t.Fatalf("PI_CONFIG_DIR AgentDir = %q, want %q", got, want)
	}

	custom := filepath.Join(t.TempDir(), "custom-agent")
	t.Setenv(AgentDirEnv, custom)
	if got := AgentDir(); got != custom {
		t.Fatalf("PI_CODING_AGENT_DIR AgentDir = %q, want %q", got, custom)
	}

	sandbox := filepath.Join(os.TempDir(), "omp-sandbox-root")
	t.Setenv(AgentDirEnv, sandbox)
	if got, want := AgentDir(), filepath.Join(home, ".omp-custom", "agent"); got != want {
		t.Fatalf("sandbox guard AgentDir = %q, want %q", got, want)
	}

	// "default" profile is ignored; PI_PROFILE is used when OMP_PROFILE is unset.
	t.Setenv(ProfileEnv, "default")
	t.Setenv(LegacyProfileEnv, "")
	if got, want := AgentDir(), filepath.Join(home, ".omp-custom", "agent"); got != want {
		t.Fatalf("default OMP_PROFILE AgentDir = %q, want %q", got, want)
	}
	t.Setenv(ProfileEnv, "")
	t.Setenv(LegacyProfileEnv, "work")
	if got, want := AgentDir(), filepath.Join(home, ".omp-custom", "profiles", "work", "agent"); got != want {
		t.Fatalf("legacy PI_PROFILE AgentDir = %q, want %q", got, want)
	}

	// OMP_PROFILE outranks PI_PROFILE and PI_CODING_AGENT_DIR.
	t.Setenv(ProfileEnv, "prod")
	t.Setenv(AgentDirEnv, custom)
	if got, want := AgentDir(), filepath.Join(home, ".omp-custom", "profiles", "prod", "agent"); got != want {
		t.Fatalf("OMP_PROFILE AgentDir = %q, want %q", got, want)
	}

	p := New()
	if p.ID() != ProviderID || p.DisplayName() != "OMP" || !p.SupportsResume() {
		t.Fatalf("provider metadata = (%q, %q, %v)", p.ID(), p.DisplayName(), p.SupportsResume())
	}
	paths := p.DefaultPaths()
	if len(paths) != 1 || paths[0].Env != AgentDirEnv || paths[0].Path != filepath.Join(AgentDir(), "sessions") {
		t.Fatalf("DefaultPaths = %+v", paths)
	}
}

func TestEncodeSessionDirName(t *testing.T) {
	base := t.TempDir()
	tempRoot := filepath.Join(base, "tmp-root")
	homeRoot := filepath.Join(base, "home-root")
	outsideRoot := filepath.Join(base, "opt-root")
	for _, dir := range []string{tempRoot, homeRoot, outsideRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if got := encodeSessionDirNameFor(tempRoot, homeRoot, tempRoot); got != "-tmp" {
		t.Fatalf("exact temp root = %q, want -tmp", got)
	}
	if got := encodeSessionDirNameFor(filepath.Join(tempRoot, "sub", "proj"), homeRoot, tempRoot); got != "-tmp-sub-proj" {
		t.Fatalf("child under temp = %q, want -tmp-sub-proj", got)
	}
	// Sibling prefix must not collide with temp root.
	tempSibling := filepath.Join(base, "tmp-root2", "proj")
	if got := encodeSessionDirNameFor(tempSibling, homeRoot, tempRoot); !strings.HasPrefix(got, "--") || !strings.HasSuffix(got, "--") {
		t.Fatalf("temp sibling = %q, want --...--", got)
	}

	if got := encodeSessionDirNameFor(homeRoot, homeRoot, tempRoot); got != "-" {
		t.Fatalf("exact home root = %q, want -", got)
	}
	if got := encodeSessionDirNameFor(filepath.Join(homeRoot, "work", "repo"), homeRoot, tempRoot); got != "-work-repo" {
		t.Fatalf("child under home = %q, want -work-repo", got)
	}
	// Sibling prefix must not collide with home root.
	homeSibling := filepath.Join(base, "home-root2", "repo")
	if got := encodeSessionDirNameFor(homeSibling, homeRoot, tempRoot); !strings.HasPrefix(got, "--") || !strings.HasSuffix(got, "--") {
		t.Fatalf("home sibling = %q, want --...--", got)
	}

	// Temp root wins over home root when home lives inside temp (e.g. test temp dirs).
	nestedHome := filepath.Join(tempRoot, "nested-home")
	if got := encodeSessionDirNameFor(filepath.Join(nestedHome, "proj"), nestedHome, tempRoot); got != "-tmp-nested-home-proj" {
		t.Fatalf("temp-first precedence = %q, want -tmp-nested-home-proj", got)
	}

	// Non-existent descendant under real os.TempDir() resolves parent symlinks (e.g. macOS /var -> /private/var).
	if got := encodeSessionDirName(filepath.Join(t.TempDir(), "not-created", "app")); !strings.HasPrefix(got, "-tmp-") {
		t.Fatalf("non-existent temp descendant = %q, want -tmp-...", got)
	}

	// Windows extended prefix stripping and colon/backslash replacement.
	if got := encodePathSegment(strings.TrimLeft(stripExtendedPrefix(`\\?\C:\work\repo`), `/\`)); got != "C--work-repo" {
		t.Fatalf("extended Windows segment = %q, want C--work-repo", got)
	}
}

func TestSerializeTitleSlotExact256Bytes(t *testing.T) {
	cases := []struct {
		name  string
		title string
	}{
		{"empty", ""},
		{"ascii", "0408｜Fix｜Lock probe"},
		{"cjk and nerd font", "0408｜Feat｜修复中文标题与 󰐖 图标对齐问题"},
		{"long multibyte truncation", strings.Repeat("中文󰐖标题", 40)},
		{"html special chars", "Fix <tag> & \"quotes\" > all"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := serializeTitleSlot(tc.title, "user", "2026-04-08T10:00:00.000Z")
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) != 256 {
				t.Fatalf("slot length = %d, want 256: %q", len(raw), string(raw))
			}
			if raw[255] != '\n' {
				t.Fatalf("last byte = %q, want newline", raw[255])
			}
			if !utf8.Valid(raw) {
				t.Fatal("slot is not valid UTF-8")
			}
			var decoded titleSlot
			if err := json.Unmarshal(bytes.TrimSpace(raw), &decoded); err != nil {
				t.Fatalf("unmarshal slot: %v", err)
			}
			if decoded.Type != "title" || decoded.V != 1 || decoded.Source != "user" {
				t.Fatalf("decoded = %+v", decoded)
			}
			if !strings.HasPrefix(tc.title, decoded.Title) {
				t.Fatalf("truncated title %q is not a rune prefix of %q", decoded.Title, tc.title)
			}
		})
	}
}

func TestDiscoverSkipsSubagentAndEmptyDraftOnlyAndWalksActiveBranch(t *testing.T) {
	root := t.TempDir()
	bucket := filepath.Join(root, "sessions", "-work-repo")
	if err := os.MkdirAll(bucket, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Real session with dead branch, toolResult, bashExecution, pythonExecution, model_usage, and active leaf.
	mainLines := []string{
		`{"type":"title","v":1,"title":"󰐖 Auto Title","source":"auto","updatedAt":"2026-04-08T10:00:00.000Z","pad":""}`,
		`{"type":"session","version":3,"id":"sess-main","timestamp":"2026-04-08T10:00:00.000Z","cwd":"/work/repo"}`,
		`{"type":"message","id":"u1","parentId":null,"timestamp":"2026-04-08T10:01:00.000Z","message":{"role":"user","content":"<system_reminder>skip me</system_reminder>"}}`,
		`{"type":"message","id":"u2","parentId":"u1","timestamp":"2026-04-08T10:02:00.000Z","message":{"role":"user","content":"first real prompt"}}`,
		`{"type":"message","id":"dead1","parentId":"u2","timestamp":"2026-04-08T10:02:30.000Z","message":{"role":"assistant","content":[{"type":"text","text":"rewound branch"}]}}`,
		`{"type":"message","id":"a2","parentId":"u2","timestamp":"2026-04-08T10:03:00.000Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"secret"},{"type":"text","text":"active answer"}]}}`,
		`{"type":"message","id":"tr1","parentId":"a2","timestamp":"2026-04-08T10:03:10.000Z","message":{"role":"toolResult","content":[{"type":"text","text":"tool output"}]}}`,
		`{"type":"message","id":"be1","parentId":"tr1","timestamp":"2026-04-08T10:03:20.000Z","message":{"role":"bashExecution","content":"ls"}}`,
		`{"type":"message","id":"pe1","parentId":"be1","timestamp":"2026-04-08T10:03:30.000Z","message":{"role":"pythonExecution","content":"print(1)"}}`,
		`{"type":"model_usage","id":"mu1","parentId":"pe1","timestamp":"2026-04-08T10:03:40.000Z","tokens":100}`,
		`{"type":"title_change","id":"tc1","parentId":"mu1","timestamp":"2026-04-08T10:04:00.000Z","title":"0408｜Fix｜Active Branch","source":"user"}`,
	}
	mainPath := filepath.Join(bucket, "2026-04-08T10-00-00-000Z_sess-main.jsonl")
	if err := os.WriteFile(mainPath, []byte(strings.Join(mainLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Subagent artifact inside <bucket>/<stem>/<AgentId>.jsonl MUST be ignored.
	subDir := filepath.Join(bucket, "2026-04-08T10-00-00-000Z_sess-main")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "subagent-1.jsonl"), []byte(strings.Join([]string{
		`{"type":"session","version":3,"id":"subagent-1","timestamp":"2026-04-08T10:00:00.000Z","cwd":"/work/repo"}`,
		`{"type":"message","id":"m1","parentId":null,"timestamp":"2026-04-08T10:01:00.000Z","message":{"role":"user","content":"subagent prompt"}}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Empty draft-only session MUST be skipped.
	draftStem := "2026-04-08T10-05-00-000Z_sess-draft-empty"
	if err := os.MkdirAll(filepath.Join(bucket, draftStem), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bucket, draftStem, ".draft-only-session"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bucket, draftStem+".jsonl"), []byte(strings.Join([]string{
		`{"type":"title","v":1,"title":"","updatedAt":"2026-04-08T10:05:00.000Z","pad":""}`,
		`{"type":"session","version":3,"id":"sess-draft-empty","timestamp":"2026-04-08T10:05:00.000Z","cwd":"/work/repo"}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Draft-only marker WITH portable messages + legacy session_info fallback MUST be kept.
	draftNonEmptyStem := "2026-04-08T10-06-00-000Z_sess-legacy"
	if err := os.MkdirAll(filepath.Join(bucket, draftNonEmptyStem), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bucket, draftNonEmptyStem, ".draft-only-session"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(bucket, draftNonEmptyStem+".jsonl")
	if err := os.WriteFile(legacyPath, []byte(strings.Join([]string{
		`{"type":"session","version":3,"id":"sess-legacy","timestamp":"2026-04-08T10:06:00.000Z","cwd":"/work/repo"}`,
		`{"type":"session_info","id":"si1","parentId":null,"name":"Legacy Named"}`,
		`{"type":"message","id":"m1","parentId":"si1","timestamp":"2026-04-08T10:06:05.000Z","message":{"role":"user","content":"legacy turn"}}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewAt(root)
	if !p.Installed() {
		t.Fatal("Installed() = false when sessions dir exists")
	}
	got, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Discover count = %d, want 2: %+v", len(got), got)
	}

	byID := map[string]model.Summary{}
	for _, sm := range got {
		byID[sm.ID] = sm
	}
	mainSm, ok := byID["sess-main"]
	if !ok || mainSm.Title != "0408｜Fix｜Active Branch" || mainSm.MessageCount != 2 || mainSm.ProjectPath != "/work/repo" {
		t.Fatalf("main summary = %+v", mainSm)
	}
	legacySm, ok := byID["sess-legacy"]
	if !ok || legacySm.Title != "Legacy Named" || legacySm.MessageCount != 1 {
		t.Fatalf("legacy summary = %+v", legacySm)
	}

	conv, err := p.Load(context.Background(), provider.SessionRef{ID: "sess-main", StoragePath: mainPath})
	if err != nil {
		t.Fatal(err)
	}
	if len(conv.Messages) != 2 || conv.Messages[0].Content != "first real prompt" || conv.Messages[1].Content != "active answer" {
		t.Fatalf("loaded messages = %+v", conv.Messages)
	}

	title, source, err := TitleInfo(context.Background(), mainPath)
	if err != nil || title != "0408｜Fix｜Active Branch" || source != "user" {
		t.Fatalf("TitleInfo(main) = (%q, %q, %v)", title, source, err)
	}
	title, source, err = TitleInfo(context.Background(), legacyPath)
	if err != nil || title != "Legacy Named" || source != "" {
		t.Fatalf("TitleInfo(legacy) = (%q, %q, %v)", title, source, err)
	}
}

func TestWriteRenameDeleteCleanupAndHistoryDB(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	p := NewAt(root)
	ctx := context.Background()

	src := &model.Conversation{
		ID:          "src-1",
		Provider:    "codex",
		ProjectPath: project,
		Title:       "0408｜Feat｜Migrated Session",
		CreatedAt:   time.Date(2026, 4, 8, 9, 0, 0, 0, time.UTC),
		Messages: []model.Message{
			{Role: model.RoleUser, Content: "hello omp", Timestamp: time.Date(2026, 4, 8, 9, 0, 1, 0, time.UTC)},
			{Role: model.RoleAssistant, Content: "hi there", Timestamp: time.Date(2026, 4, 8, 9, 0, 2, 0, time.UTC)},
		},
	}

	res, err := p.Write(ctx, src, provider.WriteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if cmd := p.ResumeCommand(*res); !strings.Contains(cmd, "omp --resume") || !strings.Contains(cmd, res.SessionID) {
		t.Fatalf("ResumeCommand = %q", cmd)
	}

	// Verify Line 1 is exact 256 bytes and history.db has session_titles row.
	raw, err := os.ReadFile(res.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	firstNL := bytes.IndexByte(raw, '\n')
	if firstNL != 255 {
		t.Fatalf("first line length with newline = %d, want 256", firstNL+1)
	}

	loaded, err := p.Load(ctx, provider.SessionRef{ID: res.SessionID, StoragePath: res.StoragePath})
	if err != nil {
		t.Fatal(err)
	}
	if model.ContentDigest(loaded) != model.ContentDigest(src) {
		t.Fatalf("ContentDigest mismatch after Write/Load")
	}
	if loaded.Migration == nil || loaded.Migration.OriginID != "src-1" || loaded.Migration.OriginSource != "codex" {
		t.Fatalf("Migration = %+v", loaded.Migration)
	}

	if gotTitle := queryHistoryTitle(t, p.historyDBPath(), res.SessionID); gotTitle != src.Title {
		t.Fatalf("history.db title after Write = %q, want %q", gotTitle, src.Title)
	}

	// Rename updates Line 1 256B slot, appends title_change, and updates history.db.
	if err := p.RenameSession(ctx, provider.SessionRef{ID: res.SessionID, StoragePath: res.StoragePath}, "0408｜Fix｜Renamed Title"); err != nil {
		t.Fatal(err)
	}
	title, source, err := TitleInfo(ctx, res.StoragePath)
	if err != nil || title != "0408｜Fix｜Renamed Title" || source != "user" {
		t.Fatalf("after rename TitleInfo = (%q, %q, %v)", title, source, err)
	}
	raw, err = os.ReadFile(res.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	if idx := bytes.IndexByte(raw, '\n'); idx != 255 {
		t.Fatalf("renamed Line 1 len = %d, want 256", idx+1)
	}
	if gotTitle := queryHistoryTitle(t, p.historyDBPath(), res.SessionID); gotTitle != "0408｜Fix｜Renamed Title" {
		t.Fatalf("history.db title after Rename = %q", gotTitle)
	}

	// Also test CleanupWrite on a second written session.
	res2, err := p.Write(ctx, src, provider.WriteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.CleanupWrite(ctx, *res2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res2.StoragePath); !os.IsNotExist(err) {
		t.Fatalf("CleanupWrite did not remove %s", res2.StoragePath)
	}
	if got := queryHistoryTitle(t, p.historyDBPath(), res2.SessionID); got != "" {
		t.Fatalf("CleanupWrite left session_titles row: %q", got)
	}

	// Add sidecars (.lock.os unlocked, <stem>/ dir, session_recaps row) and verify DeleteSession cleans all.
	lockPath := sessionLockPath(res.StoragePath)
	if err := os.WriteFile(lockPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	stemDir := strings.TrimSuffix(res.StoragePath, ".jsonl")
	if err := os.MkdirAll(stemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stemDir, "artifact.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	insertHistoryRecap(t, p.historyDBPath(), res.SessionID, project)

	if err := p.DeleteSession(ctx, provider.SessionRef{ID: res.SessionID, StoragePath: res.StoragePath}); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{res.StoragePath, lockPath, stemDir} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("DeleteSession left %s behind", gone)
		}
	}
	if got := queryHistoryTitle(t, p.historyDBPath(), res.SessionID); got != "" {
		t.Fatalf("DeleteSession left session_titles row: %q", got)
	}
	if n := countHistoryRecaps(t, p.historyDBPath(), res.SessionID); n != 0 {
		t.Fatalf("DeleteSession left %d session_recaps rows", n)
	}
}

func TestRenameLegacySessionPrependsSlot(t *testing.T) {
	root := t.TempDir()
	bucket := filepath.Join(root, "sessions", "-work-repo")
	if err := os.MkdirAll(bucket, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(bucket, "2026-04-08T10-00-00-000Z_legacy-1.jsonl")
	orig := strings.Join([]string{
		`{"type":"session","version":3,"id":"legacy-1","timestamp":"2026-04-08T10:00:00.000Z","cwd":"/work/repo"}`,
		`{"type":"message","id":"m1","parentId":null,"timestamp":"2026-04-08T10:00:01.000Z","message":{"role":"user","content":"hi"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewAt(root)
	if err := p.RenameSession(context.Background(), provider.SessionRef{ID: "legacy-1", StoragePath: path}, "0408｜Fix｜Legacy Slot"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 4 || len(lines[0])+1 != 256 {
		t.Fatalf("lines=%d firstLineLen=%d", len(lines), len(lines[0])+1)
	}
	if lines[1] != `{"type":"session","version":3,"id":"legacy-1","timestamp":"2026-04-08T10:00:00.000Z","cwd":"/work/repo"}` {
		t.Fatalf("session line altered: %s", lines[1])
	}
	if !strings.Contains(lines[3], `"type":"title_change"`) || !strings.Contains(lines[3], `"parentId":"m1"`) {
		t.Fatalf("unexpected appended line: %s", lines[3])
	}
}

func TestRenameAndDeleteRefuseLockedSession(t *testing.T) {
	if os.Getenv("ANOTHER_OMP_LOCK_HELPER") == "1" {
		return
	}
	root := t.TempDir()
	p := NewAt(root)
	ctx := context.Background()
	res, err := p.Write(ctx, &model.Conversation{
		ID: "s1", Provider: "pi", ProjectPath: t.TempDir(), Title: "Initial",
		Messages: []model.Message{{Role: model.RoleUser, Content: "hello"}},
	}, provider.WriteOpts{})
	if err != nil {
		t.Fatal(err)
	}

	lockPath := sessionLockPath(res.StoragePath)
	cmd := exec.Command(os.Args[0], "-test.run=^TestOMPLockHelperProcess$")
	cmd.Env = append(os.Environ(),
		"ANOTHER_OMP_LOCK_HELPER=1",
		"ANOTHER_OMP_LOCK_PATH="+lockPath,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "locked" {
		t.Fatalf("lock helper failed: line=%q err=%v", line, err)
	}

	if err := p.RenameSession(ctx, provider.SessionRef{ID: res.SessionID, StoragePath: res.StoragePath}, "Blocked"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("RenameSession while locked = %v, want locked error", err)
	}
	if err := p.DeleteSession(ctx, provider.SessionRef{ID: res.SessionID, StoragePath: res.StoragePath}); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("DeleteSession while locked = %v, want locked error", err)
	}
}

func queryHistoryTitle(t *testing.T, dbPath, sessionID string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var title string
	err = db.QueryRow(`SELECT title FROM session_titles WHERE session_id = ?`, sessionID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return title
}

func insertHistoryRecap(t *testing.T, dbPath, sessionID, cwd string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS session_recaps (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		cwd TEXT NOT NULL,
		recap TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0
	);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO session_recaps (session_id, cwd, recap) VALUES (?, ?, ?)`, sessionID, cwd, "summary"); err != nil {
		t.Fatal(err)
	}
}

func countHistoryRecaps(t *testing.T, dbPath, sessionID string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_recaps WHERE session_id = ?`, sessionID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
