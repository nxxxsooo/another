package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/integrations"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/util"
)

// seededApp returns an app with two providers: alpha holds two sessions, one of
// them in a directory that no longer exists; beta is empty and installed, so it
// can receive migrations.
func seededApp(t *testing.T) (*App, *fakeProvider, *fakeProvider, string) {
	t.Helper()
	alpha, beta := newFake(t, "alpha"), newFake(t, "beta")
	project := t.TempDir()
	gone := filepath.Join(t.TempDir(), "renamed-away")
	alpha.seed(t, sampleConversation("alpha-one", project, "Stripe webhook retry"))
	notes := sampleConversation("alpha-two", gone, "Old project notes")
	notes.Messages = []model.Message{
		{Role: model.RoleUser, Content: "where did the wiki export land", Timestamp: seedCreated},
		{Role: model.RoleAssistant, Content: "under docs/legacy, next to the old runbook", Timestamp: seedCreated.Add(time.Minute)},
	}
	alpha.seed(t, notes)
	app := newTestApp(t, alpha, beta)
	return app, alpha, beta, gone
}

func TestListPrintsIndexedSessions(t *testing.T) {
	app, _, _, _ := seededApp(t)
	out := mustRun(t, app, "list", "--all")
	wantContains(t, out, "PROVIDER", "TITLE", "Stripe webhook retry", "Old project notes", "Fake alpha")

	out = mustRun(t, app, "list", "--all", "--json", "--provider", "alpha")
	var items []model.Summary
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d", len(items))
	}

	out = mustRun(t, app, "list", "--all", "--limit", "1", "--json")
	items = nil
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) != 1 {
		t.Fatalf("limit: %d items, %v", len(items), err)
	}

	out = mustRun(t, app, "list", "--project", "renamed-away")
	if strings.Contains(out, "Stripe webhook retry") || !strings.Contains(out, "Old project notes") {
		t.Fatalf("project filter leaked:\n%s", out)
	}
}

func TestShowPrintsMessages(t *testing.T) {
	app, _, _, _ := seededApp(t)
	out := mustRun(t, app, "show", "alpha-one", "--all")
	wantContains(t, out, "Session alpha-one (alpha)", "Messages: 3", "[user]", "stripe webhook", "[assistant]")
	out = mustRun(t, app, "show", "alpha-two", "--all")
	wantContains(t, out, "Messages: 2", "wiki export")

	out = mustRun(t, app, "show", "alpha-one", "--all", "--limit", "1", "--raw")
	if strings.Contains(out, "stripe webhook") || !strings.Contains(out, "ship it") {
		t.Fatalf("--limit 1 should keep only the last message:\n%s", out)
	}

	_, err := run(t, app, "show", "nope")
	wantErr(t, err, "not found")
}

func TestSearchFindsMessageText(t *testing.T) {
	app, _, _, _ := seededApp(t)
	out := mustRun(t, app, "search", "idempotent", "--all", "--json")
	var res struct {
		Results []struct {
			Session model.Summary `json:"session"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(res.Results) != 1 || res.Results[0].Session.ID != "alpha-one" {
		t.Fatalf("results = %+v", res.Results)
	}
	out = mustRun(t, app, "search", "webhook", "--all", "--no-wait")
	wantContains(t, out, "TITLE / SNIPPET", "Stripe webhook retry")
}

// list, search, and show read the directory they run in the way the browser
// does: the project and everything below it, never a sibling that merely shares
// its name prefix, and nothing from elsewhere until --all says so.
func TestCLIDefaultsToCurrentProject(t *testing.T) {
	alpha, beta := newFake(t, "alpha"), newFake(t, "beta")
	base := t.TempDir()
	project := filepath.Join(base, "repo")
	child := filepath.Join(project, "internal", "cli")
	sibling := filepath.Join(base, "repo-old")
	for _, dir := range []string{child, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	alpha.seed(t, sampleConversation("here", project, "Here webhook"))
	beta.seed(t, sampleConversation("below", child, "Below webhook"))
	alpha.seed(t, sampleConversation("sibling", sibling, "Sibling webhook"))
	beta.seed(t, sampleConversation("elsewhere", t.TempDir(), "Elsewhere webhook"))
	app := newTestApp(t, alpha, beta)
	t.Chdir(project)

	ids := func(args ...string) []string {
		t.Helper()
		var items []model.Summary
		if err := json.Unmarshal([]byte(mustRun(t, app, append([]string{"list", "--json"}, args...)...)), &items); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range items {
			out = append(out, s.ID)
		}
		sort.Strings(out)
		return out
	}
	if got := ids(); strings.Join(got, ",") != "below,here" {
		t.Fatalf("default list = %v, want [below here]", got)
	}
	if got := ids("--all"); len(got) != 4 {
		t.Fatalf("--all list = %v, want all four", got)
	}
	if got := ids("--project", "repo-old"); strings.Join(got, ",") != "sibling" {
		t.Fatalf("--project list = %v, want [sibling]", got)
	}

	out := mustRun(t, app, "search", "webhook")
	wantContains(t, out, "Here webhook", "Below webhook")
	if strings.Contains(out, "Sibling webhook") || strings.Contains(out, "Elsewhere webhook") {
		t.Fatalf("search leaked outside the project:\n%s", out)
	}
	out = mustRun(t, app, "search", "webhook", "--all")
	wantContains(t, out, "Sibling webhook", "Elsewhere webhook")

	mustRun(t, app, "show", "below")
	_, err := run(t, app, "show", "sibling")
	wantErr(t, err, "outside this project; pass --all")
	wantContains(t, mustRun(t, app, "show", "sibling", "--all"), "Session sibling (alpha)")
}

func TestContextPrintsBoundedMarkdownInScope(t *testing.T) {
	alpha := newFake(t, "alpha")
	project, elsewhere := t.TempDir(), t.TempDir()
	long := sampleConversation("long", project, "Long webhook session")
	long.Messages = nil
	for i := 0; i < 30; i++ {
		role := model.RoleUser
		if i%2 == 1 {
			role = model.RoleAssistant
		}
		long.Messages = append(long.Messages, model.Message{Role: role, Content: fmt.Sprintf("turn-%02d\nsecond line", i+1)})
	}
	alpha.seed(t, long)
	alpha.seed(t, sampleConversation("away", elsewhere, "Away session"))
	app := newTestApp(t, alpha)
	t.Chdir(project)

	out := mustRun(t, app, "context", "long")
	wantContains(t, out, "# Long webhook session", "- Agent: Fake alpha (`alpha`)", "turn-01\nsecond line", "turn-30", "*… 21 turns omitted …*", "- Turns: 30, 9 shown")
	if strings.Contains(out, "turn-04\n") {
		t.Fatalf("middle turn leaked into the bounded view:\n%s", out)
	}
	_, err := run(t, app, "context", "away")
	wantErr(t, err, "outside this project; pass --all")
	wantContains(t, mustRun(t, app, "context", "away", "--all"), "# Away session")
}

func TestExportMarkdownWritesTheWholeTranscript(t *testing.T) {
	app, _, _, _ := seededApp(t)
	file := filepath.Join(t.TempDir(), "s.md")
	mustRun(t, app, "export", "alpha-one", "--format", "markdown", "-o", file)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, string(data), "# Stripe webhook retry", "- Turns: 3", "## 1 · User", "the stripe webhook retries forever", "## 3 · User", "ship it")
	if strings.Contains(string(data), "Excerpt") {
		t.Fatalf("a full export is not an excerpt:\n%s", data)
	}

	out := mustRun(t, app, "export", "alpha-one", "--format", "markdown", "-o", "-")
	wantContains(t, out, "# Stripe webhook retry", "ship it")

	_, err = run(t, app, "export", "alpha-one", "--format", "html")
	wantErr(t, err, `unknown format "html"`)
}

func TestMigrateResumeAndDedup(t *testing.T) {
	app, _, beta, _ := seededApp(t)

	_, err := run(t, app, "resume", "alpha-one", "--to", "beta")
	wantErr(t, err, "not migrated to beta yet")

	_, err = run(t, app, "migrate", "alpha-one", "--to", "beta")
	wantErr(t, err, "confirmation requires a terminal")

	out := mustRun(t, app, "migrate", "alpha-two", "--to", "beta", "--dry-run")
	wantContains(t, out, "Dry run OK: would write to", "Context: auto")
	if beta.writes != 1 {
		t.Fatalf("dry run should reserve an id without writing a file; writes = %d", beta.writes)
	}
	if entries, _ := os.ReadDir(beta.root); len(entries) != 0 {
		t.Fatalf("dry run wrote %d files", len(entries))
	}

	out = mustRun(t, app, "migrate", "alpha-one", "--to", "beta", "--yes")
	wantContains(t, out, "✅ Migrated to Fake beta", "Resume:  beta --resume beta-w2", "3 source → 3 cleaned → 3 migrated")
	if entries, _ := os.ReadDir(beta.root); len(entries) != 1 {
		t.Fatalf("beta has %d files after migration", len(entries))
	}

	out = mustRun(t, app, "migrate", "alpha-one", "--to", "beta", "--yes")
	wantContains(t, out, "Already migrated to Fake beta")
	if entries, _ := os.ReadDir(beta.root); len(entries) != 1 {
		t.Fatalf("a second migration must not write again; beta has %d files", len(entries))
	}

	out = mustRun(t, app, "resume", "alpha-one", "--to", "beta")
	if strings.TrimSpace(out) != "beta --resume beta-w2" {
		t.Fatalf("resume = %q", out)
	}

	out = mustRun(t, app, "migrate", "alpha-one", "--to", "beta", "--dry-run")
	wantContains(t, out, "Dry run OK: already migrated to Fake beta")
}

func TestRootShortcutMigrates(t *testing.T) {
	app, _, beta, _ := seededApp(t)
	out := mustRun(t, app, "alpha-two", "--to", "beta", "--yes", "--context", "full")
	wantContains(t, out, "✅ Migrated to Fake beta", "Context: full")
	if entries, _ := os.ReadDir(beta.root); len(entries) != 1 {
		t.Fatalf("beta has %d files", len(entries))
	}
	_, err := run(t, app, "--migrate")
	wantErr(t, err, "guided migration requires a terminal")
}

func TestExportAndImportRoundTrip(t *testing.T) {
	app, _, beta, _ := seededApp(t)
	file := filepath.Join(t.TempDir(), "session.another.json")
	mustRun(t, app, "export", "alpha-one", "-o", file)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var conv model.Conversation
	if err := json.Unmarshal(data, &conv); err != nil || len(conv.Messages) != 3 {
		t.Fatalf("export: %v, %d messages", err, len(conv.Messages))
	}

	_, err = run(t, app, "import", file)
	wantErr(t, err, "--to is required")

	out := mustRun(t, app, "import", file, "--to", "beta")
	wantContains(t, out, "cancelled")

	out = mustRun(t, app, "import", file, "--to", "beta", "--dry-run")
	wantContains(t, out, "Dry run OK: would write to")

	out = mustRun(t, app, "import", file, "--to", "beta", "--yes")
	wantContains(t, out, "✅ Imported to Fake beta", "Resume:  beta --resume")
	if entries, _ := os.ReadDir(beta.root); len(entries) != 1 {
		t.Fatalf("beta has %d files", len(entries))
	}

	out = mustRun(t, app, "import", file, "--to", "beta", "--yes")
	wantContains(t, out, "Already imported to Fake beta")
	out = mustRun(t, app, "import", file, "--to", "beta", "--dry-run")
	wantContains(t, out, "Dry run OK: already exists at")

	_, err = run(t, app, "import", filepath.Join(t.TempDir(), "missing.json"), "--to", "beta", "--yes")
	if err == nil {
		t.Fatal("importing a missing file succeeded")
	}
}

func TestRenameWritesTheProviderAndRefreshesTheIndex(t *testing.T) {
	app, alpha, _, _ := seededApp(t)
	out := mustRun(t, app, "rename", "alpha-one", "--title", "0901|Fix|Stripe retries", "--dry-run")
	wantContains(t, out, `Dry run OK: would rename alpha-one to "0901|Fix|Stripe retries"`)
	if len(alpha.renamed) != 0 {
		t.Fatal("dry run renamed")
	}

	out = mustRun(t, app, "rename", "alpha-one", "--title", "0901|Fix|Stripe retries", "--from", "alpha")
	wantContains(t, out, "✅ Renamed alpha-one to 0901|Fix|Stripe retries")
	if alpha.renamed["alpha-one"] != "0901|Fix|Stripe retries" {
		t.Fatalf("provider title = %q", alpha.renamed["alpha-one"])
	}
	out = mustRun(t, app, "list", "--all", "--provider", "alpha")
	wantContains(t, out, "0901|Fix|Stripe retries")

	_, err := run(t, app, "rename", "alpha-one", "--auto")
	wantErr(t, err, "no title agent configured")

	t.Setenv("PI_SESSION_ID", "alpha-two")
	_, err = run(t, app, "rename", "alpha-two", "--title", "x")
	wantErr(t, err, "refusing to rename alpha-two")
}

func TestRenameAndRelocateRefuseProvidersWithoutTheContract(t *testing.T) {
	bare := newFake(t, "bare")
	bare.seed(t, sampleConversation("bare-one", t.TempDir(), "Plain"))
	app := newTestApp(t, bareProvider{f: bare})
	_, err := run(t, app, "rename", "bare-one", "--title", "x")
	wantErr(t, err, "Fake bare does not support rename")
	_, err = run(t, app, "relocate", "bare-one", "--to-dir", t.TempDir(), "--yes")
	wantErr(t, err, "Fake bare does not support relocating sessions")
}

func TestRelocateForksMovesAndDryRuns(t *testing.T) {
	app, alpha, _, _ := seededApp(t)
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	_, err = run(t, app, "relocate", "alpha-one", "--to-dir", target)
	wantErr(t, err, "confirmation requires a terminal")

	out := mustRun(t, app, "relocate", "alpha-one", "--to-dir", target, "--dry-run")
	wantContains(t, out, "Dry run OK: would move alpha-one to "+target)
	if entries, _ := os.ReadDir(alpha.root); len(entries) != 2 {
		t.Fatalf("dry run changed the store: %d files", len(entries))
	}

	out = mustRun(t, app, "relocate", "alpha-one", "--to-dir", target, "--fork", "--yes")
	wantContains(t, out, "✅ Forked alpha-one into "+target+" as alpha-one-fork", "Source session alpha-one is unchanged", "Resume: alpha --resume alpha-one-fork")
	if entries, _ := os.ReadDir(alpha.root); len(entries) != 3 {
		t.Fatalf("fork should add one file: %d", len(entries))
	}

	out = mustRun(t, app, "relocate", "alpha-two", "--to-dir", target, "--move", "--yes")
	wantContains(t, out, "✅ Moved alpha-two to "+target)
	conv, err := alpha.read("alpha-two")
	if err != nil || conv.ProjectPath != target {
		t.Fatalf("moved project = %q, %v", conv.ProjectPath, err)
	}
	out = mustRun(t, app, "paths")
	wantContains(t, out, "Every indexed directory still exists.")
}

// --create makes the target on the way in, so a session can be carried into a
// worktree that does not exist yet.
func TestRelocateCreatesTargetOnRequest(t *testing.T) {
	app, alpha, _, _ := seededApp(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "fresh", "worktree")
	out := mustRun(t, app, "relocate", "alpha-two", "--to-dir", target, "--move", "--create", "--yes")
	wantContains(t, out, "✅ Moved alpha-two to "+target)
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		t.Fatalf("target not created: %v", err)
	}
	conv, err := alpha.read("alpha-two")
	if err != nil || conv.ProjectPath != target {
		t.Fatalf("moved project = %q, %v", conv.ProjectPath, err)
	}
}

// A dry run writes nothing, and a directory is something.
func TestRelocateDryRunDoesNotCreateTheTarget(t *testing.T) {
	app, _, _, _ := seededApp(t)
	target := filepath.Join(t.TempDir(), "fresh")
	out := mustRun(t, app, "relocate", "alpha-two", "--to-dir", target, "--create", "--dry-run")
	wantContains(t, out, "would create "+target, "Dry run OK: would move alpha-two")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("dry run created the target: %v", err)
	}
}

// Several IDs relocate in one call. Each gets its own result line; a failure
// does not stop the rest and the command exits non-zero at the end.
func TestRelocateManySessionsReportsEachAndContinuesPastFailures(t *testing.T) {
	app, alpha, _, _ := seededApp(t)
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out, err := run(t, app, "relocate", "alpha-one", "no-such", "alpha-two", "--to-dir", target, "--move", "--yes")
	wantErr(t, err, "1 of 3 sessions failed")
	wantContains(t, out, "✅ Moved alpha-one to "+target, "✅ Moved alpha-two to "+target, "❌ no-such:")
	for _, id := range []string{"alpha-one", "alpha-two"} {
		conv, err := alpha.read(id)
		if err != nil || conv.ProjectPath != target {
			t.Fatalf("%s project = %q, %v", id, conv.ProjectPath, err)
		}
	}

	out = mustRun(t, app, "relocate", "alpha-one", "alpha-two", "--to-dir", t.TempDir(), "--dry-run")
	wantContains(t, out, "Dry run OK: would move alpha-one", "Dry run OK: would move alpha-two")
}

func TestIndexStatusUpdateAndRebuild(t *testing.T) {
	app, _, _, _ := seededApp(t)
	out := mustRun(t, app, "index", "update")
	wantContains(t, out, "Updated 2 sessions", "Content indexed: 2 ready, 0 error")
	out = mustRun(t, app, "index", "status")
	wantContains(t, out, "Last update:", "Attribution rule:", "alpha: 2", "Content: ready=2 pending=0 error=0")
	out = mustRun(t, app, "index", "rebuild", "--metadata-only")
	wantContains(t, out, "Indexed 2 sessions")
	if strings.Contains(out, "Content indexed") {
		t.Fatalf("--metadata-only still indexed content:\n%s", out)
	}
	out = mustRun(t, app, "index", "rebuild", "--provider", "beta")
	wantContains(t, out, "Indexed 0 sessions")
}

func TestProvidersAndDoctor(t *testing.T) {
	app, alpha, _, _ := seededApp(t)
	out := mustRun(t, app, "providers")
	wantContains(t, out, "alpha", "data=ready", "cli=n/a", "sessions=2", "Fake alpha", "beta", "sessions=0")
	out = mustRun(t, app, "providers", "doctor")
	wantContains(t, out, "alpha", "sessions: "+alpha.root)
	if availability(false) != "missing" {
		t.Fatal("availability(false)")
	}
}

func TestPathsReportsLinksAndUnlinks(t *testing.T) {
	app, _, _, gone := seededApp(t)
	// paths reports on what is indexed and does not scan on its own.
	mustRun(t, app, "index", "update", "--metadata-only")
	out := mustRun(t, app, "paths")
	wantContains(t, out, "Directories that no longer exist: 1", gone, "1 session(s) from alpha")

	_, err := run(t, app, "paths", "link", gone, filepath.Join(t.TempDir(), "nope"))
	wantErr(t, err, "does not exist")
	_, err = run(t, app, "paths", "link", gone, gone)
	wantErr(t, err, "already where the sessions point")

	newHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out = mustRun(t, app, "paths", "link", gone, newHome)
	wantContains(t, out, "Linked", "1 session(s) now belong to")
	settings, err := config.LoadSettings()
	// The link command stores the normalized directory, which on Windows is
	// the EvalSymlinks result without the \\?\ volume prefix.
	if err != nil || len(settings.PathAliases) != 1 || settings.PathAliases[0].To != util.NormalizeProjectPath(newHome) {
		t.Fatalf("saved aliases = %+v, %v", settings.PathAliases, err)
	}
	out = mustRun(t, app, "paths")
	wantContains(t, out, "Active aliases:", "Every indexed directory still exists.")

	out = mustRun(t, app, "list", "--project", filepath.Base(newHome))
	wantContains(t, out, "Old project notes")

	out = mustRun(t, app, "paths", "unlink", gone)
	wantContains(t, out, "Unlinked")
	_, err = run(t, app, "paths", "unlink", gone)
	wantErr(t, err, "no alias for")
	out = mustRun(t, app, "paths")
	wantContains(t, out, "Directories that no longer exist: 1")
}

func TestIntegrationsInstallStatusRemove(t *testing.T) {
	app := newTestApp(t, newFake(t, "alpha"))
	dir := t.TempDir()
	out := mustRun(t, app, "integrations", "status", "opencode2", "--config-dir", dir)
	wantContains(t, out, "not installed", "files:")

	out = mustRun(t, app, "integrations", "install", "opencode2", "--config-dir", dir)
	wantContains(t, out, "Installed", "installed (another dev)")
	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.OpenCode2TitlePolicy {
		t.Fatalf("install did not record consent: %+v, %v", settings.Integrations, err)
	}
	out = mustRun(t, app, "integrations", "status", "opencode2", "--config-dir", dir)
	wantContains(t, out, "installed (another dev)")

	out = mustRun(t, app, "integrations", "remove", "opencode2", "--config-dir", dir)
	wantContains(t, out, "Removed")
	settings, _ = config.LoadSettings()
	if settings.Integrations.OpenCode2TitlePolicy {
		t.Fatal("remove left consent recorded")
	}
	out = mustRun(t, app, "integrations", "remove", "opencode2", "--config-dir", dir)
	wantContains(t, out, "Nothing installed at")
}

// Recall adapters live beside the title adapters under --kind recall: the same
// agent can have one of each, and naming the agent alone means its title
// adapter, as it always did.
func TestIntegrationsRecallKind(t *testing.T) {
	app := newTestApp(t, newFake(t, "alpha"))
	dir := t.TempDir()

	out := mustRun(t, app, "integrations", "install", "opencode", "--kind", "recall", "--config-dir", dir)
	wantContains(t, out, "Installed", "opencode-recall", "installed", `MCP server "another"`)
	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.OpenCodeRecall || settings.Integrations.OpenCode2TitlePolicy {
		t.Fatalf("consent = %+v, %v", settings.Integrations, err)
	}
	if !integrations.OpenCodeRecallStatus(dir).State.Installed() {
		t.Fatal("the MCP server was not added where OpenCode reads it")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "opencode.json")); !strings.Contains(string(data), `"mcp"`) {
		t.Fatalf("config = %s", data)
	}

	out = mustRun(t, app, "integrations", "remove", "opencode", "--kind", "recall", "--config-dir", dir)
	wantContains(t, out, "Removed")
	if integrations.OpenCodeRecallStatus(dir).State.Installed() {
		t.Fatal("remove left the MCP server registered")
	}

	_, err = run(t, app, "integrations", "status", integrations.ClaudeCode, "--kind", "recall")
	wantErr(t, err, `no recall adapter for "claude-code-title-policy"`)
	_, err = run(t, app, "integrations", "status", "--kind", "skills")
	wantErr(t, err, `unknown --kind "skills"`)
}

func TestClaudeTitleIntegrationUsesLiveSettings(t *testing.T) {
	app := newTestApp(t, newFake(t, "claude-code"))
	dir := filepath.Join(t.TempDir(), ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	id := integrations.ClaudeCode
	wantContains(t, mustRun(t, app, "integrations", "status", id), id, "not installed")
	wantContains(t, mustRun(t, app, "integrations", "install", id), id, "installed")
	wantContains(t, mustRun(t, app, "providers", "doctor"), "title adapter: installed")
	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.ClaudeCodeTitlePolicy || settings.Integrations.ClaudeCodeRecall {
		t.Fatalf("consent = %+v, %v", settings.Integrations, err)
	}
	if err := os.Remove(filepath.Join(dir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	wantContains(t, mustRun(t, app, "integrations", "status", id), id, "not installed")
	wantContains(t, mustRun(t, app, "providers", "doctor"), "title adapter: not installed")
	wantContains(t, mustRun(t, app, "integrations", "install", "claude-code"), id, "installed")
	wantContains(t, mustRun(t, app, "integrations", "remove", id), "Removed")
	wantContains(t, mustRun(t, app, "integrations", "status", id), id, "not installed")
	settings, err = config.LoadSettings()
	if err != nil || settings.Integrations.ClaudeCodeTitlePolicy {
		t.Fatalf("consent after remove = %+v, %v", settings.Integrations, err)
	}
}

// Each adapter is installed, recorded, and removed on its own: consent to one
// agent's configuration directory is not consent to another's.
func TestIntegrationsTakeOneAdapterAtATime(t *testing.T) {
	app := newTestApp(t, newFake(t, "alpha"))
	dir := t.TempDir()
	t.Setenv(integrations.PiConfigDirEnv, dir)

	out := mustRun(t, app, "integrations", "install", "pi")
	wantContains(t, out, "Installed", "pi-title-policy")
	settings, err := config.LoadSettings()
	if err != nil || !settings.Integrations.PiTitlePolicy {
		t.Fatalf("install did not record consent: %+v, %v", settings.Integrations, err)
	}
	if settings.Integrations.OpenCode2TitlePolicy {
		t.Fatal("installing Pi's extension consented to OpenCode 2's directory")
	}
	if !integrations.PiStatus(dir).State.Installed() {
		t.Fatal("the extension was not written where Pi reads it")
	}

	out = mustRun(t, app, "integrations", "remove", "pi")
	wantContains(t, out, "Removed")
	settings, _ = config.LoadSettings()
	if settings.Integrations.PiTitlePolicy {
		t.Fatal("remove left consent recorded")
	}

	t.Setenv(integrations.QwenConfigDirEnv, dir)
	out = mustRun(t, app, "integrations", "install", "qwen")
	wantContains(t, out, "Installed", "qwen-title-policy")
	settings, err = config.LoadSettings()
	if err != nil || !settings.Integrations.QwenTitlePolicy {
		t.Fatalf("install did not record consent: %+v, %v", settings.Integrations, err)
	}
	if !integrations.QwenStatus(dir).State.Installed() {
		t.Fatal("the hook was not written where Qwen reads it")
	}

	out = mustRun(t, app, "integrations", "remove", "qwen")
	wantContains(t, out, "Removed")
	settings, _ = config.LoadSettings()
	if settings.Integrations.QwenTitlePolicy {
		t.Fatal("remove left consent recorded")
	}

	// A directory belongs to one agent, so it cannot be handed to a run that
	// covers every adapter.
	_, err = run(t, app, "integrations", "install", "--config-dir", dir)
	wantErr(t, err, "--config-dir needs one agent")
	_, err = run(t, app, "integrations", "status", "nope")
	wantErr(t, err, "invalid argument")
}

func TestApplyIntegrationsFollowsTheRecordedAnswer(t *testing.T) {
	newTestApp(t, newFake(t, "alpha"))
	dir := t.TempDir()
	resolvers := map[string]func() integrations.Status{
		integrations.OpenCode2: func() integrations.Status { return integrations.OpenCode2Status(dir) },
	}
	out := captureStdout(t, func() {
		applyIntegrations(config.Settings{}, resolvers)
	})
	if out != "" {
		t.Fatalf("no consent and nothing installed should print nothing, got %q", out)
	}
	consent := config.Settings{}
	consent.Integrations.OpenCode2TitlePolicy = true
	out = captureStdout(t, func() {
		applyIntegrations(consent, resolvers)
	})
	wantContains(t, out, "OpenCode title plugin:")
	if !integrations.OpenCode2Status(dir).State.Installed() {
		t.Fatal("consent did not install the plugin")
	}
	out = captureStdout(t, func() {
		applyIntegrations(config.Settings{}, resolvers)
	})
	wantContains(t, out, "still installed; remove it with 'another integrations remove opencode'")
	for _, state := range []integrations.State{integrations.StateCurrent, integrations.StateOutdated, integrations.StateModified, integrations.StateAdoptable, integrations.StateForeign, integrations.StateMissing} {
		if integrationStateText(integrations.Status{State: state, Version: "1.0"}) == "" {
			t.Fatalf("no text for %s", state)
		}
	}
	if versionText("") != "unknown version" {
		t.Fatal("versionText")
	}
	// An adapter with no manifest has no version to report — the agy hook is
	// a group in a shared file — and "installed (unknown version)" is noise
	// for exactly that case.
	if got := integrationStateText(integrations.Status{State: integrations.StateCurrent}); got != "installed" {
		t.Fatalf("state text without a version = %q, want bare installed", got)
	}
}

func TestSetupRequiresATerminal(t *testing.T) {
	app := newTestApp(t, newFake(t, "alpha"))
	_, err := run(t, app, "setup")
	wantErr(t, err, "setup requires an interactive terminal")
	_, err = run(t, app, "migrate")
	wantErr(t, err, "guided migration requires a terminal")
	_, err = run(t, app, "migrate", "alpha-one")
	wantErr(t, err, "--to is required when stdin is not a terminal")
}
