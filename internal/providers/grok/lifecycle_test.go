package grok

import (
	"context"
	"encoding/json"
	"errors"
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

func TestDesktopStore(t *testing.T) {
	root := t.TempDir()
	messages := conversation()
	messages[2].(map[string]any)["content"] = []any{text("<timestamp>x</timestamp>\n<message_address>t0u</message_address>\n<user_query>\nfirst question <b>bold</b>\n</user_query>")}
	writeSession(t, root, fixture{id: "desk", title: "Desktop", desktop: true, messages: messages})
	writeSession(t, root, fixture{id: "cli", messages: conversation()})
	writeSession(t, root, fixture{id: "both", title: "CLI copy", messages: conversation()})
	writeSession(t, root, fixture{id: "both", title: "Desktop copy", desktop: true, messages: conversation()})
	p := NewAt(root)
	out, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	must(t, err)
	byID := map[string]model.Summary{}
	for _, sm := range out {
		if prior, ok := byID[sm.ID]; !ok || sm.SourcePriority > prior.SourcePriority {
			byID[sm.ID] = sm
		}
	}
	if len(out) != 4 || len(byID) != 3 || byID["both"].Title != "CLI copy" {
		t.Fatalf("summaries = %+v", out)
	}
	desk := provider.SessionRef{ID: "desk", StoragePath: byID["desk"].StoragePath}
	conv, err := p.Load(context.Background(), desk)
	must(t, err)
	if got := contents(conv.Messages); !reflect.DeepEqual(got, wantConversation) {
		t.Fatalf("messages = %q", got)
	}
	preview, err := p.LoadPreview(context.Background(), provider.SessionRef{ID: "desk"}, 1)
	must(t, err)
	if got := contents(preview.Messages); !reflect.DeepEqual(got, wantConversation[3:]) {
		t.Fatalf("preview = %q", got)
	}

	if caps := p.Capabilities(desk); caps != (provider.SessionCapabilities{}) {
		t.Fatalf("desktop capabilities = %+v", caps)
	}
	if caps := p.Capabilities(provider.SessionRef{ID: "cli"}); !caps.Rename || !caps.Delete || caps.Archive {
		t.Fatalf("CLI capabilities = %+v", caps)
	}
	result := provider.WriteResult{SessionID: "desk", StoragePath: desk.StoragePath}
	if p.ResumeUnavailableReason(result) == "" || p.ResumeCommand(result) != "" {
		t.Fatal("a desktop session must not offer grok --resume")
	}
	if p.ResumeUnavailableReason(provider.WriteResult{SessionID: "cli", StoragePath: byID["cli"].StoragePath}) != "" {
		t.Fatal("a CLI session must resume")
	}
	p.WithCLI(func(string) (string, error) { return "grok", nil }, func(context.Context, string, ...string) error {
		t.Fatal("ran the CLI on a desktop session")
		return nil
	})
	for _, err := range []error{
		p.DeleteSession(context.Background(), desk),
		p.RenameSession(context.Background(), desk, "new"),
		p.CleanupWrite(context.Background(), result),
	} {
		if err == nil {
			t.Fatal("a desktop session must be read-only")
		}
	}
}

func TestCleanlyClosedStoreInReadOnlyDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits do not restrict Windows")
	}
	dir := writeSession(t, t.TempDir(), fixture{id: "s1", messages: conversation()})
	store := filepath.Join(dir, storeName)
	_ = os.Remove(store + "-wal")
	_ = os.Remove(store + "-shm")
	must(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	stored, err := readStore(context.Background(), store, "", readOpts{})
	must(t, err)
	if len(stored.messages) != 4 {
		t.Fatalf("messages = %d", len(stored.messages))
	}
}

func TestDeleteRefusesOpenSession(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "s1", messages: conversation()})
	writeFile(t, filepath.Join(root, "active_sessions.json"), `[{"session_id":"s1","pid":4321}]`)
	p := NewAt(root).WithCLI(func(string) (string, error) { return "grok", nil }, func(context.Context, string, ...string) error {
		writeFile(t, filepath.Join(root, cliStoreDir, "deleted-sessions", "s1"), "")
		return nil
	})
	for _, live := range []util.Liveness{util.ProcessRunning, util.ProcessUnknown} {
		p.liveness = func(int) util.Liveness { return live }
		if err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "s1"}); err == nil || !strings.Contains(err.Error(), "has it open") {
			t.Fatalf("%s: %v", live, err)
		}
		if err := p.PreflightDelete(context.Background(), provider.SessionRef{ID: "s1"}); err == nil || !strings.Contains(err.Error(), "has it open") {
			t.Fatalf("preflight %s: %v", live, err)
		}
	}
	p.liveness = func(int) util.Liveness { return util.ProcessGone }
	must(t, p.PreflightDelete(context.Background(), provider.SessionRef{ID: "s1"}))
	must(t, p.DeleteSession(context.Background(), provider.SessionRef{ID: "s1"}))
}

// fakeAgent imports and renames the way Grok 2.0.25 was observed to.
type fakeAgent struct {
	t       *testing.T
	root    string
	methods []string
	refuse  bool
	mangle  bool
	closed  bool
	classic bool
}

func (f *fakeAgent) Call(_ context.Context, method string, params, result any) error {
	f.t.Helper()
	f.methods = append(f.methods, method)
	data, err := json.Marshal(params)
	must(f.t, err)
	var request struct {
		SessionID string `json:"sessionId"`
		CWD       string `json:"cwd"`
		Title     string `json:"title"`
		State     struct {
			Summary map[string]any `json:"summary"`
		} `json:"state"`
		Updates []struct {
			Params struct {
				Update struct {
					Kind    string `json:"sessionUpdate"`
					Content struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"update"`
			} `json:"params"`
		} `json:"updates"`
	}
	must(f.t, json.Unmarshal(data, &request))
	response := `{}`
	switch method {
	case "_x.ai/session/import":
		if f.refuse {
			response = `{"imported":false}`
			break
		}
		if f.classic {
			classicImport(f.t, f.root, data, f.mangle)
			response = `{"imported":true}`
			break
		}
		var roles, texts []string
		previous := ""
		for _, update := range request.Updates {
			kind, value := update.Params.Update.Kind, update.Params.Update.Content.Text
			role := "user"
			if kind == "agent_message_chunk" {
				role = "assistant"
			}
			switch {
			case value == "":
			case kind == previous:
				texts[len(texts)-1] += value
			default:
				roles, texts = append(roles, role), append(texts, value)
			}
			previous = kind
		}
		// The turns Grok was observed to store: a prompt each, an empty one for
		// a separator, and a stand-in before a leading reply.
		var messages []any
		var turns [][]string
		if roles[0] == "assistant" {
			messages = append(messages, msg("user", importPlaceholder))
			turns = append(turns, []string{promptPlaceholder})
		}
		for i := range roles {
			if f.mangle {
				texts[i] += "!"
			}
			messages = append(messages, msg(roles[i], texts[i]))
		}
		for _, update := range request.Updates {
			kind, value := update.Params.Update.Kind, update.Params.Update.Content.Text
			if f.mangle && value != "" {
				value += "!"
			}
			switch {
			case kind == "user_message_chunk":
				turns = append(turns, []string{value})
			case value != "":
				turns[len(turns)-1] = append(turns[len(turns)-1], "a:"+value)
			}
		}
		title, _ := request.State.Summary["generated_title"].(string)
		dir := writeSession(f.t, f.root, fixture{id: request.SessionID, title: title, project: request.CWD, messages: messages, turns: turns})
		// Grok leaves updatedAtMs off an imported session until its next turn.
		metaPath := filepath.Join(dir, "meta.json")
		var meta map[string]any
		raw, err := os.ReadFile(metaPath)
		must(f.t, err)
		must(f.t, json.Unmarshal(raw, &meta))
		delete(meta, "updatedAtMs")
		raw, err = json.Marshal(meta)
		must(f.t, err)
		writeFile(f.t, metaPath, string(raw))
		writeFile(f.t, filepath.Join(dir, "grok-imported-created-at"), request.State.Summary["created_at"].(string))
		writeFile(f.t, filepath.Join(dir, "grok-imported-updated-at"), request.State.Summary["updated_at"].(string))
		response = `{"imported":true}`
	case "_x.ai/session/state":
		response = `{"summary":{"info":{"id":"` + request.SessionID + `"}}}`
	case "_x.ai/session/rename":
		if f.classic {
			classicRename(f.t, f.root, request.SessionID, request.Title)
			response = `{"success":true}`
			break
		}
		path := filepath.Join(f.root, cliStoreDir, "sessions", request.SessionID, "meta.json")
		var meta map[string]any
		raw, err := os.ReadFile(path)
		must(f.t, err)
		must(f.t, json.Unmarshal(raw, &meta))
		if !f.mangle {
			meta["title"] = request.Title
		}
		raw, err = json.Marshal(meta)
		must(f.t, err)
		writeFile(f.t, path, string(raw))
		response = `{"success":true}`
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal([]byte(response), result)
}

func (f *fakeAgent) Close() error { f.closed = true; return nil }

// withFake wires a fake agent and a CLI whose delete records a tombstone.
func withFake(t *testing.T, root string, fake *fakeAgent, deleted *[]string) *Provider {
	t.Helper()
	p := NewAt(root).WithCLI(func(string) (string, error) { return "grok", nil }, func(_ context.Context, _ string, args ...string) error {
		id := args[len(args)-1]
		*deleted = append(*deleted, id)
		must(t, os.RemoveAll(filepath.Join(root, cliStoreDir, "sessions", id)))
		classic, err := filepath.Glob(filepath.Join(root, classicStoreDir, "*", id))
		must(t, err)
		for _, dir := range classic {
			must(t, os.RemoveAll(dir))
		}
		return nil
	})
	p.startAgent = func(context.Context, string) (agent, error) { return fake, nil }
	return p
}

func sourceConversation() *model.Conversation {
	at := func(second int) time.Time { return time.Date(2026, 1, 2, 3, 4, second, 0, time.UTC) }
	conv := &model.Conversation{
		ID: "origin", Provider: "codex", Title: "  Imported\n title ", CreatedAt: at(0), UpdatedAt: at(9),
	}
	for i, m := range []struct {
		role model.Role
		text string
	}{
		{model.RoleAssistant, "opening reply"},
		{model.RoleUser, "one"},
		{model.RoleUser, "<my_tag> pasted </my_tag>"},
		{model.RoleAssistant, "two"},
		{model.RoleAssistant, "two"},
		{model.RoleTool, "ignored"},
		{model.RoleUser, "  spaced\n"},
	} {
		conv.Messages = append(conv.Messages, model.Message{Role: m.role, Content: m.text, Timestamp: at(i + 1)})
	}
	return conv
}

func TestWriteRoundTrip(t *testing.T) {
	root, project := t.TempDir(), util.NormalizeProjectPath(t.TempDir())
	fake := &fakeAgent{t: t, root: root}
	var deleted []string
	p := withFake(t, root, fake, &deleted)
	source := sourceConversation()

	dry, err := p.Write(context.Background(), source, provider.WriteOpts{ProjectPath: project, DryRun: true})
	must(t, err)
	if len(fake.methods) != 0 || dry.SessionID == "" {
		t.Fatalf("dry run called the agent: %v", fake.methods)
	}

	result, err := p.Write(context.Background(), source, provider.WriteOpts{ProjectPath: project})
	must(t, err)
	want := []string{"initialize", "_x.ai/session/import", "_x.ai/session/state"}
	if !reflect.DeepEqual(fake.methods, want) || !fake.closed || result.ProjectPath != project {
		t.Fatalf("methods=%v closed=%v result=%+v", fake.methods, fake.closed, result)
	}
	loaded, err := p.Load(context.Background(), provider.SessionRef{ID: result.SessionID, StoragePath: result.StoragePath})
	must(t, err)
	expected := *source
	expected.Messages = append(append([]model.Message(nil), source.Messages[:5]...), source.Messages[6])
	if model.ContentDigest(loaded) != model.ContentDigest(&expected) {
		t.Fatalf("loaded = %q", contents(loaded.Messages))
	}
	if loaded.Title != "Imported title" || loaded.ProjectPath != project || !loaded.CreatedAt.Equal(source.CreatedAt) ||
		!loaded.UpdatedAt.Equal(source.UpdatedAt) || loaded.Migration == nil || loaded.Migration.OriginID != "origin" {
		t.Fatalf("loaded = %+v", loaded)
	}
	preview, err := p.LoadPreview(context.Background(), provider.SessionRef{ID: result.SessionID}, 2)
	must(t, err)
	if len(preview.Messages) != 2 || !preview.Messages[1].Timestamp.Equal(source.Messages[6].Timestamp) {
		t.Fatalf("preview = %+v", preview.Messages)
	}

	if err := p.CleanupWrite(context.Background(), provider.WriteResult{SessionID: result.SessionID, StoragePath: filepath.Join(root, "other", storeName)}); err == nil {
		t.Fatal("cleanup accepted a foreign path")
	}
	must(t, p.CleanupWrite(context.Background(), *result))
	must(t, p.CleanupWrite(context.Background(), *result))
	if !reflect.DeepEqual(deleted, []string{result.SessionID}) {
		t.Fatalf("deleted = %v", deleted)
	}
}

func TestWriteFailures(t *testing.T) {
	root := t.TempDir()
	var deleted []string
	fake := &fakeAgent{t: t, root: root, refuse: true}
	p := withFake(t, root, fake, &deleted)
	if _, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{}); err == nil || len(deleted) != 0 {
		t.Fatalf("refused import: err=%v deleted=%v", err, deleted)
	}
	fake.refuse, fake.mangle = false, true
	if _, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{}); err == nil || len(deleted) != 1 {
		t.Fatalf("changed text: err=%v deleted=%v", err, deleted)
	}
	if _, err := p.Write(context.Background(), &model.Conversation{}, provider.WriteOpts{}); !errors.Is(err, provider.ErrEmptySession) {
		t.Fatalf("empty: %v", err)
	}
}

func TestRenameAndNativeTitle(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, fixture{id: "s1", messages: conversation()})
	fake := &fakeAgent{t: t, root: root}
	var deleted []string
	p := withFake(t, root, fake, &deleted)
	ref := provider.SessionRef{ID: "s1"}
	title, err := p.NativeTitle(context.Background(), ref)
	must(t, err)
	if title != "" {
		t.Fatalf("an unnamed session reported %q", title)
	}
	must(t, p.RenameSession(context.Background(), ref, " New name "))
	title, err = p.NativeTitle(context.Background(), ref)
	must(t, err)
	if title != "New name" || !fake.closed {
		t.Fatalf("title = %q", title)
	}
	fake.mangle = true
	if err := p.RenameSession(context.Background(), ref, "Lost"); err == nil {
		t.Fatal("an unchanged title must be reported")
	}
	if err := p.RenameSession(context.Background(), ref, "  "); err == nil {
		t.Fatal("empty title accepted")
	}
}
