package index

import (
	"context"
	"encoding/binary"
	"hash/fnv"
	"os"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/registry"
)

// A build that predates the delegation marker indexes a delegated run as an
// ordinary session. The transcript never changes afterwards, so upgrading has
// to be enough for the run to be read again.
func TestDelegatedRunIndexedByAnOlderBuildIsReclassified(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGY_HOME", home)
	logs := filepath.Join(home, "brain", "run", ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(logs, "transcript_full.jsonl")
	line := `{"type":"USER_INPUT","created_at":"2026-12-22T05:15:28Z","content":"<USER_REQUEST>\n/plan [another:delegated]\nSurvey.\n</USER_REQUEST>"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	reg, ctx := registry.New(), context.Background()
	if _, err := Rebuild(ctx, reg, store, "agy"); err != nil {
		t.Fatal(err)
	}
	rows, err := store.List(ListOpts{Provider: "agy", IncludeSubagents: true})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v err=%v", rows, err)
	}

	// The row v0.36.0 wrote: its fingerprint covered mtime, size and the
	// (empty) annotation, and it read the run as a root session.
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	h := fnv.New64a()
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(st.ModTime().UnixNano()))
	_, _ = h.Write(buf[:])
	binary.LittleEndian.PutUint64(buf[:], uint64(st.Size()))
	_, _ = h.Write(buf[:])
	_, _ = h.Write([]byte{0})
	old := rows[0]
	old.Kind, old.Title = model.SessionKindRoot, "/plan [another:delegated] Survey."
	old.SourceMtime, old.SourceSize = int64(h.Sum64()&uint64(^uint64(0)>>1)), st.Size()
	if err := store.Upsert(old); err != nil {
		t.Fatal(err)
	}

	if _, err := UpdateIncremental(ctx, reg, store, "agy"); err != nil {
		t.Fatal(err)
	}
	rows, err = store.List(ListOpts{Provider: "agy", IncludeSubagents: true})
	if err != nil || len(rows) != 1 || rows[0].Kind != model.SessionKindSubagent || rows[0].Title != "Survey." {
		t.Fatalf("after upgrade = %+v err=%v, want the run reread as delegated", rows, err)
	}
}
