// Package opencode2 implements the OpenCode V2 storage and API contract. The
// public registry wraps it with the V1 reader so both generations can appear
// under one OpenCode provider without confusing their schemas.
package opencode2

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
	_ "modernc.org/sqlite"
)

const ProviderID = "opencode2"

type Provider struct {
	dbPath  string
	command string
	// Elsewhere reports whether another OpenCode store holds a session.
	Elsewhere func(context.Context, string) bool
}

func New() *Provider {
	root := config.AgentDataRoot("opencode")
	dbPath := config.EnvRootOrDefault("OPENCODE2_DB_PATH", filepath.Join(root, "opencode", "opencode2.db"))
	command := config.EnvOrDefault("OPENCODE2_COMMAND", "opencode2")
	return NewAt(dbPath, command)
}

// NewAt builds a V2 storage adapter for a known database and command. The
// unified provider uses it for both the official opencode entry point and the
// former side-by-side opencode2 installation.
func NewAt(dbPath, command string) *Provider { return &Provider{dbPath: dbPath, command: command} }

func (p *Provider) ID() string          { return ProviderID }
func (p *Provider) DisplayName() string { return "OpenCode V2" }

// Installed means a database that carries OpenCode V2's own session table. The
// file exists from the first launch, and a version that predates this schema
// leaves one another cannot read: reporting that as installed turns every scan
// into a failure the whole index pass used to pay for.
func (p *Provider) Installed() bool {
	if _, err := os.Stat(p.dbPath); err != nil {
		return false
	}
	db, err := p.openRO()
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	return sqliteTableExists(db, "session_v2")
}
func (p *Provider) SupportsResume() bool { return true }

// ReadyToWrite reports whether this store has the native model defaults the
// importer needs. A unified installation may contain an empty released store
// beside an active early opencode2 store; choosing the empty one would make a
// compatible setup unable to migrate anything.
func (p *Provider) ReadyToWrite() bool {
	db, err := p.openRO()
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	_, _, err = p.defaults(db)
	return err == nil
}

func (p *Provider) DefaultPaths() []provider.PathSpec {
	return []provider.PathSpec{{Label: "database", Path: p.dbPath, Env: "OPENCODE2_DB_PATH"}}
}

// sqliteTableExists reports whether this database carries that table at all.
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

func (p *Provider) openRO() (*sql.DB, error) {
	return sql.Open("sqlite", util.SQLiteDSN(p.dbPath, "mode=ro&_pragma=busy_timeout(5000)"))
}

type sessionRow struct {
	id, project, title, parent string
	created, updated           int64
}

func (p *Provider) Discover(ctx context.Context, opts provider.DiscoverOpts) ([]model.Summary, error) {
	db, err := p.openRO()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	if !sqliteTableExists(db, "session_v2") {
		// A database from before this schema holds no sessions another can
		// read, which is an empty scan rather than a failed one.
		return nil, nil
	}
	hasArchive, err := sqliteColumnExists(ctx, db, "session_v2", "time_archived")
	if err != nil {
		return nil, err
	}
	parentArchived := "0"
	activeWhere := ""
	if hasArchive {
		activeWhere = ` WHERE child.time_archived IS NULL`
		parentArchived = `EXISTS (SELECT 1 FROM session_v2 parent WHERE parent.id = child.parent_id AND parent.time_archived IS NOT NULL)`
	}
	// The latest message tells a finished answer from the one still streaming,
	// which the session's own update time does not always do.
	lastMessage := "''"
	if sqliteTableExists(db, "session_message") {
		touched, err := sqliteColumnExists(ctx, db, "session_message", "time_updated")
		if err != nil {
			return nil, err
		}
		stamp := "seq"
		if touched {
			stamp = "seq || ':' || time_updated"
		}
		lastMessage = `COALESCE((SELECT ` + stamp + ` FROM session_message WHERE session_id = child.id ORDER BY seq DESC LIMIT 1), '')`
	}
	rows, err := db.QueryContext(ctx, `SELECT id, directory, COALESCE(title,''), COALESCE(parent_id,''), time_created, time_updated, `+
		parentArchived+`, `+lastMessage+` FROM session_v2 child`+activeWhere+` ORDER BY time_updated DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Summary
	for rows.Next() {
		var row sessionRow
		var archived bool
		var last string
		if err := rows.Scan(&row.id, &row.project, &row.title, &row.parent, &row.created, &row.updated, &archived, &last); err != nil {
			return nil, err
		}
		if opts.ProjectFilter != "" && !strings.Contains(row.project, opts.ProjectFilter) {
			continue
		}
		mtime, size := provider.RowFingerprint(row.id, row.project, row.title, row.parent, row.created, row.updated, archived, last)
		if opts.SkipSource != nil && opts.SkipSource(p.dbPath+"#"+row.id, mtime, size) {
			continue
		}
		var count int
		var lastMsgTime sql.NullInt64
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(time_created) FROM session_message WHERE session_id = ? AND type IN ('user','assistant')`, row.id).Scan(&count, &lastMsgTime)
		updated := row.updated
		if lastMsgTime.Valid && lastMsgTime.Int64 > 0 {
			updated = lastMsgTime.Int64
		} else if row.created > 0 {
			updated = row.created
		}
		title := strings.TrimSpace(row.title)
		if title == "" {
			title = p.firstUserTitle(db, row.id)
		}
		if title == "" {
			title = "(OpenCode session)"
		}
		kind := model.SessionKindRoot
		if row.parent != "" {
			kind = model.SessionKindSubagent
		}
		out = append(out, model.Summary{
			ID: row.id, Provider: ProviderID, ProjectPath: row.project, Title: title,
			CreatedAt: time.UnixMilli(row.created), UpdatedAt: time.UnixMilli(updated),
			MessageCount: count, StoragePath: p.dbPath + "#" + row.id,
			SourceMtime: mtime, SourceSize: size, Kind: kind, ParentID: row.parent,
			ParentArchived: archived,
			Migration:      p.migration(db, row.id),
		})
		if opts.Limit > 0 && len(out) >= opts.Limit {
			break
		}
	}
	return out, rows.Err()
}

type messageData struct {
	Text    string `json:"text"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Time struct {
		Created int64 `json:"created"`
	} `json:"time"`
}

func textFromMessage(data string) string {
	var message messageData
	if json.Unmarshal([]byte(data), &message) != nil {
		return ""
	}
	if message.Text != "" {
		return message.Text
	}
	var parts []string
	for _, block := range message.Content {
		if block.Type == "text" && block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// textParts reads the message text OpenCode keeps outside session_message.
// Since late November 2026 an assistant message is stored with an empty content
// list, and its blocks are rows of session_part.
func textParts(ctx context.Context, db *sql.DB, sessionID string) (map[string]string, error) {
	if !sqliteTableExists(db, "session_part") {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT message_id, data FROM session_part WHERE session_id = ? AND type = 'text' ORDER BY message_id, ordinal`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		text := textFromMessage(data)
		if text == "" {
			continue
		}
		if out[id] != "" {
			text = out[id] + "\n" + text
		}
		out[id] = text
	}
	return out, rows.Err()
}

func (p *Provider) firstUserTitle(db *sql.DB, sessionID string) string {
	rows, err := db.Query(`SELECT data FROM session_message WHERE session_id = ? AND type = 'user' ORDER BY seq LIMIT 20`, sessionID)
	if err != nil {
		return ""
	}
	defer func() { _ = rows.Close() }()
	picker := util.NewTitlePicker(80)
	for rows.Next() {
		var data string
		if rows.Scan(&data) == nil {
			picker.Note(textFromMessage(data))
		}
	}
	return picker.Title()
}

func (p *Provider) migration(db *sql.DB, sessionID string) *model.MigrationMeta {
	var raw sql.NullString
	if db.QueryRow(`SELECT metadata FROM session_v2 WHERE id = ?`, sessionID).Scan(&raw) != nil || !raw.Valid {
		return nil
	}
	var wrapped struct {
		Migration *model.MigrationMeta `json:"another_migration"`
	}
	if json.Unmarshal([]byte(raw.String), &wrapped) != nil {
		return nil
	}
	return wrapped.Migration
}

func (p *Provider) Load(ctx context.Context, ref provider.SessionRef) (*model.Conversation, error) {
	db, err := p.openRO()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	var row sessionRow
	row.id = ref.ID
	err = db.QueryRowContext(ctx, `SELECT directory, COALESCE(title,''), COALESCE(parent_id,''), time_created, time_updated FROM session_v2 WHERE id = ?`, ref.ID).
		Scan(&row.project, &row.title, &row.parent, &row.created, &row.updated)
	if err != nil {
		return nil, provider.ErrNotFound
	}
	var lastMsgTime sql.NullInt64
	_ = db.QueryRowContext(ctx, `SELECT MAX(time_created) FROM session_message WHERE session_id = ? AND type IN ('user','assistant')`, ref.ID).Scan(&lastMsgTime)
	updated := row.updated
	if lastMsgTime.Valid && lastMsgTime.Int64 > 0 {
		updated = lastMsgTime.Int64
	} else if row.created > 0 {
		updated = row.created
	}
	conv := &model.Conversation{
		ID: ref.ID, Provider: ProviderID, ProjectPath: row.project, Title: row.title,
		CreatedAt: time.UnixMilli(row.created), UpdatedAt: time.UnixMilli(updated),
		StoragePath: p.dbPath + "#" + ref.ID, Migration: p.migration(db, ref.ID),
	}
	parts, err := textParts(ctx, db, ref.ID)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, type, time_created, data FROM session_message WHERE session_id = ? ORDER BY seq`, ref.ID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, typ, data string
		var created int64
		if err := rows.Scan(&id, &typ, &created, &data); err != nil {
			return nil, err
		}
		var role model.Role
		switch typ {
		case "user":
			role = model.RoleUser
		case "assistant":
			role = model.RoleAssistant
		default:
			continue
		}
		text := textFromMessage(data)
		if text == "" {
			text = parts[id]
		}
		if text == "" {
			continue
		}
		var parsed messageData
		_ = json.Unmarshal([]byte(data), &parsed)
		if parsed.Time.Created > 0 {
			created = parsed.Time.Created
		}
		conv.Messages = append(conv.Messages, model.Message{Role: role, Content: text, Timestamp: time.UnixMilli(created)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(conv.Messages) == 0 {
		return nil, provider.ErrNotFound
	}
	conv.MessageCount = len(conv.Messages)
	if conv.Title == "" {
		conv.Title = p.firstUserTitle(db, ref.ID)
	}
	return conv, nil
}

func (p *Provider) defaults(db *sql.DB) (string, map[string]any, error) {
	var agent string
	var raw string
	err := db.QueryRow(`SELECT COALESCE(agent,''), model FROM session_v2 WHERE model IS NOT NULL AND model <> '' ORDER BY time_updated DESC LIMIT 1`).Scan(&agent, &raw)
	if err != nil {
		return "", nil, fmt.Errorf("OpenCode V2 has no model default yet; run %s once first", p.command)
	}
	var modelRef map[string]any
	if json.Unmarshal([]byte(raw), &modelRef) != nil || modelRef["id"] == nil || modelRef["providerID"] == nil {
		return "", nil, fmt.Errorf("OpenCode V2 latest model reference is invalid")
	}
	if agent == "" {
		agent = "build"
	}
	return agent, modelRef, nil
}

func (p *Provider) Write(ctx context.Context, conv *model.Conversation, opts provider.WriteOpts) (*provider.WriteResult, error) {
	if len(conv.Messages) == 0 {
		return nil, provider.ErrEmptySession
	}
	project := opts.ProjectPath
	if project == "" {
		project = conv.ProjectPath
	}
	if project == "" {
		project, _ = os.Getwd()
	}
	sessionID := oc2ID("ses_")
	result := &provider.WriteResult{SessionID: sessionID, StoragePath: p.dbPath + "#" + sessionID, ProjectPath: project}
	if opts.DryRun {
		return result, nil
	}
	db, err := p.openRO()
	if err != nil {
		return nil, err
	}
	agent, modelRef, err := p.defaults(db)
	_ = db.Close()
	if err != nil {
		return nil, err
	}
	payload, err := importPayload(conv, sessionID, project, agent, modelRef)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "another-opencode2-*.json")
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	defer func() { _ = os.Remove(path) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := p.runImport(ctx, project, path); err != nil {
		return nil, err
	}
	// `opencode2` reports its own exit status, not the server's answer, the
	// same way rename, delete, and move do. The session's own row decides.
	if err := p.awaitSession(ctx, sessionID); err != nil {
		return nil, err
	}
	return result, nil
}

// runImport hands the payload to OpenCode V2's own importer. The subcommand
// moved under `session` during the preview, so the current form is tried first
// and the older top-level one only when the CLI refused to parse the arguments
// at all — a refusal that never reaches the server, so the retry cannot import
// the conversation twice.
func (p *Provider) runImport(ctx context.Context, project, path string) error {
	out, err := p.importOnce(ctx, []string{"session", "import", "--directory", project, path})
	if err == nil {
		return nil
	}
	if isUsageRefusal(out) {
		if _, legacyErr := p.importOnce(ctx, []string{"import", "--directory", project, path}); legacyErr == nil {
			return nil
		}
	}
	return fmt.Errorf("OpenCode import: %w: %s", err, importFailureDetail(out))
}

func (p *Provider) importOnce(ctx context.Context, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, p.command, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// isUsageRefusal reports the CLI printing its own help instead of doing the
// work, which is how an unknown subcommand arrives: a screenful of usage and a
// non-zero exit, with nothing sent to the server.
func isUsageRefusal(out string) bool {
	return strings.Contains(out, "USAGE") && strings.Contains(out, "FLAGS")
}

// importFailureDetail keeps the CLI's own words without pasting a whole help
// dump into a one-line status, where it used to arrive as the single word
// "DESCRIPTION".
func importFailureDetail(out string) string {
	if isUsageRefusal(out) {
		return "this OpenCode V2 build does not accept the import command; upgrade OpenCode"
	}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return truncateForError(line)
		}
	}
	return "no output"
}

// awaitSession waits for an imported session to appear in the database, since
// the import returns before the server has persisted it.
func (p *Provider) awaitSession(ctx context.Context, sessionID string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, err := p.storedTitle(sessionID)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "is gone") {
			return fmt.Errorf("OpenCode import: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("OpenCode import: OpenCode V2 reported success but session %s is not there; nothing was migrated", sessionID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func importPayload(conv *model.Conversation, sessionID, project, agent string, modelRef map[string]any) ([]byte, error) {
	now := time.Now().UnixMilli()
	created, updated := now, now
	if !conv.CreatedAt.IsZero() {
		created = conv.CreatedAt.UnixMilli()
	}
	if !conv.UpdatedAt.IsZero() {
		updated = conv.UpdatedAt.UnixMilli()
	}
	if updated < created {
		updated = created
	}
	title := strings.TrimSpace(conv.Title)
	if title == "" {
		title = "Migrated session"
	}
	zeroTokens := map[string]any{"input": 0, "output": 0, "reasoning": 0, "cache": map[string]any{"read": 0, "write": 0}}
	info := map[string]any{
		"id": sessionID, "projectID": "another-migration", "agent": agent, "model": modelRef,
		"cost": 0, "tokens": zeroTokens, "time": map[string]any{"created": created, "updated": updated},
		"title": title, "location": map[string]any{"directory": project},
		"metadata": map[string]any{"another_migration": model.NewMigrationMeta(conv)},
	}
	var messages []any
	seq := int64(0)
	for _, message := range conv.Messages {
		if message.Role != model.RoleUser && message.Role != model.RoleAssistant || message.PlainText() == "" {
			continue
		}
		ts := message.Timestamp.UnixMilli()
		if message.Timestamp.IsZero() {
			ts = created + seq
		}
		id := oc2ID("msg_")
		if message.Role == model.RoleUser {
			messages = append(messages, map[string]any{
				"id": id, "type": "user", "time": map[string]any{"created": ts},
				"text": message.PlainText(), "files": []any{}, "agents": []any{},
			})
		} else {
			messages = append(messages, map[string]any{
				"id": id, "type": "assistant", "time": map[string]any{"created": ts, "completed": ts},
				"agent": agent, "model": modelRef, "content": []any{map[string]any{"type": "text", "text": message.PlainText()}},
				"finish": "stop", "cost": 0, "tokens": zeroTokens,
			})
		}
		seq++
	}
	if len(messages) == 0 {
		return nil, provider.ErrEmptySession
	}
	return json.Marshal(map[string]any{"info": info, "messages": messages})
}

func oc2ID(prefix string) string {
	raw := strings.ReplaceAll(uuid.New().String(), "-", "")
	if len(raw) > 24 {
		raw = raw[:24]
	}
	return prefix + raw
}

func (p *Provider) ResumeCommand(r provider.WriteResult) string {
	command := p.command
	if command == "" {
		command = "opencode"
	}
	cmd := command + " --session " + util.QuoteArg(r.SessionID)
	if r.ProjectPath != "" {
		return util.CdAnd(r.ProjectPath, cmd)
	}
	return cmd
}

func (p *Provider) RenameSession(ctx context.Context, ref provider.SessionRef, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("OpenCode: title must not be empty")
	}
	data, _ := json.Marshal(map[string]string{"title": title})
	// `opencode2 api` exits 0 on an HTTP 500, so a refused rename arrives here
	// looking exactly like a successful one. The session's own row decides:
	// the server owns it, and it is what another indexes and displays. The
	// common refusal is a session whose directory has been deleted — an old
	// worktree or a temporary checkout — which the server cannot open, so the
	// directory is restored around the whole exchange, including the wait for
	// the server to persist its write.
	return p.withSessionDirectory(ref.ID, func() error {
		if err := p.sendTitle(ctx, ref.ID, data); err != nil {
			return err
		}
		return p.awaitTitle(ctx, ref.ID, title)
	})
}

// sendTitle hands the new title to the server. OpenCode V2 retired the
// dedicated rename route in favour of a session update, so the current form is
// tried first and the older one only when the route itself is missing, the way
// import already handles a subcommand that moved. A rename is the same write
// either way, so the retry cannot half-apply anything.
func (p *Provider) sendTitle(ctx context.Context, sessionID string, data []byte) error {
	out, err := p.apiOnce(ctx, "PATCH", "/api/session/"+sessionID, data)
	if err == nil {
		return nil
	}
	if isMissingRoute(out) {
		if _, legacyErr := p.apiOnce(ctx, "POST", "/api/session/"+sessionID+"/rename", data); legacyErr == nil {
			return nil
		}
	}
	return fmt.Errorf("OpenCode rename: %w: %s", err, strings.TrimSpace(out))
}

func (p *Provider) apiOnce(ctx context.Context, method, path string, data []byte) (string, error) {
	args := []string{"api", method, path}
	if data != nil {
		args = append(args, "--data", string(data))
	}
	cmd := exec.CommandContext(ctx, p.command, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// isMissingRoute reports a 404 the server answered with nothing but the status
// line, which is how a route this build does not serve arrives. A session the
// server cannot find is also a 404, but it carries an error document, and
// retrying that one against a retired route would only replace a clear refusal
// with a worse message.
func isMissingRoute(out string) bool {
	out = strings.TrimSpace(out)
	return strings.Contains(out, "HTTP 404") && !strings.Contains(out, "{")
}

// awaitTitle waits briefly for the server to persist a title, because the API
// call returns before the write is visible in the database.
func (p *Provider) awaitTitle(ctx context.Context, sessionID, want string) error {
	deadline := time.Now().Add(2 * time.Second)
	var stored string
	for {
		var err error
		stored, err = p.storedTitle(sessionID)
		if err != nil {
			return fmt.Errorf("OpenCode rename: %w", err)
		}
		if stored == want {
			return nil
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return fmt.Errorf("OpenCode rename: OpenCode V2 refused the rename, the title is still %q; a session whose directory no longer exists cannot be renamed", stored)
}

func (p *Provider) storedTitle(sessionID string) (string, error) {
	db, err := p.openRO()
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	var title sql.NullString
	err = db.QueryRow(`SELECT title FROM session_v2 WHERE id = ?`, sessionID).Scan(&title)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("session %s is gone", sessionID)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(title.String), nil
}

func (p *Provider) ArchiveSession(ctx context.Context, ref provider.SessionRef, archived bool) error {
	if ref.ID == "" {
		return fmt.Errorf("OpenCode archive: missing session id")
	}
	data, _ := json.Marshal(map[string]bool{"archived": archived})
	return p.withSessionDirectory(ref.ID, func() error {
		if archived {
			if err := p.ensureSessionIdle(ctx, ref.ID); err != nil {
				return fmt.Errorf("OpenCode archive: %w", err)
			}
		}
		out, err := p.apiOnce(ctx, "PATCH", "/api/session/"+ref.ID, data)
		if err != nil {
			return fmt.Errorf("OpenCode archive: %w: %s", err, strings.TrimSpace(out))
		}
		if err := p.awaitArchived(ctx, ref.ID, archived); err != nil {
			return fmt.Errorf("OpenCode archive: %w", err)
		}
		return nil
	})
}

// The TUI's current-session check only sees its own environment. Ask the
// shared service about running turns in other terminals before archiving.
func (p *Provider) ensureSessionIdle(ctx context.Context, sessionID string) error {
	active, err := p.activeSessions(ctx)
	if err != nil {
		return err
	}
	if _, running := active[sessionID]; running {
		return fmt.Errorf("session %s is running and cannot be archived", sessionID)
	}
	return nil
}

// An exit code of 0 can hide an HTTP error. Verify the session's native state
// even when the CLI appears to have accepted the update.
func (p *Provider) awaitArchived(ctx context.Context, sessionID string, want bool) error {
	db, err := p.openRO()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	waitCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for waitCtx.Err() == nil {
		var stamp sql.NullInt64
		err := db.QueryRowContext(waitCtx, `SELECT time_archived FROM session_v2 WHERE id = ?`, sessionID).Scan(&stamp)
		if waitCtx.Err() != nil {
			break
		}
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("session %s is gone", sessionID)
		}
		if err != nil {
			return fmt.Errorf("cannot read session %s's archive state: %w", sessionID, err)
		}
		if stamp.Valid == want {
			return nil
		}
		select {
		case <-waitCtx.Done():
		case <-ticker.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("OpenCode V2 did not persist archived=%t for session %s", want, sessionID)
}

func (p *Provider) DeleteSession(ctx context.Context, ref provider.SessionRef) error {
	if err := p.PreflightDelete(ctx, ref); err != nil {
		return err
	}
	return p.delete(ctx, ref.ID)
}

func (p *Provider) CleanupWrite(ctx context.Context, r provider.WriteResult) error {
	return p.delete(ctx, r.SessionID)
}

func (p *Provider) delete(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("OpenCode: missing session id")
	}
	// Same hidden refusal as rename: the CLI exits 0 on an HTTP 500, and a
	// deletion another believes in but the server refused would be reported as
	// a cleaned-up session that is still there.
	return p.withSessionDirectory(sessionID, func() error {
		out, err := p.deleteCall(ctx, sessionID)
		if err != nil {
			if sessionNotFound(out) {
				// The server has nothing to delete. That is the goal state
				// rather than a failure: a list can hold a row the server has
				// already let go, and calling that a failed delete sends the
				// reader to remove something that is not there. Whether the
				// record is really gone is the database's answer, which
				// awaitGone reads.
				return p.awaitGone(ctx, sessionID)
			}
			// A refusal another cannot explain is worth one more ask. A delete
			// is idempotent, so a second call cannot do harm the first did not,
			// and a server that was mid-restart answers the second.
			if out, err = p.deleteCall(ctx, sessionID); err != nil {
				if sessionNotFound(out) {
					return p.awaitGone(ctx, sessionID)
				}
				return fmt.Errorf("OpenCode delete: %w: %s", err, strings.TrimSpace(out))
			}
		}
		return p.awaitGone(ctx, sessionID)
	})
}

// deleteCall is one DELETE through the agent's own CLI.
func (p *Provider) deleteCall(ctx context.Context, sessionID string) (string, error) {
	cmd := exec.CommandContext(ctx, p.command, "api", "DELETE", "/api/session/"+sessionID)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// sessionNotFound reports the server's own "no such session", the one refusal
// that means there is nothing left to remove.
func sessionNotFound(out string) bool {
	return strings.Contains(out, "SessionNotFoundError")
}

// SupportsRelocate reports both modes: OpenCode V2 owns a native fork and a
// native move, so another never has to re-render the conversation.
func (p *Provider) SupportsRelocate(mode provider.RelocateMode) bool {
	return mode == provider.RelocateFork || mode == provider.RelocateMove
}

// RelocateSession changes the directory a session belongs to. Move is one
// native call. Fork is a native copy followed by that same move, because
// OpenCode V2's fork endpoint deliberately keeps the parent's directory.
func (p *Provider) RelocateSession(ctx context.Context, ref provider.SessionRef, opts provider.RelocateOpts) (*provider.RelocateResult, error) {
	if ref.ID == "" {
		return nil, fmt.Errorf("OpenCode: missing session id")
	}
	directory := strings.TrimSpace(opts.Directory)
	if directory == "" {
		return nil, fmt.Errorf("OpenCode relocate: target directory must not be empty")
	}
	switch opts.Mode {
	case provider.RelocateMove:
		if opts.DryRun {
			return &provider.RelocateResult{
				SessionID: ref.ID, StoragePath: p.dbPath + "#" + ref.ID,
				ProjectPath: directory, Moved: true,
			}, nil
		}
		pending, err := p.moveTo(ctx, ref.ID, directory)
		if err != nil {
			return nil, err
		}
		return &provider.RelocateResult{
			SessionID: ref.ID, StoragePath: p.dbPath + "#" + ref.ID,
			ProjectPath: directory, Moved: true, Pending: pending,
		}, nil
	case provider.RelocateFork:
		if opts.DryRun {
			// The fork's identifier is the server's to assign, so a dry run
			// reports the destination without inventing one.
			return &provider.RelocateResult{ProjectPath: directory}, nil
		}
		forkID, err := p.fork(ctx, ref.ID)
		if err != nil {
			return nil, err
		}
		pending, err := p.moveTo(ctx, forkID, directory)
		if err != nil {
			// A fork left in the source directory is not what was asked for
			// and would look like an accidental duplicate. Take it back.
			if cleanupErr := p.delete(ctx, forkID); cleanupErr != nil {
				return nil, errors.Join(err, fmt.Errorf("clean up fork %s: %w", forkID, cleanupErr))
			}
			return nil, err
		}
		if err := p.verifyForkCarried(ctx, forkID); err != nil {
			return nil, err
		}
		return &provider.RelocateResult{
			SessionID: forkID, StoragePath: p.dbPath + "#" + forkID,
			ProjectPath: directory, Pending: pending,
		}, nil
	default:
		return nil, provider.ErrRelocateUnsupported
	}
}

// fork asks the server to copy the whole history into a new session. The
// "through" boundary means through the last message, so nothing is dropped.
func (p *Provider) fork(ctx context.Context, sessionID string) (string, error) {
	body, _ := json.Marshal(map[string]any{"boundary": map[string]any{"type": "through"}})
	cmd := exec.CommandContext(ctx, p.command, "api", "POST", "/api/session/"+sessionID+"/fork", "--data", string(body))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("OpenCode fork: %w: %s", err, strings.TrimSpace(stderr.String()+stdout.String()))
	}
	var payload struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	raw := strings.TrimSpace(stdout.String())
	if json.Unmarshal([]byte(raw), &payload) != nil || payload.Data.ID == "" {
		// `opencode2 api` exits 0 on an HTTP 500, so a refusal arrives here
		// looking like success with an error document instead of a session.
		return "", fmt.Errorf("OpenCode fork: OpenCode V2 did not return a forked session: %s", truncateForError(raw))
	}
	return payload.Data.ID, nil
}

// moveTo reports pending when the server queued the move behind a running turn
// instead of applying it.
func (p *Provider) moveTo(ctx context.Context, sessionID, directory string) (bool, error) {
	body, _ := json.Marshal(map[string]string{"directory": directory})
	cmd := exec.CommandContext(ctx, p.command, "api", "POST", "/api/session/"+sessionID+"/move", "--data", string(body))
	if out, err := cmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("OpenCode relocate: %w: %s", err, strings.TrimSpace(string(out)))
	}
	// The same silent refusal as rename and delete: exit 0 does not mean the
	// server accepted it. The session's own row decides.
	return p.awaitDirectory(ctx, sessionID, directory)
}

// awaitDirectory waits for the server to persist the new directory, because the
// API call returns before the write is visible in the database. A busy session
// takes the move as an inbox item and applies it only at its next step
// boundary, which can be minutes away; that queued move is an acceptance, not
// a refusal.
func (p *Provider) awaitDirectory(ctx context.Context, sessionID, want string) (bool, error) {
	deadline := time.Now().Add(2 * time.Second)
	var stored string
	for {
		var err error
		stored, err = p.storedDirectory(sessionID)
		if err != nil {
			return false, fmt.Errorf("OpenCode relocate: %w", err)
		}
		if stored == want {
			return false, nil
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	queued, err := p.queuedMove(sessionID, want)
	if err != nil {
		return false, fmt.Errorf("OpenCode relocate: %w", err)
	}
	if queued {
		return true, nil
	}
	return false, fmt.Errorf("OpenCode relocate: OpenCode V2 refused the move, the directory is still %q; check that %s exists and is a project OpenCode V2 can open", stored, want)
}

// queuedMove reports whether the session's inbox holds a move to directory.
func (p *Provider) queuedMove(sessionID, directory string) (bool, error) {
	db, err := p.openRO()
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(`SELECT payload FROM session_inbox WHERE session_id = ? AND type = 'move'`, sessionID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return false, err
		}
		var move struct {
			Location struct {
				Directory string `json:"directory"`
			} `json:"location"`
		}
		if json.Unmarshal([]byte(payload), &move) == nil && move.Location.Directory == directory {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (p *Provider) storedDirectory(sessionID string) (string, error) {
	db, err := p.openRO()
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	var directory sql.NullString
	err = db.QueryRow(`SELECT directory FROM session_v2 WHERE id = ?`, sessionID).Scan(&directory)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("session %s is gone", sessionID)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(directory.String), nil
}

// verifyForkCarried refuses to report a relocate that produced an empty
// session, which would look like a successful move of a lost conversation.
func (p *Provider) verifyForkCarried(ctx context.Context, sessionID string) error {
	db, err := p.openRO()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_message WHERE session_id = ? AND type IN ('user','assistant')`, sessionID).Scan(&count); err != nil {
		return fmt.Errorf("OpenCode relocate: verify fork: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("OpenCode relocate: fork %s carried no messages", sessionID)
	}
	return nil
}

func truncateForError(s string) string {
	const limit = 200
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// awaitGone waits for a deleted session to leave the database.
func (p *Provider) awaitGone(ctx context.Context, sessionID string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, err := p.storedTitle(sessionID)
		if err != nil && strings.Contains(err.Error(), "is gone") {
			return nil
		}
		if err != nil {
			return fmt.Errorf("OpenCode delete: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("OpenCode delete: OpenCode V2 refused the deletion, session %s is still in its database", sessionID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
