package doubao

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/provider"
)

func cliOnlyProvider(t *testing.T) (*Provider, map[string]cliSession, *[]string) {
	t.Helper()
	p := New()
	p.profile = ""
	p.profileRoot = filepath.Join(t.TempDir(), "Doubao")
	p.auth = func(context.Context, string) (http.Header, error) {
		t.Error("CLI-only mode must not read desktop credentials")
		return nil, errors.New("unexpected")
	}
	cwd := filepath.Join(t.TempDir(), "work")
	older := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	sessions := map[string]cliSession{
		testID:              {Title: "Native", CWD: cwd, UpdatedAt: newer},
		"99999999999999999": {Title: "Cloud", UpdatedAt: older},
	}
	var deleted []string
	p.cliInstalled = func() bool { return true }
	p.listCLI = func(context.Context) (map[string]cliSession, error) {
		out := map[string]cliSession{}
		for k, v := range sessions {
			out[k] = v
		}
		return out, nil
	}
	p.exportCLI = func(_ context.Context, id string) ([]exportTurn, error) {
		if id != testID {
			t.Errorf("export id %q", id)
		}
		return []exportTurn{{Query: "Q1", Response: "A1"}, {Query: "Q2", Response: "A2"}}, nil
	}
	p.renameCLI = func(_ context.Context, id, title string) error {
		s := sessions[id]
		s.Title = title
		sessions[id] = s
		return nil
	}
	p.deleteCLI = func(_ context.Context, id string) error {
		deleted = append(deleted, id)
		delete(sessions, id)
		return nil
	}
	return p, sessions, &deleted
}

func TestCLIOnlyModeUsesCLILogin(t *testing.T) {
	p, _, deleted := cliOnlyProvider(t)
	ctx := context.Background()
	if !p.Installed() || !p.cliOnly() {
		t.Fatal("CLI without desktop profile must select CLI-only mode")
	}
	rows, err := p.Discover(ctx, provider.DiscoverOpts{})
	if err != nil || len(rows) != 2 || rows[0].ID != testID || rows[0].ProjectPath == "" || rows[0].SourceMtime == 0 {
		t.Fatalf("discover %+v %v", rows, err)
	}
	filtered, err := p.Discover(ctx, provider.DiscoverOpts{ProjectFilter: rows[0].ProjectPath})
	if err != nil || len(filtered) != 1 || filtered[0].ID != testID {
		t.Fatalf("project filter %+v %v", filtered, err)
	}
	ref := provider.SessionRef{ID: testID}
	conv, err := p.Load(ctx, ref)
	if err != nil || len(conv.Messages) != 4 || conv.Messages[0].Content != "Q1" || conv.Messages[3].Content != "A2" {
		t.Fatalf("load %+v %v", conv, err)
	}
	preview, err := p.LoadPreview(ctx, ref, 2)
	if err != nil || len(preview.Messages) != 2 || preview.Messages[0].Content != "Q2" {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if err := p.RenameSession(ctx, ref, "中文 rename"); err != nil {
		t.Fatal(err)
	}
	if got, err := p.NativeTitle(ctx, ref); err != nil || got != "中文 rename" {
		t.Fatalf("native title %q %v", got, err)
	}
	if caps := p.Capabilities(ref); !caps.Rename || !caps.Delete || caps.Archive {
		t.Fatalf("capabilities %+v", caps)
	}
	if err := p.ArchiveSession(ctx, ref, true); err == nil {
		t.Fatal("CLI-only archive must not be emulated")
	}
	if _, err := p.Load(ctx, provider.SessionRef{ID: "11111111111111111"}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("unknown session %v", err)
	}
	if err := p.DeleteSession(ctx, ref); err != nil || len(*deleted) != 1 || (*deleted)[0] != testID {
		t.Fatalf("delete %v %v", *deleted, err)
	}
}

func TestCLIOnlyRenameReadbackMismatchIsPartial(t *testing.T) {
	p, _, _ := cliOnlyProvider(t)
	p.renameCLI = func(context.Context, string, string) error { return nil }
	if err := p.RenameSession(context.Background(), provider.SessionRef{ID: testID}, "New"); !errors.Is(err, provider.ErrPartial) {
		t.Fatalf("rename readback %v", err)
	}
}

func TestDesktopProfileKeepsDesktopMode(t *testing.T) {
	p, _, _ := cliOnlyProvider(t)
	writeFile(t, filepath.Join(p.profileRoot, "Local State"), `{"profile":{"last_used":"Default"}}`)
	if p.cliOnly() {
		t.Fatal("stale desktop Local State must not switch to the CLI account")
	}
	p, _, _ = cliOnlyProvider(t)
	writeFile(t, filepath.Join(p.profileRoot, "Default", "Cookies"), "")
	if p.cliOnly() || !p.Capabilities(provider.SessionRef{ID: testID}).Archive {
		t.Fatal("desktop profile must keep desktop mode")
	}
	p, _, _ = cliOnlyProvider(t)
	p.profile = filepath.Join(t.TempDir(), "missing")
	if p.cliOnly() {
		t.Fatal("explicit DOUBAO_PROFILE must never fall back to the CLI")
	}
	p, _, _ = cliOnlyProvider(t)
	p.cliInstalled = func() bool { return false }
	if p.cliOnly() {
		t.Fatal("CLI-only mode requires the CLI")
	}
}

func TestCLIExportParser(t *testing.T) {
	got, err := parseCLIExport("[cli-chat] {\"level\":\"info\"}\r\n[\r\n {\"query\":\"Q\",\"response\":\"A\"}\r\n]\r\n")
	if err != nil || len(got) != 1 || got[0].Query != "Q" || got[0].Response != "A" {
		t.Fatalf("export %+v %v", got, err)
	}
	if got, err := parseCLIExport("[]"); err != nil || len(got) != 0 {
		t.Fatalf("empty export %+v %v", got, err)
	}
	if _, err := parseCLIExport("Please sign in"); err == nil {
		t.Fatal("non-JSON export accepted")
	}
}

func TestCLIListJSONUpdatedAt(t *testing.T) {
	payload := `{"type":"result","subtype":"success","is_error":false,"result":{"type":"session_list","count":1,"sessions":[` +
		`{"session_id":"` + testID + `","title":"T","updated_at":"2026-12-09T20:39:23+08:00","cwd":""}]}}`
	got, err := parseCLIListJSON(payload)
	want := time.Date(2026, 12, 9, 12, 39, 23, 0, time.UTC)
	if err != nil || !got[testID].UpdatedAt.Equal(want) {
		t.Fatalf("updated_at %+v %v", got, err)
	}
}
