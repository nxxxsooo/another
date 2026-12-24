package hermes_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/hermes"
	_ "modernc.org/sqlite"
)

func TestDeleteStaysWithTheDatabaseThatWasIndexed(t *testing.T) {
	indexed, current := t.TempDir(), t.TempDir()
	open := func(root string) *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", filepath.Join(root, "state.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if _, err := db.Exec(`CREATE TABLE sessions (id TEXT); CREATE TABLE messages (session_id TEXT); INSERT INTO sessions VALUES ('same')`); err != nil {
			t.Fatal(err)
		}
		return db
	}
	open(indexed)
	db := open(current)
	t.Setenv("HERMES_HOME", current)
	err := hermes.New().DeleteSession(context.Background(), provider.SessionRef{ID: "same", StoragePath: filepath.Join(indexed, "state.db") + "#same"})
	if !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("delete = %v, want not found", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("the other copy was touched: count=%d, %v", count, err)
	}
}
