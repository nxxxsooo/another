package opencode_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/opencode"
	_ "modernc.org/sqlite"
)

func TestDeleteRefusesTheRunningSessionsParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`CREATE TABLE session (id TEXT, parent_id TEXT); INSERT INTO session VALUES ('root', NULL), ('child', 'root')`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENCODE_SESSION_ID", "child")
	p := opencode.NewAt(path, filepath.Join(t.TempDir(), "absent"))
	if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "root"}); !errors.Is(err, provider.ErrRefused) {
		t.Fatalf("error = %v, want a refusal", err)
	}
}
