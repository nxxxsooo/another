package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/journal"
	"github.com/nxxxsooo/another/internal/provider"
)

// deletingProvider adds the native delete the plain fake does not have. fail
// makes chosen ids refuse or break.
type deletingProvider struct {
	*fakeProvider
	fail map[string]error
}

func (d deletingProvider) DeleteSession(_ context.Context, ref provider.SessionRef) error {
	if err := d.fail[ref.ID]; err != nil {
		return err
	}
	return os.Remove(d.path(ref.ID))
}

func deleteApp(t *testing.T) (*App, deletingProvider, *fakeProvider) {
	t.Helper()
	alpha := deletingProvider{fakeProvider: newFake(t, "alpha"), fail: map[string]error{}}
	beta := newFake(t, "beta")
	project := t.TempDir()
	for _, id := range []string{"alpha-one", "alpha-two", "alpha-three"} {
		alpha.seed(t, sampleConversation(id, project, "title of "+id))
	}
	beta.seed(t, sampleConversation("beta-one", project, "undeletable"))
	return newTestApp(t, alpha, beta), alpha, beta
}

func deleteStatuses(t *testing.T, out string) map[string]deleteResult {
	t.Helper()
	var results []deleteResult
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	byID := map[string]deleteResult{}
	for _, r := range results {
		byID[r.ID] = r
	}
	return byID
}

func exists(f *fakeProvider, id string) bool {
	_, err := os.Stat(f.path(id))
	return err == nil
}

func TestDeleteSeveralSessions(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	out := mustRun(t, app, "delete", "alpha-one", "alpha-two", "alpha-one", "--provider", "alpha", "--yes", "--json")
	got := deleteStatuses(t, out)
	if len(got) != 2 || got["alpha-one"].Status != "deleted" || got["alpha-two"].Status != "deleted" {
		t.Fatalf("results = %+v", got)
	}
	if got["alpha-one"].Provider != "alpha" || got["alpha-one"].Title != "title of alpha-one" {
		t.Fatalf("result = %+v", got["alpha-one"])
	}
	if exists(alpha.fakeProvider, "alpha-one") || exists(alpha.fakeProvider, "alpha-two") || !exists(alpha.fakeProvider, "alpha-three") {
		t.Fatal("wrong sessions deleted")
	}
	if out := mustRun(t, app, "list", "--all", "--cached"); strings.Contains(out, "title of alpha-one") {
		t.Fatalf("index still lists a deleted session:\n%s", out)
	}
	entries, err := journal.At(filepath.Join(config.CacheDir(), "history")).Entries()
	if err != nil || len(entries) != 2 || entries[0].Action != journal.ActionDelete {
		t.Fatalf("journal = %+v, %v", entries, err)
	}
}

func TestDeleteDryRunDeletesNothing(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	out := mustRun(t, app, "delete", "alpha-one", "--dry-run", "--provider", "alpha")
	wantContains(t, out, "would-delete", "alpha-one", "title of alpha-one")
	if !exists(alpha.fakeProvider, "alpha-one") {
		t.Fatal("dry run deleted the session")
	}
}

func TestDeleteNeedsYesWhenNonInteractive(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	_, err := run(t, app, "delete", "alpha-one")
	wantErr(t, err, "--yes")
	if !exists(alpha.fakeProvider, "alpha-one") {
		t.Fatal("deleted without --yes")
	}
}

func TestDeleteRefusesUnsupportedAndRunningSessions(t *testing.T) {
	app, alpha, beta := deleteApp(t)
	t.Setenv("CLAUDE_SESSION_ID", "alpha-one")
	alpha.fail["alpha-two"] = provider.Refuse(errors.New("open elsewhere"))
	out, err := run(t, app, "delete", "alpha-one", "alpha-two", "--provider", "alpha", "--yes", "--json")
	wantErr(t, err, "2 of 2")
	got := deleteStatuses(t, out)
	out, err = run(t, app, "delete", "beta-one", "--provider", "beta", "--yes", "--json")
	wantErr(t, err, "1 of 1")
	got["beta-one"] = deleteStatuses(t, out)["beta-one"]
	for _, id := range []string{"alpha-one", "alpha-two", "beta-one"} {
		if got[id].Status != "refused" || got[id].Error == "" {
			t.Fatalf("%s = %+v", id, got[id])
		}
	}
	if !strings.Contains(got["beta-one"].Error, "does not support deletion") {
		t.Fatalf("unsupported error = %q", got["beta-one"].Error)
	}
	if !exists(alpha.fakeProvider, "alpha-one") || !exists(beta, "beta-one") {
		t.Fatal("a refused session was removed")
	}
}

func TestDeleteContinuesPastFailures(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	alpha.fail["alpha-one"] = errors.New("disk on fire")
	out, err := run(t, app, "delete", "alpha-one", "nope", "alpha-two", "--yes", "--json", "--provider", "alpha")
	wantErr(t, err, "2 of 3")
	got := deleteStatuses(t, out)
	if got["alpha-one"].Status != "failed" || got["nope"].Status != "not-found" || got["alpha-two"].Status != "deleted" {
		t.Fatalf("results = %+v", got)
	}
	if exists(alpha.fakeProvider, "alpha-two") {
		t.Fatal("the session after a failure was not deleted")
	}
}

func TestDeleteUnattendedNeedsProviderAndFullID(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	_, err := run(t, app, "delete", "alpha-one", "--yes")
	wantErr(t, err, "--provider")
	out, err := run(t, app, "delete", "alpha-thr", "--provider", "alpha", "--yes", "--json")
	wantErr(t, err, "1 of 1")
	if got := deleteStatuses(t, out)["alpha-thr"]; got.Status != "refused" || !strings.Contains(got.Error, "full session id") {
		t.Fatalf("result = %+v", got)
	}
	if !exists(alpha.fakeProvider, "alpha-one") || !exists(alpha.fakeProvider, "alpha-three") {
		t.Fatal("an unattended delete took a session it was not given in full")
	}
}

func TestDeletePromptTakesOnlyAPlainYes(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	old := stdinIsTerminal
	stdinIsTerminal = func() bool { return true }
	t.Cleanup(func() { stdinIsTerminal = old })
	answer := func(line string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "answer")
		if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		os.Stdin = f
		mustRun(t, app, "delete", "alpha-one")
	}
	answer("y no do not delete\n")
	if !exists(alpha.fakeProvider, "alpha-one") {
		t.Fatal("a sentence starting with y deleted the session")
	}
	answer("yes\n")
	if exists(alpha.fakeProvider, "alpha-one") {
		t.Fatal("yes did not delete")
	}
}

func TestDeleteWarnsWhenHistoryIsNotRecorded(t *testing.T) {
	app, alpha, _ := deleteApp(t)
	// A file where the history directory belongs.
	if err := os.MkdirAll(config.CacheDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config.CacheDir(), "history"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out := mustRun(t, app, "delete", "alpha-one", "--provider", "alpha", "--yes", "--json")
	got := deleteStatuses(t, out)["alpha-one"]
	if got.Status != "deleted" || !strings.Contains(got.Warning, "history was not recorded") || exists(alpha.fakeProvider, "alpha-one") {
		t.Fatalf("result = %+v", got)
	}
}

type preflightProvider struct{ deletingProvider }

func (p preflightProvider) PreflightDelete(context.Context, provider.SessionRef) error {
	return provider.Refuse(errors.New("open in another terminal"))
}

func TestDeleteDryRunAsksTheProvider(t *testing.T) {
	alpha := deletingProvider{fakeProvider: newFake(t, "alpha"), fail: map[string]error{}}
	alpha.seed(t, sampleConversation("alpha-one", t.TempDir(), "busy"))
	app := newTestApp(t, preflightProvider{alpha})
	out, err := run(t, app, "delete", "alpha-one", "--dry-run", "--provider", "alpha", "--json")
	wantErr(t, err, "1 of 1")
	if got := deleteStatuses(t, out)["alpha-one"]; got.Status != "refused" {
		t.Fatalf("dry run = %+v, want refused", got)
	}
}
