package grok

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

const agentTimeout = 2 * time.Minute

// Write imports a conversation through Grok's own ACP extension, which puts it
// in whichever CLI store that Grok uses, then reads it back from there.
func (p *Provider) Write(ctx context.Context, conv *model.Conversation, opts provider.WriteOpts) (*provider.WriteResult, error) {
	var messages []model.Message
	for _, m := range conv.Messages {
		if (m.Role == model.RoleUser || m.Role == model.RoleAssistant) && strings.TrimSpace(m.PlainText()) != "" {
			m.Content, m.Blocks = m.PlainText(), nil
			messages = append(messages, m)
		}
	}
	if len(messages) == 0 {
		return nil, provider.ErrEmptySession
	}
	project := opts.ProjectPath
	if project == "" {
		project = conv.ProjectPath
	}
	project, err := filepath.Abs(project)
	if err != nil {
		return nil, err
	}
	id, err := p.unusedID()
	if err != nil {
		return nil, err
	}
	result := &provider.WriteResult{SessionID: id, ProjectPath: project}
	if opts.DryRun {
		return result, nil
	}

	runCtx, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()
	// Only what this call is known to have created is removed again.
	rollback := func(err error) (*provider.WriteResult, error) {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), agentTimeout)
		defer stop()
		return nil, errors.Join(err, p.removeSession(cleanup, id))
	}
	var imported struct {
		Imported *bool `json:"imported"`
	}
	var state struct {
		Summary struct {
			Info struct {
				ID string `json:"id"`
			} `json:"info"`
		} `json:"summary"`
	}
	closeErr, err := p.withAgent(runCtx, func(a agent) error {
		if err := a.Call(runCtx, "_x.ai/session/import", importParams(id, project, conv, messages), &imported); err != nil {
			return err
		}
		if imported.Imported == nil || !*imported.Imported {
			return nil
		}
		return a.Call(runCtx, "_x.ai/session/state", map[string]any{"sessionId": id, "cwd": project}, &state)
	})
	// imported:false means the session was there before this call.
	if imported.Imported != nil && !*imported.Imported {
		return nil, errors.Join(fmt.Errorf("grok: import refused session %s (imported:false)", id), err)
	}
	if imported.Imported == nil {
		err = fmt.Errorf("grok: import: %w", cmp.Or(err, closeErr, errors.New("no result")))
		// No answer: the session is ours to remove only if it is plainly what
		// an import leaves.
		dir, findErr := p.landed(id)
		if findErr != nil {
			return nil, errors.Join(err, findErr)
		}
		if dir == "" {
			return nil, err
		}
		if p.leftByImport(dir) {
			return rollback(err)
		}
		return nil, fmt.Errorf("%w; the outcome is unknown and %s may have been left behind", err, dir)
	}
	if err != nil {
		return rollback(fmt.Errorf("grok: import: %w", err))
	}
	if state.Summary.Info.ID != id {
		return rollback(fmt.Errorf("grok: imported session %s is not readable back", id))
	}
	dir, err := p.landed(id)
	if err != nil {
		return rollback(err)
	}
	if dir == "" {
		// Grok says it made the session, so it is asked to remove it.
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), agentTimeout)
		defer stop()
		return nil, errors.Join(fmt.Errorf("grok: imported session %s is in none of the stores under %s and may have been left behind", id, p.root), p.deleteCLISession(cleanup, id, ""))
	}
	result.StoragePath = p.storagePath(dir)
	var stored storedSession
	if p.isClassic(dir) {
		stored.messages, err = readUpdates(result.StoragePath)
	} else {
		stored, err = readStore(runCtx, result.StoragePath, "", readOpts{dropPlaceholder: messages[0].Role == model.RoleAssistant})
	}
	if err != nil {
		return rollback(errors.Join(fmt.Errorf("grok: read back %s: %w", id, err), closeErr))
	}
	if len(stored.messages) != len(messages) {
		return rollback(fmt.Errorf("grok: read back %d of %d messages", len(stored.messages), len(messages)))
	}
	for i, m := range stored.messages {
		if m.Role != messages[i].Role || m.Content != messages[i].Content {
			return rollback(fmt.Errorf("grok: message %d changed on import", i+1))
		}
	}
	if found, err := p.sessionDir(provider.SessionRef{ID: id, StoragePath: result.StoragePath}); err != nil || found != dir {
		return nil, fmt.Errorf("grok: %s is no longer a session directory in the store; it was left as it is", dir)
	}
	// The classic store keeps each message's time itself; only the marker needs
	// a place beside it.
	recorded := messages
	if p.isClassic(dir) {
		recorded = nil
	}
	if err := writeSidecar(dir, model.NewMigrationMeta(conv), recorded, stored.ids); err != nil {
		return rollback(errors.Join(err, closeErr))
	}
	return result, nil
}

// unusedID picks an ID neither CLI store has had.
func (p *Provider) unusedID() (string, error) {
	for range 3 {
		id := p.newID()
		dir, err := p.landed(id)
		if err != nil {
			return "", err
		}
		if dir == "" && !tombstoned(p.sessionsRoot(), id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("grok: could not find an unused session ID in %s", p.root)
}

// landed is where a CLI store holds id, or empty.
func (p *Provider) landed(id string) (string, error) {
	dir := filepath.Join(p.sessionsRoot(), id)
	_, err := os.Lstat(dir)
	if err == nil {
		return dir, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	classic, err := p.classicDirs(id)
	if err != nil || len(classic) == 0 {
		return "", err
	}
	return classic[0], nil
}

// leftByImport reports a directory that is plainly what an import of this ID
// leaves, and nothing more.
func (p *Provider) leftByImport(dir string) bool {
	id := filepath.Base(dir)
	if !p.isClassic(dir) {
		meta, err := readMeta(dir)
		return err == nil && meta.SessionID == id && meta.Origin == importOrigin
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if name := entry.Name(); name != summaryName && name != updatesName {
			return false
		}
	}
	_, err = readClassicSummary(dir)
	return err == nil
}

func importParams(id, project string, conv *model.Conversation, messages []model.Message) map[string]any {
	created := conv.CreatedAt
	if created.IsZero() {
		created = messages[0].Timestamp
	}
	if created.IsZero() {
		created = time.Now()
	}
	updated := conv.UpdatedAt
	if updated.Before(created) {
		updated = created
	}
	title := strings.Join(strings.Fields(conv.Title), " ")
	summary := map[string]any{
		"info":             map[string]any{"id": id, "cwd": project},
		"session_summary":  title,
		"created_at":       created.UTC().Format(time.RFC3339Nano),
		"updated_at":       updated.UTC().Format(time.RFC3339Nano),
		"num_messages":     0,
		"current_model_id": "default",
	}
	if title != "" {
		summary["title_is_manual"] = true
		summary["generated_title"] = title
	} else {
		summary["session_summary"] = util.FirstUserSnippet(messages[0].Content, 80)
	}
	var updates []any
	chunk := func(role model.Role, text string, at time.Time) {
		kind := "user_message_chunk"
		if role == model.RoleAssistant {
			kind = "agent_message_chunk"
		}
		if at.IsZero() {
			at = created
		}
		updates = append(updates, map[string]any{
			"timestamp": at.Unix(), "method": "session/update",
			"params": map[string]any{"sessionId": id, "update": map[string]any{
				"sessionUpdate": kind, "content": map[string]any{"type": "text", "text": text},
			}, "_meta": map[string]any{"agentTimestampMs": at.UnixMilli()}},
		})
	}
	for i, m := range messages {
		// Grok joins consecutive chunks of one role; an empty chunk of the
		// other keeps two messages apart without adding one.
		if i > 0 && messages[i-1].Role == m.Role {
			other := model.RoleAssistant
			if m.Role == model.RoleAssistant {
				other = model.RoleUser
			}
			chunk(other, "", m.Timestamp)
		}
		chunk(m.Role, m.Content, m.Timestamp)
	}
	return map[string]any{"sessionId": id, "cwd": project, "state": map[string]any{"summary": summary}, "updates": updates}
}

// CleanupWrite deletes exactly the session Write returned.
func (p *Provider) CleanupWrite(ctx context.Context, r provider.WriteResult) error {
	if !sessionIDPattern.MatchString(r.SessionID) {
		return fmt.Errorf("grok: refusing cleanup of invalid session id %q", r.SessionID)
	}
	foreign := fmt.Errorf("grok: refusing cleanup of %q, which is not session %s in a CLI store", r.StoragePath, r.SessionID)
	if r.StoragePath == "" {
		if dir, err := p.landed(r.SessionID); err != nil || dir != "" {
			return errors.Join(foreign, err)
		}
		return nil
	}
	dir := filepath.Dir(r.StoragePath)
	inStore := p.isClassic(dir) || sameDir(filepath.Dir(dir), p.sessionsRoot())
	if !inStore || filepath.Base(dir) != r.SessionID || !p.pointsAt(r.StoragePath, dir) {
		return foreign
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	if info, err := os.Lstat(filepath.Join(dir, sidecarName)); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("grok: refusing cleanup of %s: another did not write it", r.SessionID)
	}
	return p.remove(ctx, r.SessionID, dir)
}

// removeSession deletes a session an import of ours created, wherever it is.
func (p *Provider) removeSession(ctx context.Context, id string) error {
	dir, err := p.landed(id)
	if err != nil || dir == "" {
		return err
	}
	return p.remove(ctx, id, dir)
}

func (p *Provider) remove(ctx context.Context, id, dir string) error {
	if _, err := p.cliSession(provider.SessionRef{ID: id, StoragePath: p.storagePath(dir)}); err != nil {
		return err
	}
	if err := p.refuseOpenSession(id); err != nil {
		return err
	}
	return p.deleteCLISession(ctx, id, dir)
}

// RenameSession uses Grok's own rename, which also marks the title as chosen by
// a person so that automatic titling leaves it alone.
func (p *Provider) RenameSession(ctx context.Context, ref provider.SessionRef, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("grok: title must not be empty")
	}
	dir, err := p.cliSession(ref)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()
	var response struct {
		Success bool `json:"success"`
	}
	closeErr, err := p.withAgent(ctx, func(a agent) error {
		return a.Call(ctx, "_x.ai/session/rename", map[string]any{"sessionId": ref.ID, "title": title}, &response)
	})
	if err != nil {
		return fmt.Errorf("grok: rename: %w", err)
	}
	if !response.Success {
		return fmt.Errorf("grok: rename of %s was not accepted", ref.ID)
	}
	var stored string
	if p.isClassic(dir) {
		var summary classicSummary
		summary, err = readClassicSummary(dir)
		stored = summary.GeneratedTitle
	} else {
		var meta sessionMeta
		meta, err = readMeta(dir)
		stored = meta.Title
	}
	if err != nil {
		return errors.Join(err, closeErr)
	}
	if stored != title {
		return errors.Join(fmt.Errorf("grok: rename reported success but the title is %q", stored), closeErr)
	}
	return nil
}
