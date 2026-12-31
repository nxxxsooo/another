package index_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/index"
	_ "modernc.org/sqlite"
)

func TestOpeningIndexUnifiesFormerOpenCodeRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	store, err := index.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO sessions
 (id,provider,project_path,title,created_at,updated_at,message_count,storage_path,source_mtime,kind,parent_id,source_size)
 VALUES ('old','opencode2','','old',1,1,1,'/tmp/opencode2.db#old',1,'root','',1)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = index.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	rows, err := store.List(index.ListOpts{Provider: "opencode", IncludeSubagents: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Provider != "opencode" || rows[0].ID != "old" {
		t.Fatalf("rows = %+v", rows)
	}
}

// Content indexed before another could read session_part holds no assistant
// text, and its session never changes again, so opening the index queues it once.
func TestOpeningIndexRequeuesOpenCodeContentOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	content := func(statement string) int {
		t.Helper()
		store, err := index.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM content_index WHERE provider = 'opencode'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		return count
	}
	content(`INSERT INTO content_index (provider,session_id,source_mtime,status,indexed_at) VALUES ('opencode','old',1,'ready',1);
DELETE FROM meta WHERE key = 'opencode_parts_schema_v1'`)
	if got := content(`INSERT INTO content_index (provider,session_id,source_mtime,status,indexed_at) VALUES ('opencode','new',1,'ready',1)`); got != 0 {
		t.Fatalf("content rows after upgrade = %d, want 0", got)
	}
	if got := content(`SELECT 1`); got != 1 {
		t.Fatalf("content rows on the next open = %d, want 1", got)
	}
}
