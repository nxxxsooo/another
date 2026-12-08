// Package crush implements the Crush session storage adapter.
package crush

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
	_ "modernc.org/sqlite"
)

const ProviderID = "crush"

const untitledSession = "Untitled Session"

// Provider reads, imports, renames, and deletes Crush sessions stored in
// per-project SQLite databases indexed by Crush's global projects.json.
type Provider struct {
	projectsFile string
	command      string
	runCLI       func(ctx context.Context, args ...string) error
}

// New returns a Crush provider configured from the environment and defaults.
func New() *Provider {
	return NewAt(filepath.Join(GlobalDataDir(), "projects.json"), config.EnvOrDefault("CRUSH_COMMAND", "crush"))
}

// NewAt constructs a Crush provider for an explicit projects.json path and CLI binary.
func NewAt(projectsFile, command string) *Provider {
	if command == "" {
		command = "crush"
	}
	p := &Provider{
		projectsFile: projectsFile,
		command:      command,
	}
	p.runCLI = p.defaultRunCLI
	return p
}

// WithRunner overrides the CLI command runner used for live session mutations.
func (p *Provider) WithRunner(fn func(ctx context.Context, args ...string) error) *Provider {
	if fn == nil {
		p.runCLI = p.defaultRunCLI
	} else {
		p.runCLI = fn
	}
	return p
}

// GlobalDataDir resolves Crush's global data directory following Crush's own precedence.
func GlobalDataDir() string {
	return config.EnvRootOrDefault("CRUSH_GLOBAL_DATA", defaultGlobalDataDir(runtime.GOOS, os.Getenv))
}

func defaultGlobalDataDir(goos string, getenv func(string) string) string {
	if xdg := strings.TrimSpace(getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(config.ExpandPath(xdg), "crush")
	}
	if goos == "windows" {
		if dir := strings.TrimSpace(getenv("LOCALAPPDATA")); dir != "" {
			return filepath.Join(dir, "crush")
		}
		if dir := strings.TrimSpace(getenv("USERPROFILE")); dir != "" {
			return filepath.Join(dir, "AppData", "Local", "crush")
		}
		if dir, err := os.UserCacheDir(); err == nil && dir != "" {
			return filepath.Join(dir, "crush")
		}
	}
	return filepath.Join(config.HomeDir(), ".local", "share", "crush")
}

func (p *Provider) ID() string          { return ProviderID }
func (p *Provider) DisplayName() string { return "Crush" }
func (p *Provider) SupportsResume() bool {
	return true
}

func (p *Provider) DefaultPaths() []provider.PathSpec {
	return []provider.PathSpec{{Label: "projects", Path: p.projectsFile, Env: "CRUSH_GLOBAL_DATA"}}
}

func (p *Provider) Installed() bool {
	if _, err := os.Stat(p.projectsFile); err == nil {
		return true
	}
	cmd := p.command
	if cmd == "" {
		cmd = "crush"
	}
	_, err := exec.LookPath(cmd)
	return err == nil
}

type projectsFileDoc struct {
	Projects []projectEntry `json:"projects"`
}

type projectEntry struct {
	Path         string `json:"path"`
	DataDir      string `json:"data_dir"`
	LastAccessed string `json:"last_accessed,omitempty"`
}

func (p *Provider) readProjects() ([]projectEntry, error) {
	data, err := os.ReadFile(p.projectsFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc projectsFileDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p.projectsFile, err)
	}
	return deduplicateProjects(doc.Projects), nil
}

func deduplicateProjects(entries []projectEntry) []projectEntry {
	byDataDir := make(map[string]int, len(entries))
	out := make([]projectEntry, 0, len(entries))
	for _, entry := range entries {
		dataDir := strings.TrimSpace(entry.DataDir)
		if dataDir == "" {
			continue
		}
		cleaned := filepath.Clean(dataDir)
		entry.DataDir = cleaned
		entry.Path = strings.TrimSpace(entry.Path)
		idx, seen := byDataDir[cleaned]
		if !seen {
			byDataDir[cleaned] = len(out)
			out = append(out, entry)
			continue
		}
		cur := out[idx]
		if cur.Path == "" && entry.Path != "" {
			out[idx] = entry
			continue
		}
		if entry.Path == "" && cur.Path != "" {
			continue
		}
		newTS := util.ParseTime(entry.LastAccessed)
		curTS := util.ParseTime(cur.LastAccessed)
		if !newTS.IsZero() && (curTS.IsZero() || newTS.After(curTS)) {
			out[idx] = entry
		}
	}
	return out
}

func openRO(dbPath string) (*sql.DB, error) {
	return sql.Open("sqlite", dbPath+"?mode=ro&_pragma=busy_timeout(5000)")
}

func openRW(dbPath string) (*sql.DB, error) {
	return sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)")
}

func sqliteTableExists(db *sql.DB, table string) bool {
	var name string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	return err == nil && name == table
}

func sqliteColumnExists(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)`, table, column).Scan(&exists)
	return exists, err
}

type sessionRow struct {
	id      string
	parent  string
	title   string
	created int64
	updated int64
}

func (p *Provider) Discover(ctx context.Context, opts provider.DiscoverOpts) ([]model.Summary, error) {
	projects, err := p.readProjects()
	if err != nil {
		return nil, err
	}
	var out []model.Summary
	for _, proj := range projects {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if opts.ProjectFilter != "" && !strings.Contains(proj.Path, opts.ProjectFilter) {
			continue
		}
		dbPath := filepath.Join(proj.DataDir, "crush.db")
		info, err := os.Stat(dbPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		stamp, size, err := provider.SQLiteSourceStamp(dbPath, info)
		if err != nil {
			return nil, err
		}
		summaries, err := discoverDB(ctx, dbPath, proj.Path, stamp, size, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, summaries...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	if opts.Limit > 0 && len(out) > opts.Limit {
		out = out[:opts.Limit]
	}
	return out, nil
}

func discoverDB(ctx context.Context, dbPath, projectPath string, stamp time.Time, size int64, opts provider.DiscoverOpts) ([]model.Summary, error) {
	db, err := openRO(dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	if !sqliteTableExists(db, "sessions") || !sqliteTableExists(db, "messages") {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(parent_session_id, ''), COALESCE(title, ''), created_at, updated_at FROM sessions ORDER BY updated_at DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	var sessions []sessionRow
	for rows.Next() {
		var row sessionRow
		if err := rows.Scan(&row.id, &row.parent, &row.title, &row.created, &row.updated); err != nil {
			_ = rows.Close()
			return nil, err
		}
		sessions = append(sessions, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	hasSummaryCol, err := sqliteColumnExists(ctx, db, "messages", "is_summary_message")
	if err != nil {
		return nil, err
	}

	var out []model.Summary
	for _, row := range sessions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		storagePath := dbPath + "#" + row.id
		if opts.SkipSource != nil && opts.SkipSource(storagePath, stamp.UnixNano(), size) {
			continue
		}
		if opts.SkipSource == nil && opts.SkipUnchanged != nil && opts.SkipUnchanged(storagePath, stamp.Unix()) {
			continue
		}
		msgs, lastMsgTS, err := loadSessionMessages(ctx, db, row.id, hasSummaryCol)
		if err != nil {
			return nil, err
		}
		if len(msgs) == 0 {
			continue
		}
		title := strings.TrimSpace(row.title)
		if title == "" || title == untitledSession {
			title = pickTitleFromMessages(msgs)
			if title == "" {
				title = "(crush session)"
			}
		}
		updatedRaw := row.updated
		if lastMsgTS > updatedRaw {
			updatedRaw = lastMsgTS
		}
		if updatedRaw <= 0 {
			updatedRaw = row.created
		}
		kind := model.SessionKindRoot
		if row.parent != "" {
			kind = model.SessionKindSubagent
		}
		out = append(out, model.Summary{
			ID:           row.id,
			Provider:     ProviderID,
			ProjectPath:  projectPath,
			Title:        title,
			CreatedAt:    parseTimestamp(row.created),
			UpdatedAt:    parseTimestamp(updatedRaw),
			MessageCount: len(msgs),
			StoragePath:  storagePath,
			SourceMtime:  stamp.UnixNano(),
			SourceSize:   size,
			Kind:         kind,
			ParentID:     row.parent,
		})
	}
	return out, nil
}

type crushPart struct {
	Type string `json:"type"`
	Data struct {
		Text string `json:"text"`
	} `json:"data"`
}

func extractPartsText(raw string) string {
	var parts []crushPart
	if err := json.Unmarshal([]byte(raw), &parts); err != nil {
		return ""
	}
	var texts []string
	for _, part := range parts {
		if part.Type == "text" && strings.TrimSpace(part.Data.Text) != "" {
			texts = append(texts, part.Data.Text)
		}
	}
	return strings.Join(texts, "\n")
}

func loadSessionMessages(ctx context.Context, db *sql.DB, sessionID string, hasSummaryCol bool) ([]model.Message, int64, error) {
	query := `SELECT role, parts, created_at, 0 FROM messages WHERE session_id = ? ORDER BY created_at ASC, rowid ASC`
	if hasSummaryCol {
		query = `SELECT role, parts, created_at, COALESCE(is_summary_message, 0) FROM messages WHERE session_id = ? ORDER BY created_at ASC, rowid ASC`
	}
	rows, err := db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var msgs []model.Message
	var lastTS int64
	for rows.Next() {
		var roleStr, partsRaw string
		var created int64
		var isSummary int
		if err := rows.Scan(&roleStr, &partsRaw, &created, &isSummary); err != nil {
			return nil, 0, err
		}
		if isSummary != 0 {
			continue
		}
		var role model.Role
		switch roleStr {
		case "user":
			role = model.RoleUser
		case "assistant":
			role = model.RoleAssistant
		default:
			continue
		}
		text := extractPartsText(partsRaw)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if role == model.RoleUser && util.SkipUserMessage(text) {
			continue
		}
		if created > lastTS {
			lastTS = created
		}
		msgs = append(msgs, model.Message{
			Role:      role,
			Content:   text,
			Timestamp: parseTimestamp(created),
		})
	}
	return msgs, lastTS, rows.Err()
}

func pickTitleFromMessages(msgs []model.Message) string {
	picker := util.NewTitlePicker(80)
	for _, m := range msgs {
		if m.Role == model.RoleUser {
			picker.Note(m.Content)
		}
	}
	return picker.Title()
}

func parseTimestamp(ts int64) time.Time {
	if ts <= 0 {
		return time.Time{}
	}
	if ts < 1_000_000_000_000 {
		return time.Unix(ts, 0)
	}
	return time.UnixMilli(ts)
}

func stripStorageFragment(storagePath, sessionID string) string {
	if storagePath == "" {
		return ""
	}
	if sessionID != "" && strings.HasSuffix(storagePath, "#"+sessionID) {
		return strings.TrimSuffix(storagePath, "#"+sessionID)
	}
	if i := strings.LastIndex(storagePath, "#"); i >= 0 && strings.HasSuffix(storagePath[:i], ".db") {
		return storagePath[:i]
	}
	return storagePath
}

func (p *Provider) resolveSessionLocation(ctx context.Context, ref provider.SessionRef) (dbPath, projectPath, dataDir string, err error) {
	projects, projErr := p.readProjects()
	projectForDataDir := func(dir string) string {
		cleaned := filepath.Clean(dir)
		for _, proj := range projects {
			if proj.DataDir == cleaned && proj.Path != "" {
				return proj.Path
			}
		}
		return ref.ProjectPath
	}

	if candidate := stripStorageFragment(ref.StoragePath, ref.ID); candidate != "" {
		if _, statErr := os.Stat(candidate); statErr == nil {
			dir := filepath.Dir(candidate)
			return candidate, projectForDataDir(dir), dir, nil
		}
		return "", "", "", provider.ErrNotFound
	}
	if projErr != nil {
		return "", "", "", projErr
	}
	if ref.ID == "" {
		return "", "", "", provider.ErrNotFound
	}
	normTarget := util.NormalizeProjectPath(ref.ProjectPath)
	ordered := make([]projectEntry, 0, len(projects))
	var rest []projectEntry
	for _, proj := range projects {
		if normTarget != "" && util.NormalizeProjectPath(proj.Path) == normTarget {
			ordered = append(ordered, proj)
		} else {
			rest = append(rest, proj)
		}
	}
	ordered = append(ordered, rest...)
	for _, proj := range ordered {
		if err := ctx.Err(); err != nil {
			return "", "", "", err
		}
		candidate := filepath.Join(proj.DataDir, "crush.db")
		if _, statErr := os.Stat(candidate); statErr != nil {
			continue
		}
		db, openErr := openRO(candidate)
		if openErr != nil {
			continue
		}
		var exists int
		scanErr := db.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE id = ? LIMIT 1`, ref.ID).Scan(&exists)
		_ = db.Close()
		if scanErr == nil && exists == 1 {
			return candidate, proj.Path, proj.DataDir, nil
		}
	}
	return "", "", "", provider.ErrNotFound
}

func (p *Provider) Load(ctx context.Context, ref provider.SessionRef) (*model.Conversation, error) {
	dbPath, projectPath, _, err := p.resolveSessionLocation(ctx, ref)
	if err != nil {
		return nil, err
	}
	db, err := openRO(dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	if !sqliteTableExists(db, "sessions") || !sqliteTableExists(db, "messages") {
		return nil, provider.ErrNotFound
	}
	var row sessionRow
	row.id = ref.ID
	err = db.QueryRowContext(ctx, `SELECT COALESCE(parent_session_id, ''), COALESCE(title, ''), created_at, updated_at FROM sessions WHERE id = ?`, ref.ID).
		Scan(&row.parent, &row.title, &row.created, &row.updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, provider.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	hasSummaryCol, err := sqliteColumnExists(ctx, db, "messages", "is_summary_message")
	if err != nil {
		return nil, err
	}
	msgs, lastMsgTS, err := loadSessionMessages(ctx, db, ref.ID, hasSummaryCol)
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, provider.ErrNotFound
	}
	title := strings.TrimSpace(row.title)
	if title == "" || title == untitledSession {
		title = pickTitleFromMessages(msgs)
	}
	updatedRaw := row.updated
	if lastMsgTS > updatedRaw {
		updatedRaw = lastMsgTS
	}
	if updatedRaw <= 0 {
		updatedRaw = row.created
	}
	if projectPath == "" {
		projectPath = ref.ProjectPath
	}
	return &model.Conversation{
		ID:           ref.ID,
		Provider:     ProviderID,
		ProjectPath:  projectPath,
		Title:        title,
		CreatedAt:    parseTimestamp(row.created),
		UpdatedAt:    parseTimestamp(updatedRaw),
		Messages:     msgs,
		MessageCount: len(msgs),
		StoragePath:  dbPath + "#" + ref.ID,
	}, nil
}

func (p *Provider) Write(ctx context.Context, conv *model.Conversation, opts provider.WriteOpts) (*provider.WriteResult, error) {
	if len(conv.Messages) == 0 {
		return nil, provider.ErrEmptySession
	}
	var portable []model.Message
	for _, m := range conv.Messages {
		if m.Role != model.RoleUser && m.Role != model.RoleAssistant {
			continue
		}
		if strings.TrimSpace(m.PlainText()) == "" {
			continue
		}
		portable = append(portable, m)
	}
	if len(portable) == 0 {
		return nil, provider.ErrEmptySession
	}
	project := opts.ProjectPath
	if project == "" {
		project = conv.ProjectPath
	}
	if project == "" {
		project, _ = os.Getwd()
	}

	dataDir, err := p.resolveTargetDataDir(project)
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "crush.db")
	sessionID := uuid.NewString()
	result := &provider.WriteResult{
		SessionID:   sessionID,
		StoragePath: dbPath + "#" + sessionID,
		ProjectPath: project,
	}
	if opts.DryRun {
		return result, nil
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	db, err := openRW(dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	if err := ensureCrushSchema(ctx, db); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	created := now
	if !conv.CreatedAt.IsZero() && conv.CreatedAt.Unix() > 0 {
		created = conv.CreatedAt.Unix()
	}
	updated := created
	if !conv.UpdatedAt.IsZero() && conv.UpdatedAt.Unix() > updated {
		updated = conv.UpdatedAt.Unix()
	}
	title := strings.TrimSpace(conv.Title)
	if title == "" {
		title = "Migrated session"
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (id, title, message_count, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
		sessionID, title, created, updated,
	); err != nil {
		return nil, err
	}
	for i, m := range portable {
		partsBytes, err := json.Marshal([]map[string]any{{
			"type": "text",
			"data": map[string]any{"text": m.PlainText()},
		}})
		if err != nil {
			return nil, err
		}
		ts := m.Timestamp.Unix()
		if m.Timestamp.IsZero() || ts <= 0 {
			ts = created + int64(i)
		}
		msgID := uuid.NewString()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO messages (id, session_id, role, parts, created_at, updated_at, finished_at, is_summary_message) VALUES (?, ?, ?, ?, ?, ?, ?, 0)`,
			msgID, sessionID, string(m.Role), string(partsBytes), ts, ts, ts,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := p.ensureProjectRegistered(project, dataDir); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *Provider) resolveTargetDataDir(project string) (string, error) {
	projects, err := p.readProjects()
	if err != nil {
		return "", err
	}
	normProject := util.NormalizeProjectPath(project)
	for _, proj := range projects {
		if proj.Path == "" || proj.DataDir == "" {
			continue
		}
		if util.NormalizeProjectPath(proj.Path) == normProject || filepath.Clean(proj.Path) == filepath.Clean(project) {
			return proj.DataDir, nil
		}
	}
	return filepath.Join(project, ".crush"), nil
}

func (p *Provider) ensureProjectRegistered(project, dataDir string) error {
	if err := os.MkdirAll(filepath.Dir(p.projectsFile), 0o755); err != nil {
		return err
	}
	var doc projectsFileDoc
	mode := os.FileMode(0o600)
	if data, err := os.ReadFile(p.projectsFile); err == nil {
		if info, statErr := os.Stat(p.projectsFile); statErr == nil {
			mode = info.Mode().Perm()
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parse %s: %w", p.projectsFile, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	cleanedDataDir := filepath.Clean(dataDir)
	now := time.Now().UTC().Format(time.RFC3339)
	found := false
	for i := range doc.Projects {
		if filepath.Clean(doc.Projects[i].DataDir) == cleanedDataDir {
			if doc.Projects[i].Path == "" && project != "" {
				doc.Projects[i].Path = project
			}
			doc.Projects[i].LastAccessed = now
			found = true
			break
		}
	}
	if !found {
		doc.Projects = append(doc.Projects, projectEntry{
			Path:         project,
			DataDir:      cleanedDataDir,
			LastAccessed: now,
		})
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return util.WriteFileAtomic(p.projectsFile, append(out, '\n'), mode)
}

func ensureCrushSchema(ctx context.Context, db *sql.DB) error {
	stmts := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			parent_session_id TEXT,
			title TEXT NOT NULL,
			message_count INTEGER NOT NULL DEFAULT 0 CHECK (message_count >= 0),
			prompt_tokens INTEGER NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
			completion_tokens INTEGER NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
			cost REAL NOT NULL DEFAULT 0.0 CHECK (cost >= 0.0),
			updated_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			summary_message_id TEXT,
			todos TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			role TEXT NOT NULL,
			parts TEXT NOT NULL default '[]',
			model TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			finished_at INTEGER,
			provider TEXT,
			is_summary_message INTEGER DEFAULT 0 NOT NULL,
			FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_messages_session_id ON messages (session_id);`,
		`CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			path TEXT NOT NULL,
			content TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE,
			UNIQUE(path, session_id, version)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_files_session_id ON files (session_id);`,
		`CREATE INDEX IF NOT EXISTS idx_files_path ON files (path);`,
		`CREATE TABLE IF NOT EXISTS read_files (
			session_id TEXT NOT NULL,
			path TEXT NOT NULL,
			read_at INTEGER NOT NULL,
			PRIMARY KEY (session_id, path),
			FOREIGN KEY (session_id) REFERENCES sessions (id) ON DELETE CASCADE
		);`,
		`CREATE TRIGGER IF NOT EXISTS update_session_message_count_on_insert
		AFTER INSERT ON messages
		BEGIN
			UPDATE sessions SET message_count = message_count + 1 WHERE id = new.session_id;
		END;`,
		`CREATE TRIGGER IF NOT EXISTS update_session_message_count_on_delete
		AFTER DELETE ON messages
		BEGIN
			UPDATE sessions SET message_count = message_count - 1 WHERE id = old.session_id;
		END;`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provider) CleanupWrite(ctx context.Context, res provider.WriteResult) error {
	if res.SessionID == "" {
		return fmt.Errorf("crush: missing session id")
	}
	dbPath := stripStorageFragment(res.StoragePath, res.SessionID)
	if dbPath == "" {
		var err error
		dbPath, _, _, err = p.resolveSessionLocation(ctx, provider.SessionRef{
			ID:          res.SessionID,
			ProjectPath: res.ProjectPath,
		})
		if errors.Is(err, provider.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil
	}
	return deleteSessionRow(ctx, dbPath, res.SessionID, false)
}

func (p *Provider) ResumeCommand(res provider.WriteResult) string {
	command := p.command
	if command == "" {
		command = "crush"
	}
	cmd := command + " --session " + util.QuoteArg(res.SessionID)
	dbPath := stripStorageFragment(res.StoragePath, res.SessionID)
	if dbPath != "" {
		dataDir := filepath.Dir(dbPath)
		if dataDir != "" && (res.ProjectPath == "" || filepath.Clean(dataDir) != filepath.Clean(filepath.Join(res.ProjectPath, ".crush"))) {
			cmd += " -D " + util.QuoteArg(dataDir)
		}
	}
	if res.ProjectPath != "" {
		return util.CdAnd(res.ProjectPath, cmd)
	}
	return cmd
}

func (p *Provider) NativeTitle(ctx context.Context, ref provider.SessionRef) (string, error) {
	dbPath, _, _, err := p.resolveSessionLocation(ctx, ref)
	if err != nil {
		return "", err
	}
	db, err := openRO(dbPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	var title string
	err = db.QueryRowContext(ctx, `SELECT COALESCE(title, '') FROM sessions WHERE id = ?`, ref.ID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", provider.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	if title == "" || title == untitledSession {
		return "", nil
	}
	return title, nil
}

func (p *Provider) RenameSession(ctx context.Context, ref provider.SessionRef, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("crush: title must not be empty")
	}
	if ref.ID == "" {
		return fmt.Errorf("crush: missing session id")
	}
	dbPath, projectPath, dataDir, err := p.resolveSessionLocation(ctx, ref)
	if err != nil {
		return err
	}
	args := p.sessionCLIArgs("rename", projectPath, dataDir, ref.ID, title)
	if p.runCLI != nil {
		if err := p.runCLI(ctx, args...); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	db, err := openRW(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	res, err := db.ExecContext(ctx, `UPDATE sessions SET title = ? WHERE id = ?`, title, ref.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return provider.ErrNotFound
	}
	return nil
}

func (p *Provider) DeleteSession(ctx context.Context, ref provider.SessionRef) error {
	if ref.ID == "" {
		return fmt.Errorf("crush: missing session id")
	}
	dbPath, projectPath, dataDir, err := p.resolveSessionLocation(ctx, ref)
	if err != nil {
		return err
	}
	args := p.sessionCLIArgs("delete", projectPath, dataDir, ref.ID)
	if p.runCLI != nil {
		if err := p.runCLI(ctx, args...); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return deleteSessionRow(ctx, dbPath, ref.ID, true)
}

func deleteSessionRow(ctx context.Context, dbPath, sessionID string, requireFound bool) error {
	db, err := openRW(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON;`); err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionID)
	if err != nil {
		return err
	}
	if requireFound {
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return provider.ErrNotFound
		}
	}
	return nil
}

func (p *Provider) sessionCLIArgs(verb, projectPath, dataDir string, tail ...string) []string {
	args := []string{"session", verb}
	if projectPath != "" {
		args = append(args, "--cwd", projectPath)
	}
	if dataDir != "" && (projectPath == "" || filepath.Clean(dataDir) != filepath.Clean(filepath.Join(projectPath, ".crush"))) {
		args = append(args, "-D", dataDir)
	}
	args = append(args, "--json")
	return append(args, tail...)
}

func (p *Provider) defaultRunCLI(ctx context.Context, args ...string) error {
	cmdName := p.command
	if cmdName == "" {
		cmdName = "crush"
	}
	if _, err := exec.LookPath(cmdName); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, cmdName, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", cmdName, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
