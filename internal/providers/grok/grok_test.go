package grok

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

type fixture struct {
	id, title, project string
	archived, desktop  bool
	turns              [][]string
	messages           []any
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path, []byte(data), 0o600))
}

func text(value string) map[string]any { return map[string]any{"type": "text", "text": value} }

func msg(role string, content any) map[string]any {
	return map[string]any{"role": role, "content": content}
}

func prompt(value string) string {
	return "<timestamp>Wednesday, Dec 23, 2026, 4:36 PM (UTC+8)</timestamp>\n<user_query>\n" + value + "\n</user_query>"
}

func conversation() []any {
	summary := msg("user", "<conversation_summary>\nEarlier work.\n")
	summary["providerOptions"] = map[string]any{"cursor": map[string]any{"isSummary": true}}
	return []any{
		msg("system", "You are Grok."),
		msg("user", "<user_info>\nOS Version: darwin\n</user_info>"),
		msg("user", []any{
			map[string]any{"type": "image", "image": map[string]any{}, "mimeType": "image/png"},
			text("<image_files>\n1. shot.png\n</image_files>"),
			text(prompt("first question <b>bold</b>")),
		}),
		summary,
		msg("assistant", []any{
			map[string]any{"type": "reasoning", "text": "thinking", "signature": "s"},
			text("first answer"),
			map[string]any{"type": "tool-call", "toolCallId": "1", "toolName": "Read", "args": map[string]any{}},
		}),
		msg("assistant", []any{map[string]any{"type": "tool-call", "toolCallId": "2", "toolName": "Read"}}),
		msg("tool", []any{map[string]any{"type": "tool-result", "toolCallId": "1", "result": "file"}}),
		msg("user", []any{text("<system_reminder>\nReopened.\n</system_reminder>"), text(prompt("second question"))}),
		msg("assistant", []any{text("second answer")}),
	}
}

// writeSession builds a session the way the daemon stores it: JSON message
// blobs, a protobuf root listing them, and meta.json beside the database.
// protoBytes encodes one length-delimited protobuf field.
func protoBytes(number int, value []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(number<<3|2))
	return append(binary.AppendUvarint(out, uint64(len(value))), value...)
}

func writeSession(t *testing.T, root string, f fixture) string {
	t.Helper()
	store := cliStoreDir
	if f.desktop {
		store = desktopStoreDir
	}
	dir := filepath.Join(root, store, "sessions", f.id)
	must(t, os.MkdirAll(dir, 0o700))
	db, err := sql.Open("sqlite", filepath.Join(dir, storeName))
	must(t, err)
	defer func() { must(t, db.Close()) }()
	_, err = db.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE ItemTable (key TEXT UNIQUE, value BLOB);
		CREATE TABLE cursorDiskKV (key TEXT UNIQUE, value BLOB);`)
	must(t, err)
	put := func(data []byte) []byte {
		sum := sha256.Sum256(data)
		_, err := db.Exec(`INSERT OR IGNORE INTO cursorDiskKV VALUES (?, ?)`, blobKeyPrefix+hex.EncodeToString(sum[:]), data)
		must(t, err)
		return sum[:]
	}
	var rootBlob []byte
	for _, message := range f.messages {
		data, err := json.Marshal(message)
		must(t, err)
		rootBlob = append(append(rootBlob, 1<<3|2, sha256.Size), put(data)...)
	}
	// Other root fields must be ignored, hashes included.
	rootBlob = append(append(rootBlob, 9<<3|2, sha256.Size), put([]byte(`{"role":"user","content":"not listed"}`))...)
	rootBlob = append(rootBlob, 5<<3, 1)
	empty := sha256.Sum256(nil)
	rootID := hex.EncodeToString(empty[:])
	meta := map[string]any{
		"schemaVersion": 1, "sessionId": f.id, "createdAtMs": 1798014951891,
		"isArchived": f.archived, "workspacePaths": []string{f.project},
	}
	if len(f.messages) > 0 {
		rootID = hex.EncodeToString(put(rootBlob))
		meta["updatedAtMs"] = 1798030518297
	}
	if f.title != "" {
		meta["title"] = f.title
	}
	meta["latestRootBlobIdHex"] = rootID
	var turnIDs [][]byte
	for i, turn := range f.turns {
		// The message id keeps identical prompts apart, as Grok's does.
		user := protoBytes(2, []byte(fmt.Sprintf("message-%d", i)))
		if turn[0] != "" {
			user = append(protoBytes(1, []byte(turn[0])), user...)
		}
		agentTurn := protoBytes(1, put(user))
		for _, step := range turn[1:] {
			kind, value, _ := strings.Cut(step, ":")
			number := map[string]int{"a": 1, "c": 2, "t": 3}[kind]
			agentTurn = append(agentTurn, protoBytes(2, put(protoBytes(number, protoBytes(1, []byte(value)))))...)
		}
		turnIDs = append(turnIDs, put(protoBytes(1, agentTurn)))
	}
	if len(turnIDs) > 0 && !f.desktop {
		for _, id := range turnIDs {
			rootBlob = append(rootBlob, protoBytes(8, id)...)
		}
		rootID = hex.EncodeToString(put(rootBlob))
	}
	layout := map[string]any{"manifestVersion": 1, "latestRootBlobIdHex": rootID}
	if f.desktop {
		// The "linear" layout: one row per message, bounded by listHeads. The
		// row past the bound is left over from an earlier list.
		layout["manifestVersion"] = 2
		layout["listHeads"] = map[string]any{"prompt": len(f.messages), "turns": len(turnIDs)}
		for i, id := range turnIDs {
			_, err = db.Exec(`INSERT INTO cursorDiskKV VALUES (?, ?)`, fmt.Sprintf("agentHost:turns:%012d", i), id)
			must(t, err)
		}
		for i, message := range append(f.messages, msg("user", "stale row")) {
			data, err := json.Marshal(message)
			must(t, err)
			_, err = db.Exec(`INSERT INTO cursorDiskKV VALUES (?, ?)`, fmt.Sprintf("agentHost:prompt:%012d", i), put(data))
			must(t, err)
		}
	}
	manifest, err := json.Marshal(layout)
	must(t, err)
	_, err = db.Exec(`INSERT INTO ItemTable VALUES ('agentHost:sessionManifest', ?)`, string(manifest))
	must(t, err)
	data, err := json.Marshal(meta)
	must(t, err)
	writeFile(t, filepath.Join(dir, "meta.json"), string(data))
	return dir
}

func contents(messages []model.Message) []string {
	var out []string
	for _, m := range messages {
		out = append(out, string(m.Role)+": "+m.Content)
	}
	return out
}

var wantConversation = []string{
	"user: first question <b>bold</b>",
	"assistant: first answer",
	"user: second question",
	"assistant: second answer",
}

func TestDiscover(t *testing.T) {
	root, project := t.TempDir(), util.NormalizeProjectPath(t.TempDir())
	writeSession(t, root, fixture{id: "titled", title: "Hook check", project: project, messages: conversation()})
	writeSession(t, root, fixture{id: "unnamed", project: project, messages: conversation()})
	writeSession(t, root, fixture{id: "empty", project: project})
	writeSession(t, root, fixture{id: "archived", project: project, archived: true, messages: conversation()})
	writeSession(t, root, fixture{id: "deleted", project: project, messages: conversation()})
	writeFile(t, filepath.Join(root, "agent-host", "deleted-sessions", "deleted"), "")

	p := NewAt(root)
	out, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	must(t, err)
	titles := map[string]string{}
	for _, sm := range out {
		titles[sm.ID] = sm.Title
		if sm.ProjectPath != project || sm.MessageCount != 4 || sm.Provider != ProviderID ||
			sm.CreatedAt.UnixMilli() != 1798014951891 || sm.UpdatedAt.UnixMilli() != 1798030518297 ||
			sm.SourceMtime == 0 || sm.SourceSize == 0 {
			t.Fatalf("summary = %+v", sm)
		}
	}
	want := map[string]string{"titled": "Hook check", "unnamed": "first question <b>bold</b>"}
	if !reflect.DeepEqual(titles, want) {
		t.Fatalf("titles = %v, want %v", titles, want)
	}

	for name, opts := range map[string]provider.DiscoverOpts{
		"limit":  {Limit: 1},
		"filter": {ProjectFilter: filepath.Join(project, "elsewhere")},
		"skip":   {SkipSource: func(string, int64, int64) bool { return true }},
		"mtime":  {SkipUnchanged: func(string, int64) bool { return true }},
	} {
		out, err := p.Discover(context.Background(), opts)
		must(t, err)
		if want := map[string]int{"limit": 1}[name]; len(out) != want {
			t.Fatalf("%s: got %d sessions, want %d", name, len(out), want)
		}
	}
}

func TestLoadAndPreview(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "s1", project: t.TempDir(), messages: conversation()})
	p := NewAt(root)
	conv, err := p.Load(context.Background(), provider.SessionRef{ID: "s1"})
	must(t, err)
	if got := contents(conv.Messages); !reflect.DeepEqual(got, wantConversation) {
		t.Fatalf("messages = %q", got)
	}
	preview, err := p.LoadPreview(context.Background(), provider.SessionRef{ID: "s1", StoragePath: conv.StoragePath}, 3)
	must(t, err)
	if got := contents(preview.Messages); !reflect.DeepEqual(got, wantConversation[1:]) {
		t.Fatalf("preview = %q", got)
	}
}

func TestStoreIsOpenedReadOnly(t *testing.T) {
	root := filepath.Join(t.TempDir(), "with space # and %")
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	db, err := openURI(filepath.Join(dir, storeName), "mode=ro")
	must(t, err)
	defer func() { must(t, db.Close()) }()
	var rows int
	must(t, db.QueryRow(`SELECT count(*) FROM ItemTable`).Scan(&rows))
	if _, err := db.Exec(`DELETE FROM ItemTable`); err == nil || rows != 1 {
		t.Fatalf("write through read-only handle: err=%v rows=%d", err, rows)
	}
}

func TestSourceStampSeesWALAndMeta(t *testing.T) {
	dir := writeSession(t, t.TempDir(), fixture{id: "s1", messages: conversation()})
	_, before, err := sourceStamp(dir, "")
	must(t, err)
	db, err := sql.Open("sqlite", filepath.Join(dir, storeName))
	must(t, err)
	defer func() { must(t, db.Close()) }()
	_, err = db.Exec(`INSERT INTO ItemTable VALUES ('k', 'v')`)
	must(t, err)
	_, withWAL, err := sourceStamp(dir, "")
	must(t, err)
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	must(t, err)
	writeFile(t, filepath.Join(dir, "meta.json"), string(data)+"   ")
	_, renamed, err := sourceStamp(dir, "")
	must(t, err)
	if withWAL <= before || renamed != withWAL+3 {
		t.Fatalf("stamp sizes: before=%d wal=%d meta=%d", before, withWAL, renamed)
	}
}

func TestTranscriptFallback(t *testing.T) {
	root := t.TempDir()
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	writeFile(t, filepath.Join(dir, storeName), "not a database")
	_ = os.Remove(filepath.Join(dir, storeName+"-wal"))
	_ = os.Remove(filepath.Join(dir, storeName+"-shm"))
	p := NewAt(root)
	listed, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	must(t, err)
	if _, err := p.Load(context.Background(), provider.SessionRef{ID: "s1"}); len(listed) != 0 || err == nil {
		t.Fatalf("an unreadable store with no transcript: listed=%v err=%v", listed, err)
	}
	var lines []string
	for _, row := range []map[string]any{
		msg("user", []any{text("[Image]\n<image_files>\n1. a.png\n</image_files>\n" + prompt("from transcript"))}),
		msg("user", []any{text("<available_subagent_types>\nx\n</available_subagent_types>")}),
		msg("assistant", []any{text("reply"), map[string]any{"type": "tool_use", "name": "Read"}}),
	} {
		data, err := json.Marshal(map[string]any{"role": row["role"], "message": map[string]any{"content": row["content"]}})
		must(t, err)
		lines = append(lines, string(data))
	}
	writeFile(t, filepath.Join(root, "agent-host", "projects", "slug", "agent-transcripts", "s1", "s1.jsonl"), strings.Join(lines, "\n"))
	conv, err := p.Load(context.Background(), provider.SessionRef{ID: "s1"})
	must(t, err)
	want := []string{"user: from transcript", "assistant: reply"}
	if got := contents(conv.Messages); !reflect.DeepEqual(got, want) {
		t.Fatalf("messages = %q", got)
	}
}

func TestResumeAndWrite(t *testing.T) {
	p := NewAt(filepath.Join(config.HomeDir(), ".grok"))
	if got, want := p.ResumeCommand(provider.WriteResult{SessionID: "abc"}), "grok --resume "+util.QuoteArg("abc"); got != want {
		t.Fatalf("resume = %q, want %q", got, want)
	}
	project := t.TempDir()
	want := util.CdAnd(project, "grok --resume "+util.QuoteArg("abc"))
	if got := p.ResumeCommand(provider.WriteResult{SessionID: "abc", ProjectPath: project}); got != want {
		t.Fatalf("resume = %q, want %q", got, want)
	}
	if _, err := p.Write(context.Background(), &model.Conversation{}, provider.WriteOpts{}); err == nil {
		t.Fatal("write must be refused")
	}
}

func TestDelete(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "s1", messages: conversation()})
	found := func(string) (string, error) { return "grok-binary", nil }
	var calls [][]string
	p := NewAt(root).WithCLI(found, func(_ context.Context, path string, args ...string) error {
		calls = append(calls, append([]string{path}, args...))
		return nil
	})
	ref := provider.SessionRef{ID: "s1"}
	if err := p.DeleteSession(context.Background(), ref); err == nil {
		t.Fatal("a session that survives the CLI must be reported")
	}
	p.WithCLI(found, func(_ context.Context, path string, args ...string) error {
		calls = append(calls, append([]string{path}, args...))
		writeFile(t, filepath.Join(root, "agent-host", "deleted-sessions", "s1"), "")
		return nil
	})
	must(t, p.DeleteSession(context.Background(), ref))
	want := []string{"grok-binary", "sessions", "delete", "s1"}
	if len(calls) != 2 || !reflect.DeepEqual(calls[1], want) {
		t.Fatalf("calls = %q", calls)
	}
	for _, id := range []string{"s1", "missing", "--debug", ".."} {
		if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: id}); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("delete %q = %v", id, err)
		}
	}
	writeSession(t, root, fixture{id: "s2", messages: conversation()})
	p.WithCLI(func(string) (string, error) { return "", os.ErrNotExist }, func(context.Context, string, ...string) error {
		t.Fatal("ran without a CLI")
		return nil
	})
	if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "s2"}); err == nil || !strings.Contains(err.Error(), "grok CLI") {
		t.Fatalf("missing CLI: %v", err)
	}
}

func TestGrokHomeOverride(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "grok-home")
	t.Setenv("GROK_HOME", custom)
	if got := New().root; got != custom {
		t.Fatalf("root = %q, want %q", got, custom)
	}
	// A direct child of the temp root is a tool's sandbox, not a data home.
	t.Setenv("GROK_HOME", filepath.Join(os.TempDir(), "grok-sandbox"))
	if got := New().root; filepath.Base(got) != ".grok" {
		t.Fatalf("sandbox root adopted: %q", got)
	}
}
