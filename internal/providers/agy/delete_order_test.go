package agy_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/agy"
)

func breakSummaries(t *testing.T, root, statement string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteLeavesTheConversationWhenTheSummaryRowCannotGo(t *testing.T) {
	requireLifecycleLock(t)
	for name, statement := range map[string]string{
		"incompatible schema": `ALTER TABLE conversation_summaries DROP COLUMN agent_name`,
		"refused delete":      `CREATE TRIGGER keep BEFORE DELETE ON conversation_summaries BEGIN SELECT RAISE(ABORT, 'keep'); END`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("AGY_HOME", root)
			const id = "00000000-0000-4000-8000-0000000000b1"
			path := writeFullConversation(t, root, id, "name")
			breakSummaries(t, root, statement)
			if err := agy.New().DeleteSession(context.Background(), provider.SessionRef{ID: id, StoragePath: path}); err == nil {
				t.Fatal("delete reported success")
			}
			for _, kept := range []string{path, filepath.Join(root, "conversations", id+".db"), filepath.Join(root, "annotations", id+".pbtxt")} {
				if _, err := os.Stat(kept); err != nil {
					t.Errorf("%s: %v", kept, err)
				}
			}
		})
	}
}

func TestPreflightDeleteSeesWhatDeleteWouldRefuse(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AGY_HOME", root)
	const id = "00000000-0000-4000-8000-0000000000b1"
	path := writeFullConversation(t, root, id, "name")
	ref := provider.SessionRef{ID: id, StoragePath: path}
	if err := os.Remove(filepath.Join(root, "presence", id+".lock")); err != nil {
		t.Fatal(err)
	}
	err := agy.New().PreflightDelete(context.Background(), ref)
	// Where there is no presence lock every delete is refused.
	if errors.Is(err, provider.ErrRefused) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "presence", id+".lock")); !os.IsNotExist(err) {
		t.Fatalf("preflight wrote a presence file: %v", err)
	}
	breakSummaries(t, root, `ALTER TABLE conversation_summaries DROP COLUMN agent_name`)
	if err := agy.New().PreflightDelete(context.Background(), ref); err == nil {
		t.Fatal("preflight passed a schema delete refuses")
	}
}

func TestDeleteLeavesTheConversationWhenAFileCannotGo(t *testing.T) {
	requireLifecycleLock(t)
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	t.Setenv("AGY_HOME", root)
	const id = "00000000-0000-4000-8000-0000000000b1"
	path := writeFullConversation(t, root, id, "name")
	locked := filepath.Dir(path)
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	if err := agy.New().DeleteSession(context.Background(), provider.SessionRef{ID: id, StoragePath: path}); err == nil {
		t.Fatal("delete reported success")
	}
	for _, kept := range []string{path, filepath.Join(root, "conversations", id+".db"), filepath.Join(root, "annotations", id+".pbtxt")} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s: %v", kept, err)
		}
	}
	if summaryRows(t, root, id) != 1 {
		t.Error("the summary row is gone")
	}
}

func TestDeleteIgnoresAnOldSchemaWithNoRowForTheConversation(t *testing.T) {
	requireLifecycleLock(t)
	root := t.TempDir()
	t.Setenv("AGY_HOME", root)
	const id = "00000000-0000-4000-8000-0000000000b1"
	path := writeFullConversation(t, root, id, "name")
	breakSummaries(t, root, `DELETE FROM conversation_summaries`)
	breakSummaries(t, root, `ALTER TABLE conversation_summaries DROP COLUMN agent_name`)
	ref := provider.SessionRef{ID: id, StoragePath: path}
	if err := agy.New().PreflightDelete(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	if err := agy.New().DeleteSession(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("transcript remains: %v", err)
	}
}

func summaryRows(t *testing.T, root, id string) (count int) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.QueryRow(`SELECT COUNT(*) FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestDeleteTakesOnlyTheConversationThatWasIndexed(t *testing.T) {
	requireLifecycleLock(t)
	indexed, current := t.TempDir(), t.TempDir()
	const id = "00000000-0000-4000-8000-0000000000b1"
	old := writeFullConversation(t, indexed, id, "old")
	kept := writeFullConversation(t, current, id, "kept")
	t.Setenv("AGY_HOME", current)
	ref := provider.SessionRef{ID: id, StoragePath: old}
	check := func(state string) {
		t.Helper()
		p := agy.New()
		for name, err := range map[string]error{"preflight": p.PreflightDelete(context.Background(), ref), "delete": p.DeleteSession(context.Background(), ref)} {
			if !errors.Is(err, provider.ErrNotFound) {
				t.Errorf("%s, indexed file %s: %v, want not found", name, state, err)
			}
		}
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("the other copy was touched: %v", err)
		}
	}
	check("elsewhere")
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	check("gone")
}
