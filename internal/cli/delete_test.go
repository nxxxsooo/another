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
	out := mustRun(t, app, "delete", "alpha-one", "alpha-two", "alpha-one", "--yes", "--json")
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
	out := mustRun(t, app, "delete", "alpha-one", "--dry-run")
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
	alpha.fail["alpha-two"] = provider.Active(errors.New("open elsewhere"))
	out, err := run(t, app, "delete", "alpha-one", "alpha-two", "beta-one", "--yes", "--json")
	wantErr(t, err, "3 of 3")
	got := deleteStatuses(t, out)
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
