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
// session's children with it.
func Check(idx *index.Store, p provider.Provider, sm model.Summary) error {
	if _, ok := p.(provider.SessionDeleter); !ok {
		return fmt.Errorf("%s %w", p.DisplayName(), ErrUnsupported)
	}
	if !provider.Capabilities(p, ref(sm)).Delete {
		return fmt.Errorf("this %s session %w with the installed command", p.DisplayName(), ErrUnsupported)
	}
	if provider.IsCurrentSession(sm) {
		return fmt.Errorf("%w %s: it is the session this process is running in", ErrRunning, sm.ID)
	}
	if idx == nil {
		return nil
	}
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
}

// Delete checks, snapshots, deletes and records one session. A snapshot the
// provider supports but cannot produce aborts the delete: silently removing a
// session non-recoverably would defeat the reason the capture exists. History
// is best-effort otherwise, and st may be nil.
func Delete(ctx context.Context, st *journal.Store, idx *index.Store, p provider.Provider, sm model.Summary, reversible bool) (Result, error) {
	var res Result
	if err := Check(idx, p, sm); err != nil {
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
	if st != nil {
		if err != nil {
			if entry.Revertible {
				st.DropSnapshot(entry.ID)
			}
		} else {
			_ = st.Record(entry)
		}
	}
	return res, err
}

func ref(sm model.Summary) provider.SessionRef {
	return provider.SessionRef{
		ID: sm.ID, Provider: sm.Provider, StoragePath: sm.StoragePath, ProjectPath: sm.ProjectPath,
	}
}
