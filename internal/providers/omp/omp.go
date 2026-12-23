// Package omp reads, writes, renames, and deletes sessions for the oh-my-pi (OMP) coding agent.
package omp

import (
	"bytes"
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
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
	_ "modernc.org/sqlite"
)

const ProviderID = "omp"

const (
	sessionFormatVersion = 3
	migrationCustomType  = "another-migration"
)

type Provider struct {
	root string
}

// New constructs an OMP provider using the resolved OMP agent directory.
func New() *Provider {
	return NewAt(AgentDir())
}

// NewAt constructs an OMP provider rooted at an explicit agent directory.
func NewAt(root string) *Provider {
	return &Provider{root: root}
}

func (p *Provider) ID() string           { return ProviderID }
func (p *Provider) DisplayName() string  { return "OMP" }
func (p *Provider) SupportsResume() bool { return true }

func (p *Provider) sessionsRoot() string  { return filepath.Join(p.root, "sessions") }
func (p *Provider) historyDBPath() string { return filepath.Join(p.root, "history.db") }

func (p *Provider) DefaultPaths() []provider.PathSpec {
	return []provider.PathSpec{{Label: "sessions", Path: p.sessionsRoot(), Env: AgentDirEnv}}
}

func (p *Provider) Installed() bool {
	if _, err := exec.LookPath("omp"); err == nil {
		return true
	}
	st, err := os.Stat(p.sessionsRoot())
	return err == nil && st.IsDir()
}

type ompEvent struct {
	Type       string          `json:"type"`
	V          int             `json:"v"`
	ID         string          `json:"id"`
	ParentID   *string         `json:"parentId"`
	Timestamp  string          `json:"timestamp"`
	Title      string          `json:"title"`
	Source     string          `json:"source"`
	UpdatedAt  string          `json:"updatedAt"`
	Name       string          `json:"name"`
	CustomType string          `json:"customType"`
	Message    *ompMessage     `json:"message"`
	Data       json.RawMessage `json:"data"`
	Version    int             `json:"version"`
	CWD        string          `json:"cwd"`
}

type ompMessage struct {
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"`
	Timestamp int64           `json:"timestamp"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func blockText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []contentBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// titleTracker resolves OMP's native title and source across Line 1's slot,
// title_change events, and legacy session_info rows.
type titleTracker struct {
	title        string
	source       string
	legacy       string
	sawSlot      bool
	sawChange    bool
	sawFirstLine bool
}

func (t *titleTracker) note(e ompEvent) {
	first := !t.sawFirstLine
	t.sawFirstLine = true
	switch e.Type {
	case "title":
		if first && e.V == 1 {
			if name := strings.TrimSpace(e.Title); name != "" {
				t.title = name
				t.source = strings.TrimSpace(e.Source)
				t.sawSlot = true
			}
		}
	case "title_change":
		name := strings.TrimSpace(e.Title)
		t.title = name
		if name != "" {
			t.source = strings.TrimSpace(e.Source)
		} else {
			t.source = ""
		}
		t.sawChange = true
	case "session_info":
		t.legacy = strings.TrimSpace(e.Name)
	}
}

func (t *titleTracker) resolve() (title, source string) {
	if !t.sawSlot && !t.sawChange && t.title == "" && t.legacy != "" {
		return t.legacy, ""
	}
	return t.title, t.source
}

// TitleInfo reads an OMP session JSONL file and returns its native title and
// source ("user", "auto", or "") without falling back to the first user prompt.
func TitleInfo(ctx context.Context, path string) (title, source string, err error) {
	if strings.TrimSpace(path) == "" {
		return "", "", fmt.Errorf("omp: empty session path")
	}
	var tracker titleTracker
	err = util.ReadJSONLLines(path, 0, func(line []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var e ompEvent
		if json.Unmarshal(line, &e) == nil {
			tracker.note(e)
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	title, source = tracker.resolve()
	return title, source, nil
}

// NativeTitle returns the native title recorded in the OMP session file, or ""
// when unnamed.
func (p *Provider) NativeTitle(ctx context.Context, ref provider.SessionRef) (string, error) {
	path, err := p.resolvePath(ref)
	if err != nil {
		return "", err
	}
	title, _, err := TitleInfo(ctx, path)
	return title, err
}

func (p *Provider) Discover(ctx context.Context, opts provider.DiscoverOpts) ([]model.Summary, error) {
	root := p.sessionsRoot()
	buckets, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var out []model.Summary
	for _, bucket := range buckets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		bucketPath := filepath.Join(root, bucket.Name())
		if !bucket.IsDir() {
			info, statErr := os.Stat(bucketPath)
			if statErr != nil || !info.IsDir() {
				continue
			}
		}
		entries, readErr := os.ReadDir(bucketPath)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return nil, readErr
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			// Walk strictly 2 levels (<sessions>/<bucket>/*.jsonl); never descend into
			// <bucket>/<stem>/ subagent artifact directories.
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
				continue
			}
			path := filepath.Join(bucketPath, entry.Name())
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			if !info.Mode().IsRegular() {
				statInfo, statErr := os.Stat(path)
				if statErr != nil || statInfo.IsDir() {
					continue
				}
				info = statInfo
			}
			if opts.SkipSource != nil && opts.SkipSource(path, info.ModTime().UnixNano(), info.Size()) {
				continue
			}
			if opts.SkipSource == nil && opts.SkipUnchanged != nil && opts.SkipUnchanged(path, info.ModTime().Unix()) {
				continue
			}
			data, err := scan(ctx, path, info)
			if err != nil {
				return nil, err
			}
			if data.id == "" {
				continue
			}
			if len(data.messages) == 0 && isDraftOnlySession(path) {
				continue
			}
			if opts.ProjectFilter != "" && !strings.Contains(data.project, opts.ProjectFilter) {
				continue
			}
			out = append(out, model.Summary{
				ID:           data.id,
				Provider:     ProviderID,
				ProjectPath:  data.project,
				Title:        data.title,
				CreatedAt:    data.createdAt,
				UpdatedAt:    data.updatedAt,
				MessageCount: len(data.messages),
				StoragePath:  path,
				Kind:         model.SessionKindRoot,
				SourceMtime:  info.ModTime().UnixNano(),
				SourceSize:   info.Size(),
				Migration:    data.migration,
			})
			if opts.Limit > 0 && len(out) >= opts.Limit {
				return out, nil
			}
		}
	}
	return out, nil
}

func isDraftOnlySession(jsonlPath string) bool {
	stem := strings.TrimSuffix(jsonlPath, ".jsonl")
	_, err := os.Stat(filepath.Join(stem, ".draft-only-session"))
	return err == nil
}

type transcript struct {
	id          string
	project     string
	title       string
	nativeTitle string
	titleSource string
	createdAt   time.Time
	updatedAt   time.Time
	messages    []model.Message
	migration   *model.MigrationMeta
}

func scan(ctx context.Context, path string, st os.FileInfo) (transcript, error) {
	if st == nil {
		var err error
		st, err = os.Stat(path)
		if err != nil {
			return transcript{}, err
		}
	}
	out := transcript{
		id: sessionIDFromFilename(filepath.Base(path)),
	}
	origin := util.NewOriginDirectory(decodeSessionDirName(filepath.Base(filepath.Dir(path))))
	var titles titleTracker
	var allRows []ompEvent
	var treeRows []ompEvent

	if err := util.ReadJSONLLines(path, 0, func(line []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if meta, ok := model.ParseMigrationMeta(line); ok {
			out.migration = meta
		}
		var e ompEvent
		if json.Unmarshal(line, &e) != nil {
			return nil
		}
		titles.note(e)
		if e.Type == "session" {
			if e.ID != "" {
				out.id = e.ID
			}
			origin.Note(e.CWD)
			if ts := util.ParseTime(e.Timestamp); !ts.IsZero() {
				out.createdAt = ts
			}
		}
		allRows = append(allRows, e)
		if e.ID != "" {
			treeRows = append(treeRows, e)
		}
		return nil
	}); err != nil {
		return transcript{}, err
	}

	chain := activeBranch(allRows, treeRows)
	picker := util.NewTitlePicker(80)
	for _, e := range chain {
		if e.Type != "message" || e.Message == nil {
			continue
		}
		var role model.Role
		switch e.Message.Role {
		case "user":
			role = model.RoleUser
		case "assistant":
			role = model.RoleAssistant
		default:
			continue
		}
		text := blockText(e.Message.Content)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if role == model.RoleUser && util.SkipUserMessage(text) {
			continue
		}
		ts := util.ParseTime(e.Timestamp)
		if ts.IsZero() && e.Message.Timestamp > 0 {
			ts = time.UnixMilli(e.Message.Timestamp).UTC()
		}
		out.messages = append(out.messages, model.Message{
			Role: role, Content: text, Timestamp: ts,
		})
		if out.createdAt.IsZero() && !ts.IsZero() {
			out.createdAt = ts
		}
		if !ts.IsZero() && (out.updatedAt.IsZero() || ts.After(out.updatedAt)) {
			out.updatedAt = ts
		}
		if role == model.RoleUser {
			picker.Note(text)
		}
	}

	if out.createdAt.IsZero() {
		out.createdAt = st.ModTime()
	}
	if out.updatedAt.IsZero() {
		out.updatedAt = out.createdAt
	}
	out.project = origin.Path()
	out.nativeTitle, out.titleSource = titles.resolve()
	out.title = out.nativeTitle
	if out.title == "" {
		out.title = picker.TitleOr("(omp session)")
	}
	return out, nil
}

func activeBranch(allRows, treeRows []ompEvent) []ompEvent {
	if len(treeRows) == 0 {
		return allRows
	}
	byID := make(map[string]ompEvent, len(treeRows))
	for _, row := range treeRows {
		byID[row.ID] = row
	}
	chain := make([]ompEvent, 0, len(treeRows))
	for current, seen := treeRows[len(treeRows)-1], map[string]bool{}; current.ID != "" && !seen[current.ID]; {
		seen[current.ID] = true
		chain = append(chain, current)
		if current.ParentID == nil || *current.ParentID == "" {
			break
		}
		next, ok := byID[*current.ParentID]
		if !ok {
			break
		}
		current = next
	}
	for l, r := 0, len(chain)-1; l < r; l, r = l+1, r-1 {
		chain[l], chain[r] = chain[r], chain[l]
	}
	return chain
}

func sessionIDFromFilename(base string) string {
	base = strings.TrimSuffix(base, ".jsonl")
	if idx := strings.LastIndex(base, "_"); idx >= 0 {
		return base[idx+1:]
	}
	return base
}

func (p *Provider) Load(ctx context.Context, ref provider.SessionRef) (*model.Conversation, error) {
	path, err := p.resolvePath(ref)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, provider.ErrNotFound
	}
	data, err := scan(ctx, path, st)
	if err != nil {
		return nil, err
	}
	if len(data.messages) == 0 {
		return nil, provider.ErrNotFound
	}
	return &model.Conversation{
		ID:           data.id,
		Provider:     ProviderID,
		ProjectPath:  data.project,
		Title:        data.title,
		CreatedAt:    data.createdAt,
		UpdatedAt:    data.updatedAt,
		Messages:     data.messages,
		MessageCount: len(data.messages),
		StoragePath:  path,
		Migration:    data.migration,
	}, nil
}

func (p *Provider) resolvePath(ref provider.SessionRef) (string, error) {
	if ref.StoragePath != "" {
		return ref.StoragePath, nil
	}
	return p.findSessionFile(ref)
}

func (p *Provider) findSessionFile(ref provider.SessionRef) (string, error) {
	if ref.ID == "" {
		return "", provider.ErrNotFound
	}
	if ref.ProjectPath != "" {
		dir := filepath.Join(p.sessionsRoot(), encodeSessionDirName(ref.ProjectPath))
		if found := findInDir(dir, ref.ID); found != "" {
			return found, nil
		}
	}
	buckets, err := os.ReadDir(p.sessionsRoot())
	if err != nil {
		return "", provider.ErrNotFound
	}
	for _, bucket := range buckets {
		dir := filepath.Join(p.sessionsRoot(), bucket.Name())
		if found := findInDir(dir, ref.ID); found != "" {
			return found, nil
		}
	}
	return "", provider.ErrNotFound
}

func findInDir(dir, id string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		name := e.Name()
		if name == id+".jsonl" || strings.HasSuffix(name, "_"+id+".jsonl") {
			return filepath.Join(dir, name)
		}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if headerID(path) == id {
			return path
		}
	}
	return ""
}

func headerID(path string) string {
	var id string
	_ = util.ReadJSONLLines(path, 3, func(line []byte) error {
		var e ompEvent
		if json.Unmarshal(line, &e) == nil && e.Type == "session" && e.ID != "" {
			id = e.ID
		}
		return nil
	})
	return id
}

type eventChain struct {
	rows   []string
	parent *string
	err    error
}

func (c *eventChain) add(e map[string]any) {
	if c.err != nil {
		return
	}
	id := uuid.New().String()[:8]
	e["id"] = id
	e["parentId"] = c.parent
	if _, ok := e["timestamp"]; !ok {
		e["timestamp"] = nowISO()
	}
	b, err := json.Marshal(e)
	if err != nil {
		c.err = err
		return
	}
	c.rows = append(c.rows, string(b))
	c.parent = &id
}

func sessionStamp(t time.Time) string {
	return fmt.Sprintf("%s%03dZ", t.UTC().Format("2006-01-02T15-04-05-"), t.UTC().Nanosecond()/int(time.Millisecond))
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func isoOrNow(ts time.Time) string {
	if ts.IsZero() {
		return nowISO()
	}
	return ts.UTC().Format("2006-01-02T15:04:05.000Z")
}

func unixMillis(ts time.Time) int64 {
	if ts.IsZero() {
		return time.Now().UTC().UnixMilli()
	}
	return ts.UTC().UnixMilli()
}

func zeroUsage() map[string]any {
	return map[string]any{
		"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0,
		"cost": map[string]any{
			"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0,
		},
	}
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

	sessionID := uuid.New().String()
	now := time.Now().UTC()
	dir := filepath.Join(p.sessionsRoot(), encodeSessionDirName(project))
	path := filepath.Join(dir, fmt.Sprintf("%s_%s.jsonl", sessionStamp(now), sessionID))
	if opts.DryRun {
		return &provider.WriteResult{SessionID: sessionID, StoragePath: path, ProjectPath: project}, nil
	}

	title := strings.TrimSpace(conv.Title)
	slotSource := ""
	if title != "" {
		slotSource = "user"
	}
	slotBytes, err := serializeTitleSlot(title, slotSource, isoOrNow(now))
	if err != nil {
		return nil, err
	}
	header, err := json.Marshal(map[string]any{
		"type":      "session",
		"version":   sessionFormatVersion,
		"id":        sessionID,
		"timestamp": isoOrNow(now),
		"cwd":       project,
	})
	if err != nil {
		return nil, err
	}

	chain := &eventChain{}
	chain.add(map[string]any{
		"type":       "custom",
		"customType": migrationCustomType,
		"data":       model.NewMigrationMeta(conv),
	})

	wrote := 0
	for _, m := range conv.Messages {
		if m.Role != model.RoleUser && m.Role != model.RoleAssistant {
			continue
		}
		text := m.PlainText()
		if strings.TrimSpace(text) == "" {
			continue
		}
		role := "user"
		if m.Role == model.RoleAssistant {
			role = "assistant"
		}
		message := map[string]any{
			"role":      role,
			"content":   []any{map[string]any{"type": "text", "text": text}},
			"timestamp": unixMillis(m.Timestamp),
		}
		if role == "assistant" {
			message["api"] = "omp-messages"
			message["provider"] = "another"
			message["model"] = "migration"
			message["stopReason"] = "stop"
			message["usage"] = zeroUsage()
		}
		chain.add(map[string]any{
			"type":      "message",
			"timestamp": isoOrNow(m.Timestamp),
			"message":   message,
		})
		wrote++
	}
	if wrote == 0 {
		return nil, provider.ErrEmptySession
	}
	if chain.err != nil {
		return nil, chain.err
	}

	var buf bytes.Buffer
	buf.Write(slotBytes)
	buf.Write(header)
	buf.WriteByte('\n')
	for _, row := range chain.rows {
		buf.WriteString(row)
		buf.WriteByte('\n')
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := util.WriteFileAtomic(path, buf.Bytes(), 0o644); err != nil {
		return nil, err
	}
	if title != "" {
		if err := upsertHistoryTitle(ctx, p.historyDBPath(), sessionID, title, now.Unix()); err != nil {
			_ = os.Remove(path)
			return nil, err
		}
	}
	return &provider.WriteResult{SessionID: sessionID, StoragePath: path, ProjectPath: project}, nil
}

func (p *Provider) ResumeCommand(r provider.WriteResult) string {
	cmd := "omp --resume " + util.QuoteArg(r.SessionID)
	if r.ProjectPath != "" {
		return util.CdAnd(r.ProjectPath, cmd)
	}
	return cmd
}

func (p *Provider) RenameSession(ctx context.Context, ref provider.SessionRef, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("omp: title must not be empty")
	}
	path, err := p.resolvePath(ref)
	if err != nil {
		return err
	}
	if err := p.insideSessionsRoot(path); err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return provider.ErrNotFound
	} else if err != nil {
		return err
	}
	if isSessionLocked(path) {
		return fmt.Errorf("omp: refusing rename while session is open and locked: %s", path)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := splitNonEmptyLines(raw)
	if len(lines) == 0 {
		return provider.ErrNotFound
	}

	now := time.Now().UTC()
	nowStr := isoOrNow(now)
	slotBytes, err := serializeTitleSlot(title, "user", nowStr)
	if err != nil {
		return err
	}

	startIdx := 0
	var firstProbe struct {
		Type string `json:"type"`
		V    int    `json:"v"`
	}
	if json.Unmarshal(lines[0], &firstProbe) == nil && firstProbe.Type == "title" && firstProbe.V == 1 {
		startIdx = 1
	}

	sessionID := ref.ID
	var lastID string
	for _, line := range lines {
		var row struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if json.Unmarshal(line, &row) == nil {
			if row.Type == "session" && row.ID != "" && sessionID == "" {
				sessionID = row.ID
			}
			if row.ID != "" {
				lastID = row.ID
			}
		}
	}
	if sessionID == "" {
		sessionID = sessionIDFromFilename(filepath.Base(path))
	}

	var parent any
	if lastID != "" {
		parent = lastID
	}
	changeRow, err := json.Marshal(map[string]any{
		"type":      "title_change",
		"id":        uuid.New().String()[:8],
		"parentId":  parent,
		"timestamp": nowStr,
		"title":     title,
		"source":    "user",
	})
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	buf.Write(slotBytes)
	for _, line := range lines[startIdx:] {
		buf.Write(line)
		buf.WriteByte('\n')
	}
	buf.Write(changeRow)
	buf.WriteByte('\n')

	if err := util.WriteFileAtomic(path, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if sessionID != "" {
		if err := upsertHistoryTitle(ctx, p.historyDBPath(), sessionID, title, now.Unix()); err != nil {
			return fmt.Errorf("omp: updated session file but failed to update history.db: %w", errors.Join(provider.ErrPartial, err))
		}
	}
	return nil
}

func (p *Provider) PreflightDelete(_ context.Context, ref provider.SessionRef) error {
	_, err := p.deletable(ref)
	return err
}

// deletable resolves the session file a delete would remove and applies its
// fences.
func (p *Provider) deletable(ref provider.SessionRef) (string, error) {
	path, err := p.resolvePath(ref)
	if err != nil {
		return "", err
	}
	if err := p.insideSessionsRoot(path); err != nil {
		return "", err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return "", provider.ErrNotFound
	} else if err != nil {
		return "", err
	}
	if isSessionLocked(path) {
		return "", provider.Refuse(fmt.Errorf("omp: refusing delete while session is open and locked: %s", path))
	}
	return path, nil
}

func (p *Provider) DeleteSession(ctx context.Context, ref provider.SessionRef) error {
	path, err := p.deletable(ref)
	if err != nil {
		return err
	}

	sessionID := ref.ID
	if sessionID == "" {
		sessionID = headerID(path)
	}
	if sessionID == "" {
		sessionID = sessionIDFromFilename(filepath.Base(path))
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(sessionLockPath(path)); err != nil && !os.IsNotExist(err) {
		return err
	}
	stemDir := strings.TrimSuffix(path, ".jsonl")
	if stemDir != "" && stemDir != filepath.Dir(path) {
		if err := os.RemoveAll(stemDir); err != nil {
			return err
		}
	}
	if sessionID != "" {
		return deleteHistorySession(ctx, p.historyDBPath(), sessionID, true)
	}
	return nil
}

func (p *Provider) CleanupWrite(ctx context.Context, r provider.WriteResult) error {
	if err := p.insideSessionsRoot(r.StoragePath); err != nil {
		return err
	}
	if err := os.Remove(r.StoragePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if r.SessionID != "" {
		return deleteHistorySession(ctx, p.historyDBPath(), r.SessionID, false)
	}
	return nil
}

func (p *Provider) insideSessionsRoot(path string) error {
	rel, err := filepath.Rel(p.sessionsRoot(), path)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(rel) || !strings.HasSuffix(rel, ".jsonl") {
		return fmt.Errorf("omp: refusing operation outside sessions root: %s", path)
	}
	return nil
}

func splitNonEmptyLines(raw []byte) [][]byte {
	parts := bytes.Split(raw, []byte("\n"))
	out := make([][]byte, 0, len(parts))
	for _, line := range parts {
		trimmed := bytes.TrimRight(line, "\r")
		if len(bytes.TrimSpace(trimmed)) == 0 {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func openHistoryRW(dbPath string) (*sql.DB, error) {
	return sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
}

func upsertHistoryTitle(ctx context.Context, dbPath, sessionID, title string, updatedAt int64) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return err
	}
	db, err := openHistoryRW(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS session_titles (
		session_id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		updated_at INTEGER NOT NULL DEFAULT (CAST(strftime('%s','now') AS INTEGER))
	);`); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO session_titles (session_id, title, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET title = excluded.title, updated_at = excluded.updated_at`,
		sessionID, title, updatedAt)
	return err
}

func deleteHistorySession(ctx context.Context, dbPath, sessionID string, includeRecaps bool) error {
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := openHistoryRW(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	tables := []string{"session_titles"}
	if includeRecaps {
		tables = append(tables, "session_recaps")
	}
	for _, table := range tables {
		if !sqliteTableExists(ctx, db, table) {
			continue
		}
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE session_id = ?`, table), sessionID); err != nil {
			return err
		}
	}
	return nil
}

func sqliteTableExists(ctx context.Context, db *sql.DB, table string) bool {
	var name string
	err := db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	return err == nil && name == table
}
