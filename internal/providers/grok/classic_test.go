package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

const classicGroup = "%2Fwork%2Fdemo"

// classicImport stores an import the way Grok 1.0.116 does: the summary and the
// updates as they were sent.
func classicImport(t *testing.T, root string, params []byte, mangle bool) {
	t.Helper()
	var request struct {
		SessionID string `json:"sessionId"`
		State     struct {
			Summary map[string]any `json:"summary"`
		} `json:"state"`
		Updates []map[string]any `json:"updates"`
	}
	must(t, json.Unmarshal(params, &request))
	dir := filepath.Join(root, classicStoreDir, classicGroup, request.SessionID)
	summary, err := json.Marshal(request.State.Summary)
	must(t, err)
	writeFile(t, filepath.Join(dir, summaryName), string(summary))
	var lines []byte
	for _, update := range request.Updates {
		if mangle {
			content := update["params"].(map[string]any)["update"].(map[string]any)["content"].(map[string]any)
			if content["text"] != "" {
				content["text"] = content["text"].(string) + "!"
			}
		}
		line, err := json.Marshal(update)
		must(t, err)
		lines = append(append(lines, line...), '\n')
	}
	writeFile(t, filepath.Join(dir, updatesName), string(lines))
}

func classicRename(t *testing.T, root, id, title string) {
	t.Helper()
	path := filepath.Join(root, classicStoreDir, classicGroup, id, summaryName)
	data, err := os.ReadFile(path)
	must(t, err)
	var summary map[string]any
	must(t, json.Unmarshal(data, &summary))
	summary["generated_title"], summary["title_is_manual"] = title, true
	data, err = json.Marshal(summary)
	must(t, err)
	writeFile(t, path, string(data))
}

func classicSessions(t *testing.T, root string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(root, classicStoreDir, "*", "*"))
	must(t, err)
	return found
}

func TestFailedClassicImportLeavesNothing(t *testing.T) {
	root := t.TempDir()
	var deleted []string
	p := withFake(t, root, &fakeAgent{t: t, root: root, classic: true, mangle: true}, &deleted)
	if _, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{}); err == nil {
		t.Fatal("changed text was accepted")
	}
	if left := classicSessions(t, root); len(left) != 0 || len(deleted) != 1 {
		t.Fatalf("left=%v deleted=%v", left, deleted)
	}
	if _, err := os.Stat(filepath.Join(root, cliStoreDir)); !os.IsNotExist(err) {
		t.Fatalf("agent-host store appeared: %v", err)
	}
}

// writeClassic builds a classic session; the group is named as Grok names it.
func writeClassic(t *testing.T, root, project, id string, extra map[string]any, updates ...string) string {
	t.Helper()
	dir := filepath.Join(root, classicStoreDir, url.QueryEscape(project), id)
	summary := map[string]any{
		"info":       map[string]any{"id": id, "cwd": project},
		"created_at": "2026-01-02T03:04:05Z", "updated_at": "2026-01-02T04:04:05Z",
	}
	for key, value := range extra {
		summary[key] = value
	}
	data, err := json.Marshal(summary)
	must(t, err)
	writeFile(t, filepath.Join(dir, summaryName), string(data))
	writeFile(t, filepath.Join(dir, updatesName), strings.Join(updates, "\n")+"\n")
	return dir
}

func update(kind, text, meta string) string {
	if meta != "" {
		meta = `,"_meta":` + meta
	}
	return fmt.Sprintf(`{"timestamp":1700000000,"method":"session/update","params":{"update":{"sessionUpdate":%q,"content":{"type":"text","text":%q}%s}}}`, kind, text, meta)
}

func said(text string) string    { return update("user_message_chunk", text, "") }
func replied(text string) string { return update("agent_message_chunk", text, "") }

func rewind(target int) string {
	return fmt.Sprintf(`{"timestamp":1700000001,"method":"_x.ai/session/update","params":{"update":{"sessionUpdate":"rewind_marker","target_prompt_index":%d}}}`, target)
}

func TestReadUpdates(t *testing.T) {
	for name, tc := range map[string]struct {
		lines []string
		want  []string
	}{
		"chunks join, and steps do not": {
			[]string{said("<timestamp>x</timestamp> literal"), replied("one "), replied("two"), update("tool_call", "", ""), replied("after the tool"), update("turn_completed", "", ""), replied("next")},
			[]string{"user: <timestamp>x</timestamp> literal", "assistant: one two", "assistant: after the tool", "assistant: next"},
		},
		"an empty chunk separates, and injected prompts are not shown": {
			[]string{replied("lead"), said("a"), said(""), replied(""), said("b"), update("user_message_chunk", "<system-reminder>", `{"promptIndex":2,"syntheticPrompt":true}`), replied("noted")},
			[]string{"assistant: lead", "user: a", "user: b", "assistant: noted"},
		},
		"two prompts in a row": {
			[]string{update("user_message_chunk", "cancelled", `{"promptIndex":0}`), update("user_message_chunk", "again", `{"promptIndex":1}`)},
			[]string{"user: cancelled", "user: again"},
		},
		"a rewind counts untagged prompts and reuses the number": {
			[]string{said("one"), replied("1"), said(""), said("two"), replied("2"), update("user_message_chunk", "three", `{"promptIndex":2}`), rewind(1), update("user_message_chunk", "two again", `{"promptIndex":1}`), replied("2b"), "{cut off"},
			[]string{"user: one", "assistant: 1", "user: two again", "assistant: 2b"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), updatesName)
			writeFile(t, path, strings.Join(tc.lines, "\n"))
			messages, err := readUpdates(path)
			must(t, err)
			if got := contents(messages); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestDiscoverClassic(t *testing.T) {
	root, project := t.TempDir(), util.NormalizeProjectPath(t.TempDir())
	parent := writeClassic(t, root, project, "parent", map[string]any{"generated_title": "Named", "session_summary": "first prompt"}, said("hi"), replied("hello"))
	writeClassic(t, root, project, "child", map[string]any{"session_kind": "subagent"}, said("do it"))
	writeFile(t, filepath.Join(parent, "subagents", "child", "meta.json"), "{}")
	writeClassic(t, root, project, "unnamed", nil, said("what is this"))
	writeClassic(t, root, project, "empty", nil)
	writeClassic(t, root, project, "gone", nil, said("x"))
	writeFile(t, filepath.Join(root, cliStoreDir, "deleted-sessions", "gone"), "")
	// Files a group and the store keep beside their sessions.
	writeFile(t, filepath.Join(root, classicStoreDir, "session_search.sqlite"), "")
	writeFile(t, filepath.Join(filepath.Dir(parent), "prompt_history.jsonl"), "")
	// Both CLI stores hold this one.
	writeClassic(t, root, project, "both", nil, said("classic copy"))
	writeSession(t, root, fixture{id: "both", project: project, messages: conversation()})

	p := NewAt(root)
	found, err := p.Discover(context.Background(), provider.DiscoverOpts{ProjectFilter: project})
	must(t, err)
	byID := map[string]model.Summary{}
	for _, sm := range found {
		if old, ok := byID[sm.ID]; !ok || sm.SourcePriority > old.SourcePriority {
			byID[sm.ID] = sm
		}
	}
	if len(byID) != 4 {
		t.Fatalf("found %+v", found)
	}
	if got := byID["parent"]; got.Title != "Named" || got.MessageCount != 2 || got.ProjectPath != project || got.Kind != model.SessionKindRoot || filepath.Base(got.StoragePath) != updatesName {
		t.Fatalf("parent = %+v", got)
	}
	if got := byID["child"]; got.Kind != model.SessionKindSubagent || got.ParentID != "parent" {
		t.Fatalf("child = %+v", got)
	}
	if byID["unnamed"].Title != "what is this" || filepath.Base(byID["both"].StoragePath) != storeName {
		t.Fatalf("unnamed = %+v both = %+v", byID["unnamed"], byID["both"])
	}
	// A row indexed from the classic copy still reaches it.
	conv, err := p.Load(context.Background(), provider.SessionRef{ID: "both", StoragePath: filepath.Join(root, classicStoreDir, url.QueryEscape(project), "both", updatesName)})
	must(t, err)
	if conv.Messages[0].Content != "classic copy" {
		t.Fatalf("messages = %q", contents(conv.Messages))
	}
	again, err := p.Discover(context.Background(), provider.DiscoverOpts{SkipSource: func(string, int64, int64) bool { return true }})
	must(t, err)
	if len(again) != 0 {
		t.Fatalf("unchanged sessions were read again: %+v", again)
	}
}

func TestClassicRoundTrip(t *testing.T) {
	root, project := t.TempDir(), util.NormalizeProjectPath(t.TempDir())
	var deleted []string
	p := withFake(t, root, &fakeAgent{t: t, root: root, classic: true}, &deleted)
	ctx := context.Background()
	source := sourceConversation()
	result, err := p.Write(ctx, source, provider.WriteOpts{ProjectPath: project})
	must(t, err)
	if filepath.Base(result.StoragePath) != updatesName || !strings.Contains(p.ResumeCommand(*result), "grok --resume ") {
		t.Fatalf("result = %+v", result)
	}
	ref := provider.SessionRef{ID: result.SessionID, StoragePath: result.StoragePath}
	loaded, err := p.Load(ctx, ref)
	must(t, err)
	want := append(append([]model.Message(nil), source.Messages[:5]...), source.Messages[6])
	for i, m := range loaded.Messages {
		if len(loaded.Messages) != len(want) || m.Role != want[i].Role || m.Content != want[i].Content || !m.Timestamp.Equal(want[i].Timestamp) {
			t.Fatalf("loaded = %+v", loaded.Messages)
		}
	}
	if loaded.Title != "Imported title" || loaded.Migration == nil || loaded.Migration.OriginID != "origin" || !loaded.CreatedAt.Equal(source.CreatedAt) {
		t.Fatalf("loaded = %+v", loaded)
	}
	preview, err := p.LoadPreview(ctx, ref, 2)
	must(t, err)
	if len(preview.Messages) != 2 {
		t.Fatalf("preview = %+v", preview.Messages)
	}
	if got := p.Capabilities(ref); !got.Rename || !got.Delete {
		t.Fatalf("capabilities = %+v", got)
	}
	must(t, p.RenameSession(ctx, ref, "Chosen"))
	title, err := p.NativeTitle(ctx, ref)
	must(t, err)
	manual, err := p.TitleIsManual(ref)
	must(t, err)
	if title != "Chosen" || !manual {
		t.Fatalf("title=%q manual=%v", title, manual)
	}
	writeFile(t, filepath.Join(root, "active_sessions.json"), `[{"session_id":"`+result.SessionID+`","pid":4321}]`)
	p.liveness = func(int) util.Liveness { return util.ProcessRunning }
	if err := p.DeleteSession(ctx, ref); err == nil || !strings.Contains(err.Error(), "has it open") {
		t.Fatalf("delete of an open session: %v", err)
	}
	p.liveness = func(int) util.Liveness { return util.ProcessGone }
	must(t, p.CleanupWrite(ctx, *result))
	must(t, p.CleanupWrite(ctx, *result))
	if left := classicSessions(t, root); len(left) != 0 || len(deleted) != 1 {
		t.Fatalf("left=%v deleted=%v", left, deleted)
	}
}

func TestClassicCleanupKeepsOthersSessions(t *testing.T) {
	root := t.TempDir()
	dir := writeClassic(t, root, "/work", "theirs", nil, said("hi"))
	var deleted []string
	p := withFake(t, root, &fakeAgent{t: t, root: root}, &deleted)
	for _, path := range []string{filepath.Join(dir, updatesName), "", filepath.Join(t.TempDir(), "g", "theirs", updatesName)} {
		if err := p.CleanupWrite(context.Background(), provider.WriteResult{SessionID: "theirs", StoragePath: path}); err == nil {
			t.Fatalf("cleanup accepted %q", path)
		}
	}
	if len(deleted) != 0 {
		t.Fatalf("deleted = %v", deleted)
	}
}

func TestImportThatLandsNowhereIsAskedBack(t *testing.T) {
	root := t.TempDir()
	var deleted []string
	p := withFake(t, root, &fakeAgent{t: t, root: root}, &deleted)
	p.startAgent = func(context.Context, string) (agent, error) { return elsewhere{}, nil }
	p.newID = func() string { return "elsewhere" }
	_, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{})
	if err == nil || !strings.Contains(err.Error(), "none of the stores") || len(deleted) != 1 {
		t.Fatalf("err=%v deleted=%v", err, deleted)
	}
}

// elsewhere accepts an import and keeps it where another does not look.
type elsewhere struct{}

func (elsewhere) Call(_ context.Context, method string, _, result any) error {
	switch method {
	case "_x.ai/session/import":
		return json.Unmarshal([]byte(`{"imported":true}`), result)
	case "_x.ai/session/state":
		return json.Unmarshal([]byte(`{"summary":{"info":{"id":"elsewhere"}}}`), result)
	}
	return nil
}
func (elsewhere) Close() error { return nil }

func TestClassicPathSafety(t *testing.T) {
	root, project := t.TempDir(), util.NormalizeProjectPath(t.TempDir())
	p := NewAt(root)
	writeClassic(t, root, project, "real", nil, said("hi"))
	outside := writeClassic(t, t.TempDir(), project, "outside", nil, said("secret"))
	group := filepath.Join(root, classicStoreDir, url.QueryEscape(project))
	if err := os.Symlink(outside, filepath.Join(group, "outside")); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
	} else {
		must(t, os.Symlink(filepath.Dir(outside), filepath.Join(root, classicStoreDir, "linked")))
	}
	found, err := p.Discover(context.Background(), provider.DiscoverOpts{})
	must(t, err)
	if len(found) != 1 || found[0].ID != "real" {
		t.Fatalf("found = %+v", found)
	}
	for _, id := range []string{"outside", "..", "../real", `..\real`, "a/b", ""} {
		if _, err := p.Load(context.Background(), provider.SessionRef{ID: id}); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("load %q: %v", id, err)
		}
	}
}

func TestGroupProject(t *testing.T) {
	store := t.TempDir()
	project := filepath.Join(t.TempDir(), "with space+é(1)%")
	if got := groupProject(filepath.Join(store, url.PathEscape(project))); got != project {
		t.Fatalf("decoded %q", got)
	}
	long := filepath.Join(store, "slug-0123456789abcdef")
	writeFile(t, filepath.Join(long, cwdName), project)
	if got := groupProject(long); got != project {
		t.Fatalf(".cwd gave %q", got)
	}
	for _, name := range []string{"relative", "..%2F..%2Fetc", "slug-without-cwd", "%zz"} {
		if got := groupProject(filepath.Join(store, name)); got != "" {
			t.Fatalf("%q gave %q", name, got)
		}
	}
	// A drive-letter name is a path only where drives exist.
	want := ""
	if runtime.GOOS == "windows" {
		want = `C:\Users\me\repo`
	}
	if got := groupProject(filepath.Join(store, "C%3A%5CUsers%5Cme%5Crepo")); got != want {
		t.Fatalf("drive path gave %q", got)
	}
	// The summary's own record is kept even when it names another system's path.
	var summary classicSummary
	summary.Info.CWD = `D:\src`
	if got := summary.project(long); runtime.GOOS != "windows" && got != `D:\src` {
		t.Fatalf("recorded path gave %q", got)
	}
}

// cutShort stores a classic import, then dies before answering.
type cutShort struct {
	t    *testing.T
	root string
}

func (c cutShort) Call(_ context.Context, method string, params, _ any) error {
	if method != "_x.ai/session/import" {
		return nil
	}
	data, err := json.Marshal(params)
	must(c.t, err)
	classicImport(c.t, c.root, data, false)
	return errors.New("the agent exited without answering")
}
func (c cutShort) Close() error { return nil }

func TestUnansweredClassicImportIsRemoved(t *testing.T) {
	root := t.TempDir()
	var deleted []string
	p := withFake(t, root, &fakeAgent{t: t, root: root}, &deleted)
	p.startAgent = func(context.Context, string) (agent, error) { return cutShort{t, root}, nil }
	if _, err := p.Write(context.Background(), sourceConversation(), provider.WriteOpts{}); err == nil {
		t.Fatal("an unanswered import was accepted")
	}
	if left := classicSessions(t, root); len(left) != 0 || len(deleted) != 1 {
		t.Fatalf("left=%v deleted=%v", left, deleted)
	}
}
