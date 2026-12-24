package grok

// The classic store, which the public installer's Grok Build writes:
// sessions/<percent-encoded cwd>/<id>/ with summary.json and updates.jsonl.
// A directory too long to encode is named by a slug and keeps its path in a
// .cwd file. Directory names are only ever listed, never built from a path.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

const (
	classicStoreDir = "sessions"
	summaryName     = "summary.json"
	updatesName     = "updates.jsonl"
	cwdName         = ".cwd"
)

func (p *Provider) classicRoot() string { return filepath.Join(p.root, classicStoreDir) }

func (p *Provider) isClassic(dir string) bool {
	return sameDir(filepath.Dir(filepath.Dir(dir)), p.classicRoot())
}

// storagePath is the file a session's index row points at.
func (p *Provider) storagePath(dir string) string {
	if p.isClassic(dir) {
		return filepath.Join(dir, updatesName)
	}
	return filepath.Join(dir, storeName)
}

// realDirs lists the directories in dir; links to directories are left out.
func realDirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	return out, nil
}

// classicDirs finds everything named id in the classic store.
func (p *Provider) classicDirs(id string) ([]string, error) {
	groups, err := realDirs(p.classicRoot())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, group := range groups {
		dir := filepath.Join(group, id)
		_, err := os.Lstat(dir)
		if err == nil {
			out = append(out, dir)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return out, nil
}

// classicTombstoned reports a session deleted by a Grok of the agent-host kind,
// which shares the home.
func (p *Provider) classicTombstoned(id string) bool {
	return tombstoned(p.sessionsRoot(), id)
}

func realClassicSession(dir string) bool {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return false
	}
	if info, err := os.Lstat(filepath.Join(dir, summaryName)); err != nil || !info.Mode().IsRegular() {
		return false
	}
	info, err := os.Lstat(filepath.Join(dir, updatesName))
	return os.IsNotExist(err) || err == nil && info.Mode().IsRegular()
}

type classicSummary struct {
	Info struct {
		ID  string `json:"id"`
		CWD string `json:"cwd"`
	} `json:"info"`
	SessionSummary string    `json:"session_summary"`
	GeneratedTitle string    `json:"generated_title"`
	TitleIsManual  bool      `json:"title_is_manual"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	SessionKind    string    `json:"session_kind"`
}

func readClassicSummary(dir string) (classicSummary, error) {
	var summary classicSummary
	path := filepath.Join(dir, summaryName)
	data, err := os.ReadFile(path)
	if err != nil {
		return summary, err
	}
	if err := json.Unmarshal(data, &summary); err != nil {
		return summary, fmt.Errorf("parse %s: %w", path, err)
	}
	if id := filepath.Base(dir); summary.Info.ID != id {
		return summary, fmt.Errorf("grok: %s names session %q, not %s", path, summary.Info.ID, id)
	}
	return summary, nil
}

func (s classicSummary) title() string {
	if title := strings.TrimSpace(s.GeneratedTitle); title != "" {
		return title
	}
	return strings.TrimSpace(s.SessionSummary)
}

// project is the session's working directory: as the summary records it, or as
// its group directory does.
func (s classicSummary) project(dir string) string {
	path := s.Info.CWD
	if path == "" {
		path = groupProject(filepath.Dir(dir))
	}
	if !filepath.IsAbs(path) {
		return path
	}
	return util.NormalizeProjectPath(path)
}

// groupProject reads the working directory a group stands for: from its .cwd
// file, else by decoding its name. Only an absolute path of this system counts.
func groupProject(group string) string {
	var path string
	marker := filepath.Join(group, cwdName)
	if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
		if f, err := os.Open(marker); err == nil {
			data, err := io.ReadAll(io.LimitReader(f, 64<<10))
			_ = f.Close()
			if err == nil {
				path = strings.TrimRight(string(data), "\r\n")
			}
		}
	} else if decoded, err := url.PathUnescape(filepath.Base(group)); err == nil {
		path = decoded
	}
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	return path
}

// classicParents maps each subagent to the session that started it, which only
// the parent records.
func classicParents(sessions []string) map[string]string {
	parents := map[string]string{}
	for _, dir := range sessions {
		children, err := realDirs(filepath.Join(dir, "subagents"))
		if err != nil {
			continue
		}
		for _, child := range children {
			parents[filepath.Base(child)] = filepath.Base(dir)
		}
	}
	return parents
}

func (p *Provider) discoverClassic(ctx context.Context, priority int, opts provider.DiscoverOpts) ([]model.Summary, error) {
	groups, err := realDirs(p.classicRoot())
	if err != nil {
		return nil, err
	}
	var sessions []string
	for _, group := range groups {
		// One project that cannot be listed must not hide the others.
		found, err := realDirs(group)
		if err == nil {
			sessions = append(sessions, found...)
		}
	}
	parents := classicParents(sessions)
	var out []model.Summary
	for _, dir := range sessions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := filepath.Base(dir)
		if !sessionIDPattern.MatchString(id) || p.classicTombstoned(id) || !realClassicSession(dir) {
			continue
		}
		sm, err := p.summarizeClassic(dir, opts)
		if err != nil || sm == nil {
			continue
		}
		if sm.Kind == model.SessionKindSubagent {
			sm.ParentID = parents[id]
		}
		sm.SourcePriority = priority
		out = append(out, *sm)
	}
	return out, nil
}

func classicStamp(dir string) (time.Time, int64, error) {
	summary, err := os.Stat(filepath.Join(dir, summaryName))
	if err != nil {
		return time.Time{}, 0, err
	}
	mtime, size := summary.ModTime(), summary.Size()
	for _, name := range []string{updatesName, sidecarName} {
		info, err := os.Stat(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return time.Time{}, 0, err
		}
		if info.ModTime().After(mtime) {
			mtime = info.ModTime()
		}
		size += info.Size()
	}
	return mtime, size, nil
}

// summarizeClassic is summarize for the classic store, which has no archive.
func (p *Provider) summarizeClassic(dir string, opts provider.DiscoverOpts) (*model.Summary, error) {
	summary, summaryErr := readClassicSummary(dir)
	if summaryErr == nil && opts.ProjectFilter != "" && !strings.Contains(summary.project(dir), opts.ProjectFilter) {
		return nil, nil
	}
	stamp, size, err := classicStamp(dir)
	if err != nil {
		return nil, err
	}
	storage := filepath.Join(dir, updatesName)
	if opts.SkipSource != nil && opts.SkipSource(storage, stamp.UnixNano(), size) {
		return nil, nil
	}
	if opts.SkipSource == nil && opts.SkipUnchanged != nil && opts.SkipUnchanged(storage, stamp.Unix()) {
		return nil, nil
	}
	if summaryErr != nil {
		return nil, summaryErr
	}
	conv, err := p.loadClassic(filepath.Base(dir), dir, 0)
	if err != nil {
		return nil, err
	}
	kind := model.SessionKindRoot
	if summary.SessionKind == "subagent" {
		kind = model.SessionKindSubagent
	}
	return &model.Summary{
		ID: conv.ID, Provider: ProviderID, ProjectPath: conv.ProjectPath, Title: conv.Title,
		CreatedAt: conv.CreatedAt, UpdatedAt: conv.UpdatedAt, MessageCount: conv.MessageCount,
		StoragePath: storage, SourceMtime: stamp.UnixNano(), SourceSize: size,
		Kind: kind, Migration: conv.Migration,
	}, nil
}

// loadClassic reads one classic session, keeping the last limit messages when
// limit > 0.
func (p *Provider) loadClassic(id, dir string, limit int) (*model.Conversation, error) {
	summary, err := readClassicSummary(dir)
	if err != nil {
		return nil, err
	}
	messages, err := readUpdates(filepath.Join(dir, updatesName))
	if errors.Is(err, os.ErrNotExist) || err == nil && len(messages) == 0 {
		return nil, provider.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	conv := &model.Conversation{
		ID: id, Provider: ProviderID, StoragePath: filepath.Join(dir, updatesName),
		ProjectPath: summary.project(dir), Title: summary.title(),
		CreatedAt: summary.CreatedAt, UpdatedAt: summary.UpdatedAt,
	}
	if conv.Title == "" {
		picker := util.NewTitlePicker(80)
		for _, m := range messages {
			if m.Role == model.RoleUser {
				picker.Note(m.Content)
			}
		}
		conv.Title = picker.TitleOr(untitled)
	}
	if conv.UpdatedAt.IsZero() {
		conv.UpdatedAt = conv.CreatedAt
	}
	migration, err := readSidecar(dir)
	if err != nil {
		return nil, err
	}
	if migration != nil {
		conv.Migration = &migration.Marker
	}
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	conv.Messages, conv.MessageCount = messages, len(messages)
	return conv, nil
}

type updateLine struct {
	Timestamp int64 `json:"timestamp"`
	Params    struct {
		Update struct {
			Kind    string          `json:"sessionUpdate"`
			Content json.RawMessage `json:"content"`
			Target  *int            `json:"target_prompt_index"`
			Meta    struct {
				PromptIndex *int `json:"promptIndex"`
				Synthetic   bool `json:"syntheticPrompt"`
				Hidden      bool `json:"hideFromScrollback"`
			} `json:"_meta"`
		} `json:"update"`
		Meta struct {
			AtMs int64 `json:"agentTimestampMs"`
		} `json:"_meta"`
	} `json:"params"`
}

// readUpdates replays the transcript Grok shows on screen. It keeps what
// compaction takes from the model and drops what a rewind took back. Chunks of
// one role make one message until the other role, a tool call, thinking, or the
// end of the turn comes between.
func readUpdates(path string) ([]model.Message, error) {
	type entry struct {
		model.Message
		prompt int
	}
	var entries []entry
	// Grok numbers prompts from zero, counting every one it shows.
	current, next, open := -1, 0, false
	err := util.ReadJSONLLines(path, 0, func(data []byte) error {
		var line updateLine
		// A line cut short by a running Grok is left for the next read.
		if json.Unmarshal(data, &line) != nil {
			return nil
		}
		update := line.Params.Update
		var role model.Role
		switch update.Kind {
		case "user_message_chunk":
			role = model.RoleUser
		case "agent_message_chunk":
			role = model.RoleAssistant
		case "tool_call", "turn_completed", "agent_thought_chunk":
			open = false
			return nil
		case "rewind_marker":
			if target := update.Target; target != nil {
				if cut := slices.IndexFunc(entries, func(e entry) bool { return e.prompt >= *target }); cut >= 0 {
					entries = entries[:cut]
				}
				current, next, open = *target-1, *target, false
			}
			return nil
		default:
			return nil
		}
		var content struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(update.Content, &content) != nil || content.Type != "text" {
			return nil
		}
		index := update.Meta.PromptIndex
		if role == model.RoleUser && (update.Meta.Synthetic || update.Meta.Hidden) {
			if index != nil {
				current, next = *index, *index+1
			}
			open = false
			return nil
		}
		if content.Text == "" {
			open = false
			return nil
		}
		same := open && entries[len(entries)-1].Role == role && (role != model.RoleUser || index == nil || *index == current)
		open = true
		if same {
			last := &entries[len(entries)-1]
			if role == model.RoleUser {
				last.Content += "\n"
			}
			last.Content += content.Text
			return nil
		}
		if role == model.RoleUser {
			current = next
			if index != nil {
				current = *index
			}
			next = current + 1
		}
		var at time.Time
		if ms := line.Params.Meta.AtMs; ms > 0 {
			at = time.UnixMilli(ms)
		} else if line.Timestamp > 0 {
			at = time.Unix(line.Timestamp, 0)
		}
		entries = append(entries, entry{Message: model.Message{Role: role, Content: content.Text, Timestamp: at}, prompt: current})
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []model.Message
	for _, e := range entries {
		if strings.TrimSpace(e.Content) != "" {
			out = append(out, e.Message)
		}
	}
	return out, nil
}
