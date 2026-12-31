package cli

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nxxxsooo/another/internal/mcpserver"
	"github.com/nxxxsooo/another/internal/util"
)

// Agents rename, start and delete sessions while the index is still fresh by
// its clock. Every reading surface must show what the agent shows now.
func TestReadsFollowTheAgentsOwnStore(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	p := newFake(t, "alpha")
	p.seed(t, sampleConversation("one", project, "First name"))
	app := newTestApp(t, p)
	if err := app.ensureIndex(ctx, "", true); err != nil {
		t.Fatal(err)
	}
	server, err := (&mcpserver.Server{
		Registry: app.Registry, Index: app.Index, Version: "test",
		Scope: util.DiscoverProjectScope(ctx, project),
	}).Build()
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	surfaces := []struct {
		name string
		read func(title string) string
	}{
		{"mcp", func(string) string {
			list, err := cs.ListResources(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			var titles []string
			for _, r := range list.Resources {
				titles = append(titles, r.Title)
			}
			return strings.Join(titles, "\n")
		}},
		{"list", func(string) string { return mustRun(t, app, "list", "--all", "--json") }},
		{"list --cached", func(string) string { return mustRun(t, app, "list", "--cached", "--all", "--json") }},
		{"search --cached", func(title string) string {
			return mustRun(t, app, "search", title, "--cached", "--no-wait", "--all", "--json")
		}},
	}
	for i, s := range surfaces {
		renamed := "Renamed for " + strings.Repeat("x", i+1)
		p.seed(t, sampleConversation("one", project, renamed))
		if out := s.read(renamed); !strings.Contains(out, renamed) {
			t.Errorf("%s kept the old title: %s", s.name, out)
		}
		started := "Started for " + strings.Repeat("y", i+1)
		p.seed(t, sampleConversation("two", project, started))
		if out := s.read(started); !strings.Contains(out, started) {
			t.Errorf("%s missed a new session: %s", s.name, out)
		}
		if err := os.Remove(p.path("two")); err != nil {
			t.Fatal(err)
		}
		if out := s.read(started); strings.Contains(out, `"two"`) || strings.Contains(out, started) {
			t.Errorf("%s still lists a deleted session: %s", s.name, out)
		}
	}
}
