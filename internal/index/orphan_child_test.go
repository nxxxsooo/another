package index

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/opencodeunified"
)

// A child is hidden from the session list because its parent leads back to it.
// When the parent is gone that reasoning fails, and hiding the child only makes
// it unreachable. A child that names no parent — Codex's guardian threads — is
// not a lost child and stays hidden.
func TestOrphanedChildIsListedAndReturnsToChildWhenParentAppears(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	now := time.Now()
	base := model.Summary{
		Provider: "codex", ProjectPath: "/demo", UpdatedAt: now, MessageCount: 3,
		SourceMtime: 1, SourceSize: 10,
	}
	orphan := base
	orphan.ID = "orphan"
	orphan.Title = "api_definitions · Wegener the 9th"
	orphan.StoragePath = "/codex/orphan.jsonl"
	orphan.Kind = model.SessionKindSubagent
	orphan.ParentID = "vanished-parent"

	guardian := base
	guardian.ID = "guardian"
	guardian.Title = "guardian assessment"
	guardian.StoragePath = "/codex/guardian.jsonl"
	guardian.Kind = model.SessionKindSubagent

	if err := store.reconcileProvider("codex", []model.Summary{orphan, guardian}, map[string]struct{}{
		orphan.StoragePath: {}, guardian.StoragePath: {},
	}); err != nil {
		t.Fatal(err)
	}
	listed, err := store.List(ListOpts{Provider: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != "orphan" {
		t.Fatalf("default list = %+v, want only the parentless child whose parent is named", listed)
	}
	if listed[0].ParentID != "vanished-parent" {
		t.Fatalf("promotion erased provenance: parent = %q", listed[0].ParentID)
	}

	// The parent turning up restores the hierarchy without another rebuild.
	parent := base
	parent.ID = "vanished-parent"
	parent.Title = "the parent thread"
	parent.StoragePath = "/codex/parent.jsonl"
	if err := store.reconcileProvider("codex", []model.Summary{parent}, map[string]struct{}{
		orphan.StoragePath: {}, guardian.StoragePath: {}, parent.StoragePath: {},
	}); err != nil {
		t.Fatal(err)
	}
	listed, err = store.List(ListOpts{Provider: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != "vanished-parent" {
		t.Fatalf("default list = %+v, want the child hidden again under its parent", listed)
	}
	all, err := store.List(ListOpts{Provider: "codex", IncludeSubagents: true})
	if err != nil || len(all) != 3 {
		t.Fatalf("full list = %d rows err=%v", len(all), err)
	}
}

// A delegated run names its parent in another agent as "provider:id". That
// parent keeps it hidden just like a same-provider parent does, and losing it
// lists the run again.
func TestDelegatedChildFollowsParentInAnotherProvider(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	now := time.Now()
	lead := model.Summary{
		ID: "ses_lead", Provider: "opencode", ProjectPath: "/demo", Title: "lead", UpdatedAt: now,
		MessageCount: 3, StoragePath: "/opencode/ses_lead", SourceMtime: 1, SourceSize: 1,
	}
	run := model.Summary{
		ID: "run", Provider: "agy", ProjectPath: "/demo", Title: "survey", UpdatedAt: now,
		MessageCount: 2, StoragePath: "/agy/run.jsonl", SourceMtime: 1, SourceSize: 1,
		Kind: model.SessionKindSubagent, ParentID: "opencode:ses_lead",
	}
	reconcile := func(providerID string, rows ...model.Summary) {
		t.Helper()
		seen := map[string]struct{}{}
		for _, row := range rows {
			seen[row.StoragePath] = struct{}{}
		}
		if err := store.reconcileProvider(providerID, rows, seen); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() []model.Summary {
		t.Helper()
		rows, err := store.List(ListOpts{Provider: "agy"})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	reconcile("opencode", lead)
	reconcile("agy", run)
	if rows := listed(); len(rows) != 0 {
		t.Fatalf("delegated run listed beside its parent: %+v", rows)
	}

	reconcile("opencode")
	reconcile("agy", run)
	rows := listed()
	if len(rows) != 1 || rows[0].ParentID != "opencode:ses_lead" {
		t.Fatalf("run without its parent = %+v, want it listed with provenance kept", rows)
	}
}

func TestOpenCodeArchivedParentsKeepChildrenHiddenUntilDeleted(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "opencode.db")
	t.Setenv("OPENCODE_DB_PATH", path)
	t.Setenv("OPENCODE2_DB_PATH", filepath.Join(dir, "unused.db"))
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`
CREATE TABLE session (id TEXT PRIMARY KEY, directory TEXT, title TEXT, time_created INTEGER, time_updated INTEGER, parent_id TEXT, time_archived INTEGER);
CREATE TABLE session_v2 AS SELECT * FROM session;
INSERT INTO session VALUES ('v1-parent', ?, 'archived parent', 1000, 2000, NULL, 3000),
  ('v1-child', ?, 'child', 1000, 2000, 'v1-parent', NULL);
INSERT INTO session_v2 VALUES ('v2-parent', ?, 'archived parent', 1000, 2000, NULL, 3000),
  ('v2-child', ?, 'child', 1000, 2000, 'v2-parent', NULL);`, dir, dir, dir, dir); err != nil {
		t.Fatal(err)
	}
	store, err := Open(filepath.Join(dir, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	p := opencodeunified.New()
	scan := func() {
		t.Helper()
		rows, err := p.Discover(context.Background(), provider.DiscoverOpts{})
		if err != nil {
			t.Fatal(err)
		}
		seen := make(map[string]struct{}, len(rows))
		for _, row := range rows {
			seen[row.StoragePath] = struct{}{}
		}
		if err := store.reconcileProvider(p.ID(), rows, seen); err != nil {
			t.Fatal(err)
		}
	}
	assertChildren := func(include bool, count int, kind string) {
		t.Helper()
		rows, err := store.List(ListOpts{Provider: p.ID(), IncludeSubagents: include})
		if err != nil || len(rows) != count {
			t.Fatalf("list (include=%t) = %+v, err=%v; want %d rows", include, rows, err, count)
		}
		for _, row := range rows {
			if row.Title != "child" || row.Kind != kind || row.ParentID == "" {
				t.Fatalf("unexpected child: %+v", row)
			}
		}
	}
	scan()
	assertChildren(false, 0, "")
	assertChildren(true, 2, model.SessionKindSubagent)
	if _, err := db.Exec(`DELETE FROM session WHERE id='v1-parent'; DELETE FROM session_v2 WHERE id='v2-parent'`); err != nil {
		t.Fatal(err)
	}
	scan()
	assertChildren(false, 2, model.SessionKindRoot)
}
