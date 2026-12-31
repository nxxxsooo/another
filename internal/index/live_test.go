package index

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/providers/opencodeunified"
	"github.com/nxxxsooo/another/internal/registry"
)

func openCodeFixture(t *testing.T) (*sql.DB, *registry.Registry, *Store) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "opencode.db")
	t.Setenv("OPENCODE_DB_PATH", path)
	t.Setenv("OPENCODE2_DB_PATH", filepath.Join(dir, "unused.db"))
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`
CREATE TABLE session_v2 (id TEXT PRIMARY KEY, directory TEXT, title TEXT, parent_id TEXT, metadata TEXT, time_created INTEGER, time_updated INTEGER);
CREATE TABLE session_message (id TEXT, session_id TEXT, seq INTEGER, type TEXT, time_created INTEGER, time_updated INTEGER, data TEXT);
INSERT INTO session_v2 VALUES ('ses_a', ?, 'Alpha', NULL, NULL, 1000, 2000), ('ses_b', ?, 'Beta', NULL, NULL, 1000, 2000);
INSERT INTO session_message VALUES ('m_a', 'ses_a', 0, 'user', 1000, 1000, '{"text":"walrus"}'), ('m_b', 'ses_b', 0, 'user', 1000, 1000, '{"text":"penguin"}');`, dir, dir); err != nil {
		t.Fatal(err)
	}
	store, err := Open(filepath.Join(dir, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return db, registry.NewWith(opencodeunified.New()), store
}

// OpenCode keeps every session in one database. A change to one must reach the
// index without making the others look edited and lose their indexed text.
func TestOpenCodeChangeTouchesOnlyItsOwnSession(t *testing.T) {
	ctx := context.Background()
	db, reg, store := openCodeFixture(t)
	if err := RefreshLocal(ctx, reg, store, ""); err != nil {
		t.Fatal(err)
	}
	if n, failed, err := store.IndexPendingContent(ctx, reg, 0, false); err != nil || n != 2 || failed != 0 {
		t.Fatalf("content indexed=%d failed=%d err=%v", n, failed, err)
	}
	for _, change := range []string{
		`UPDATE session_v2 SET title = 'Renamed' WHERE id = 'ses_a'`,
		`UPDATE session_message SET time_updated = 1500, data = '{"text":"walrus tusk"}' WHERE session_id = 'ses_a'`,
	} {
		if _, err := db.Exec(change); err != nil {
			t.Fatal(err)
		}
		if err := RefreshLocal(ctx, reg, store, ""); err != nil {
			t.Fatal(err)
		}
		if sm, err := store.Get("opencode", "ses_a"); err != nil || sm.Title != "Renamed" {
			t.Fatalf("session = %+v, err = %v", sm, err)
		}
		if hits, err := store.Search(SearchOpts{Query: "penguin"}); err != nil || len(hits) != 1 {
			t.Fatalf("after %q the untouched session lost its text: %+v, %v", change, hits, err)
		}
		if n, _, err := store.IndexPendingContent(ctx, reg, 0, false); err != nil || n != 1 {
			t.Fatalf("after %q reindexed %d sessions, want 1 (%v)", change, n, err)
		}
	}
	if hits, err := store.Search(SearchOpts{Query: "tusk"}); err != nil || len(hits) != 1 {
		t.Fatalf("edited text not searchable: %+v, %v", hits, err)
	}
}

// Every read reconciles first, and many run at once. One that finds nothing
// new must not need the write lock.
func TestUnchangedRefreshDoesNotWrite(t *testing.T) {
	ctx := context.Background()
	_, reg, store := openCodeFixture(t)
	if err := RefreshLocal(ctx, reg, store, ""); err != nil {
		t.Fatal(err)
	}
	var before, after int
	store.db.SetMaxOpenConns(1)
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := RefreshLocal(ctx, reg, store, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`SELECT total_changes()`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("an unchanged refresh changed %d rows", after-before)
	}
}

// A delegated run is filed under a parent another agent owns, so its place can
// change while its own agent reports nothing new.
func TestUnchangedChildFollowsItsParentInAnotherAgent(t *testing.T) {
	_, _, store := openCodeFixture(t)
	run := model.Summary{ID: "run", Provider: "agy", StoragePath: "/agy/run", Title: "run", Kind: model.SessionKindSubagent, ParentID: "opencode:lead"}
	lead := model.Summary{ID: "lead", Provider: "opencode", StoragePath: "/oc/lead", Title: "lead"}
	reconcile := func(providerID string, seen string, changed ...model.Summary) {
		t.Helper()
		paths := map[string]struct{}{}
		if seen != "" {
			paths[seen] = struct{}{}
		}
		if err := store.reconcileProvider(providerID, changed, paths); err != nil {
			t.Fatal(err)
		}
	}
	kind := func() string {
		t.Helper()
		sm, err := store.Get("agy", "run")
		if err != nil {
			t.Fatal(err)
		}
		return sm.Kind
	}
	reconcile("agy", run.StoragePath, run)
	if got := kind(); got != model.SessionKindRoot {
		t.Fatalf("run without a parent is %q", got)
	}
	reconcile("opencode", lead.StoragePath, lead)
	reconcile("agy", run.StoragePath)
	if got := kind(); got != model.SessionKindSubagent {
		t.Fatalf("run whose parent appeared is %q", got)
	}
	reconcile("opencode", "")
	reconcile("agy", run.StoragePath)
	if got := kind(); got != model.SessionKindRoot {
		t.Fatalf("run whose parent went away is %q", got)
	}
}
