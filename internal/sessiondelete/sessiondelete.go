// Package sessiondelete is the one path by which another removes a session, so
// the TUI and `another delete` share the same guards and the same history.
package sessiondelete

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/journal"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
)

var (
	ErrUnsupported = errors.New("does not support deletion")
	ErrRunning     = errors.New("refusing to delete")
)

// Check refuses a delete that must not be attempted: the agent has no native
// delete, or the session is the one this process runs in, or a parent of it.
// The parent counts because some agents, OpenCode among them, delete a
// session's children with it. Last, the provider looks at its own store for
// anything else that would stop it. Nothing is changed.
func Check(ctx context.Context, idx *index.Store, p provider.Provider, sm model.Summary) error {
	if _, ok := p.(provider.SessionDeleter); !ok {
		return fmt.Errorf("%s %w", p.DisplayName(), ErrUnsupported)
	}
	if !provider.Capabilities(p, ref(sm)).Delete {
		return fmt.Errorf("this %s session %w with the installed command", p.DisplayName(), ErrUnsupported)
	}
	if provider.IsCurrentSession(sm) {
		return fmt.Errorf("%w %s: it is the session this process is running in", ErrRunning, sm.ID)
	}
	if idx != nil {
		if err := checkIndexedChildren(idx, sm); err != nil {
			return err
		}
	}
	if preflighter, ok := p.(provider.DeletePreflighter); ok {
		return preflighter.PreflightDelete(ctx, ref(sm))
	}
	return nil
}

func checkIndexedChildren(idx *index.Store, sm model.Summary) error {
	all, err := idx.List(index.ListOpts{Provider: sm.Provider, IncludeSubagents: true})
	if err != nil {
		return err
	}
	parents := make(map[string]string, len(all))
	for _, s := range all {
		parents[s.ID] = s.ParentID
	}
	for _, s := range all {
		if !provider.IsCurrentSession(s) {
			continue
		}
		seen := map[string]bool{}
		for id := s.ParentID; id != "" && !seen[id]; id = parents[id] {
			if id == sm.ID {
				return fmt.Errorf("%w %s: the session this process is running in is its child", ErrRunning, sm.ID)
			}
			seen[id] = true
		}
	}
	return nil
}

// Result describes a delete attempt. EntryID names its history entry, which is
// only written once the delete has landed. Restore is set when a reversible
// delete was asked for and the agent supports one.
type Result struct {
	EntryID string
	Restore provider.SessionRestore
	// Warning is set when the session was deleted and history has no entry
	// for it.
	Warning string
}

// Delete checks, snapshots, deletes and records one session. A snapshot the
// provider supports but cannot produce aborts the delete: silently removing a
// session non-recoverably would defeat the reason the capture exists. History
// is best-effort otherwise, st may be nil, and Result.Warning says when the
// delete went unrecorded.
func Delete(ctx context.Context, st *journal.Store, idx *index.Store, p provider.Provider, sm model.Summary, reversible bool) (Result, error) {
	var res Result
	if err := Check(ctx, idx, p, sm); err != nil {
		return res, err
	}
	now := time.Now()
	entry := journal.Entry{
		ID: journal.NewID(now), At: now, Action: journal.ActionDelete,
		Provider: sm.Provider, Session: sm.ID, Title: sm.Title,
		Project: sm.ProjectPath, Storage: sm.StoragePath,
	}
	res.EntryID = entry.ID
	if snapshotter, ok := p.(provider.SessionSnapshotter); ok && st != nil {
		snap, err := snapshotter.SnapshotSession(ctx, ref(sm))
		if err != nil {
			return res, err
		}
		data, err := snap.Encode()
		if err != nil {
			return res, err
		}
		if err := st.SaveSnapshot(entry.ID, data); err != nil {
			return res, err
		}
		entry.Revertible = true
	}
	var err error
	if r, ok := p.(provider.ReversibleSessionDeleter); ok && reversible {
		res.Restore, err = r.DeleteSessionReversibly(ctx, ref(sm))
	} else {
		err = p.(provider.SessionDeleter).DeleteSession(ctx, ref(sm))
	}
	switch {
	case err != nil:
		if st != nil && entry.Revertible {
			st.DropSnapshot(entry.ID)
		}
	case st == nil:
		res.Warning = "deleted, but history was not recorded"
	default:
		if recordErr := st.Record(entry); recordErr != nil {
			res.Warning = fmt.Sprintf("deleted, but history was not recorded: %s", recordErr)
		}
	}
	return res, err
}

func ref(sm model.Summary) provider.SessionRef {
	return provider.SessionRef{
		ID: sm.ID, Provider: sm.Provider, StoragePath: sm.StoragePath, ProjectPath: sm.ProjectPath,
	}
}
