package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

// refuseCLI fails the test if a mutation reaches the grok binary.
func refuseCLI(t *testing.T, p *Provider) {
	t.Helper()
	p.WithCLI(func(string) (string, error) { return "grok", nil }, func(_ context.Context, _ string, args ...string) error {
		t.Fatalf("ran grok %v", args)
		return nil
	})
	p.startAgent = func(context.Context, string) (agent, error) {
		t.Fatal("started the agent")
		return nil, nil
	}
}

func TestMutationsStayInThisHome(t *testing.T) {
	other, root := t.TempDir(), t.TempDir()
	foreign := writeSession(t, other, fixture{id: "s1", messages: conversation()})
	writeSession(t, root, fixture{id: "s1", messages: conversation()})
	// A directory whose metadata names another session.
	renamed := writeSession(t, root, fixture{id: "s2", messages: conversation()})
	writeFile(t, filepath.Join(renamed, "meta.json"), `{"sessionId":"s1"}`)
	p := NewAt(root)
	refuseCLI(t, p)
	stale := provider.SessionRef{ID: "s1", StoragePath: filepath.Join(foreign, storeName)}
	for name, ref := range map[string]provider.SessionRef{"other home": stale, "mismatched id": {ID: "s2"}} {
		if err := p.DeleteSession(context.Background(), ref); err == nil {
			t.Fatalf("%s: deleted", name)
		}
		if err := p.RenameSession(context.Background(), ref, "x"); err == nil {
			t.Fatalf("%s: renamed", name)
		}
	}
	if _, err := p.Load(context.Background(), stale); err == nil {
		t.Fatal("read a session outside both stores")
	}
	if caps := p.Capabilities(stale); caps != (provider.SessionCapabilities{}) {
		t.Fatalf("capabilities = %+v", caps)
	}
}

func TestSymlinkedSessionsAndAliases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	outside, root := t.TempDir(), t.TempDir()
	target := writeSession(t, outside, fixture{id: "linked", messages: conversation()})
	real := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	must(t, os.Symlink(target, filepath.Join(filepath.Dir(real), "linked")))
	alias := filepath.Join(t.TempDir(), "alias")
	must(t, os.Symlink(root, alias))
	p := NewAt(root)
	if _, err := p.Load(context.Background(), provider.SessionRef{ID: "linked"}); err == nil {
		t.Fatal("followed a session symlink out of the store")
	}
	// The same home under another name is still this home.
	ref := provider.SessionRef{ID: "s1", StoragePath: filepath.Join(alias, cliStoreDir, "sessions", "s1", storeName)}
	if _, err := p.cliSession(ref); err != nil {
		t.Fatal(err)
	}
}

// appearing is an agent whose import leaves a session behind and then dies.
type appearing struct {
	t       *testing.T
	root    string
	origin  string
	refused bool
}

func (a *appearing) Call(_ context.Context, method string, params, result any) error {
	if method != "_x.ai/session/import" {
		return nil
	}
	data, err := json.Marshal(params)
	must(a.t, err)
	var request struct {
		SessionID string `json:"sessionId"`
	}
	must(a.t, json.Unmarshal(data, &request))
	dir := writeSession(a.t, a.root, fixture{id: request.SessionID, messages: conversation()})
	writeFile(a.t, filepath.Join(dir, "meta.json"), `{"sessionId":"`+request.SessionID+`","origin":"`+a.origin+`"}`)
	if a.refused {
		return json.Unmarshal([]byte(`{"imported":false}`), result)
	}
	return os.ErrClosed
}

func (a *appearing) Close() error { return nil }

func TestRollbackOnlyRemovesWhatWriteCreated(t *testing.T) {
	for _, c := range []struct {
		name    string
		agent   appearing
		deleted int
		mention bool
	}{
		{"died after creating it", appearing{origin: importOrigin}, 1, false},
		{"unrecognized artifact", appearing{origin: "host-native"}, 0, true},
		{"refused", appearing{origin: importOrigin, refused: true}, 0, false},
	} {
		root := t.TempDir()
		var deleted []string
		p := withFake(t, root, &fakeAgent{t: t, root: root}, &deleted)
		c.agent.t, c.agent.root = t, root
		p.startAgent = func(context.Context, string) (agent, error) { return &c.agent, nil }
		_, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{})
		if err == nil || len(deleted) != c.deleted {
			t.Fatalf("%s: err=%v deleted=%v", c.name, err, deleted)
		}
		if c.mention && !strings.Contains(err.Error(), p.sessionsRoot()) {
			t.Fatalf("%s: the artifact is not named: %v", c.name, err)
		}
	}
}

func TestWriteNeverReusesAnExistingID(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "taken", messages: conversation()})
	var deleted []string
	fake := &fakeAgent{t: t, root: root}
	p := withFake(t, root, fake, &deleted)
	p.newID = func() string { return "taken" }
	if _, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{}); err == nil {
		t.Fatal("imported over an existing session")
	}
	if len(fake.methods) != 0 || len(deleted) != 0 {
		t.Fatalf("methods=%v deleted=%v", fake.methods, deleted)
	}
}

func TestCleanupWriteGuards(t *testing.T) {
	root := t.TempDir()
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	p := NewAt(root)
	refuseCLI(t, p)
	exact := provider.WriteResult{SessionID: "s1", StoragePath: filepath.Join(dir, storeName)}
	if err := p.CleanupWrite(context.Background(), provider.WriteResult{SessionID: "s1"}); err == nil {
		t.Fatal("cleanup without a storage path")
	}
	if err := p.CleanupWrite(context.Background(), exact); err == nil {
		t.Fatal("cleanup of a session another did not write")
	}
	must(t, writeSidecar(dir, model.MigrationMeta{}, nil, nil))
	writeFile(t, filepath.Join(root, "active_sessions.json"), `[{"session_id":"s1","pid":4321}]`)
	p.liveness = func(int) util.Liveness { return util.ProcessRunning }
	if err := p.CleanupWrite(context.Background(), exact); err == nil || !strings.Contains(err.Error(), "has it open") {
		t.Fatalf("cleanup of an open session: %v", err)
	}
}

// A fixture turn is the prompt, then steps that are assistant text ("a:"),
// thinking ("t:") or a tool call ("c:").
func TestTurnListKeepsHistoryTheMessageListDropped(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		root := t.TempDir()
		writeSession(t, root, fixture{id: "s1", desktop: desktop,
			messages: []any{msg("user", "<user_query>\nlast\n</user_query>")},
			turns: [][]string{
				{"<my_tag> first </my_tag>", "t:hm", "c:tool", "a:one"},
				{"", "a:two"},
				{"last", "a:three"},
			},
		})
		p := NewAt(root)
		want := []string{"user: <my_tag> first </my_tag>", "assistant: one", "assistant: two", "user: last", "assistant: three"}
		conv, err := p.Load(context.Background(), provider.SessionRef{ID: "s1"})
		must(t, err)
		if got := contents(conv.Messages); !reflect.DeepEqual(got, want) {
			t.Fatalf("desktop=%v messages = %q", desktop, got)
		}
		preview, err := p.LoadPreview(context.Background(), provider.SessionRef{ID: "s1"}, 3)
		must(t, err)
		if got := contents(preview.Messages); !reflect.DeepEqual(got, want[2:]) {
			t.Fatalf("desktop=%v preview = %q", desktop, got)
		}
	}
}

func TestOnlyKnownInjectedTextIsStripped(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "s1", messages: []any{
		msg("user", "<my_tag> a person's prompt </my_tag>"),
		msg("user", "<system_reminder>x</system_reminder>"),
		msg("assistant", "ok"),
	}})
	writeSession(t, root, fixture{id: "s2", messages: []any{
		msg("user", importPlaceholder), msg("assistant", "ok"),
	}})
	p := NewAt(root)
	for id, want := range map[string][]string{
		"s1": {"user: <my_tag> a person's prompt </my_tag>", "assistant: ok"},
		// The person's own message, not one Grok added to an import.
		"s2": {"user: " + importPlaceholder, "assistant: ok"},
	} {
		for _, limit := range []int{0, 2} {
			var conv *model.Conversation
			var err error
			if limit == 0 {
				conv, err = p.Load(context.Background(), provider.SessionRef{ID: id})
			} else {
				conv, err = p.LoadPreview(context.Background(), provider.SessionRef{ID: id}, limit)
			}
			must(t, err)
			if got := contents(conv.Messages); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s limit=%d: %q", id, limit, got)
			}
		}
	}
}

func TestOneBadSessionDoesNotHideTheOthers(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "good", messages: conversation()})
	bad := writeSession(t, root, fixture{id: "bad", messages: conversation()})
	writeFile(t, filepath.Join(bad, storeName), "not a database")
	worse := writeSession(t, root, fixture{id: "worse", messages: conversation()})
	writeFile(t, filepath.Join(worse, "meta.json"), "{")
	p := NewAt(root)
	var seen []string
	out, err := p.Discover(context.Background(), provider.DiscoverOpts{SkipSource: func(path string, _, _ int64) bool {
		seen = append(seen, filepath.Base(filepath.Dir(path)))
		return false
	}})
	must(t, err)
	if len(out) != 1 || out[0].ID != "good" {
		t.Fatalf("summaries = %+v", out)
	}
	// Claiming them keeps an incremental scan from dropping their rows.
	if len(seen) != 3 {
		t.Fatalf("claimed = %v", seen)
	}
}

func TestReadIsOneSnapshot(t *testing.T) {
	root := t.TempDir()
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	store := filepath.Join(dir, storeName)
	writer, err := openURI(store, "mode=rw")
	must(t, err)
	defer func() { _ = writer.Close() }()
	afterManifest = func() {
		// A compaction replaces the lists and drops the old blobs.
		_, err := writer.Exec(`DELETE FROM cursorDiskKV`)
		must(t, err)
	}
	defer func() { afterManifest = nil }()
	stored, err := readStore(context.Background(), store, "", readOpts{})
	must(t, err)
	if len(stored.messages) != 4 {
		t.Fatalf("messages = %d", len(stored.messages))
	}
}

func TestStampCoversAuxiliaryFiles(t *testing.T) {
	root := t.TempDir()
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	p := NewAt(root)
	size := func() int64 {
		out, err := p.Discover(context.Background(), provider.DiscoverOpts{})
		must(t, err)
		return out[0].SourceSize
	}
	before := size()
	must(t, writeSidecar(dir, model.MigrationMeta{}, nil, nil))
	withSidecar := size()
	writeFile(t, filepath.Join(root, cliStoreDir, "projects", "p", "agent-transcripts", "s1", "s1.jsonl"), "{}\n")
	if withSidecar <= before || size() <= withSidecar {
		t.Fatalf("sizes = %d %d %d", before, withSidecar, size())
	}
}

func TestResumeCarriesACustomHome(t *testing.T) {
	root := t.TempDir()
	dir := writeSession(t, root, fixture{id: "s1", messages: conversation()})
	got := NewAt(root).ResumeCommand(provider.WriteResult{SessionID: "s1", StoragePath: filepath.Join(dir, storeName)})
	if want := util.EnvAnd("GROK_HOME", root, "grok --resume "+util.QuoteArg("s1")); got != want {
		t.Fatalf("command = %q, want %q", got, want)
	}
}

func TestTimestampsFollowTheStoredMessageNotItsText(t *testing.T) {
	root := t.TempDir()
	// Compaction dropped the first "same", leaving only a later one.
	dir := writeSession(t, root, fixture{id: "s1", messages: []any{msg("assistant", "same")}, turns: [][]string{{"q", "a:same"}}})
	p := NewAt(root)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	recorded := []model.Message{{Role: model.RoleAssistant, Content: "same", Timestamp: at}}
	load := func() []model.Message {
		conv, err := p.Load(context.Background(), provider.SessionRef{ID: "s1"})
		must(t, err)
		return conv.Messages
	}
	must(t, writeSidecar(dir, model.MigrationMeta{}, recorded, []string{"another blob"}))
	if got := load()[1].Timestamp; !got.IsZero() {
		t.Fatalf("a different message took the time: %v", got)
	}
	stored, err := readStore(context.Background(), filepath.Join(dir, storeName), "", readOpts{})
	must(t, err)
	must(t, writeSidecar(dir, model.MigrationMeta{}, recorded, stored.ids[1:]))
	if got := load()[1].Timestamp; !got.Equal(at) {
		t.Fatalf("time = %v", got)
	}
}

func TestImmutableReadIsRetriedWhenAWALAppears(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits do not restrict Windows")
	}
	dir := writeSession(t, t.TempDir(), fixture{id: "s1", messages: conversation()})
	store := filepath.Join(dir, storeName)
	_ = os.Remove(store + "-wal")
	_ = os.Remove(store + "-shm")
	must(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	reads := 0
	afterManifest = func() {
		if reads++; reads == 1 {
			must(t, os.Chmod(dir, 0o700))
			must(t, os.WriteFile(store+"-wal", nil, 0o600))
		}
	}
	defer func() { afterManifest = nil }()
	_, err := readStore(context.Background(), store, "", readOpts{})
	must(t, err)
	if reads != 2 {
		t.Fatalf("reads = %d", reads)
	}
}

func TestDesktopPreviewReadsOnlyTheEndOfTheList(t *testing.T) {
	root := t.TempDir()
	var messages []any
	for i := range 3 * readBatch {
		messages = append(messages, msg("assistant", fmt.Sprint(i)))
	}
	dir := writeSession(t, root, fixture{id: "s1", desktop: true, messages: messages})
	db, err := openURI(filepath.Join(dir, storeName), "mode=rw")
	must(t, err)
	_, err = db.Exec(`DELETE FROM cursorDiskKV WHERE key = 'agentHost:prompt:000000000000'`)
	must(t, errors.Join(err, db.Close()))
	conv, err := NewAt(root).LoadPreview(context.Background(), provider.SessionRef{ID: "s1"}, 2)
	must(t, err)
	if got := contents(conv.Messages); !reflect.DeepEqual(got, []string{"assistant: 190", "assistant: 191"}) {
		t.Fatalf("preview = %q", got)
	}
}
