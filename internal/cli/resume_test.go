package cli

import (
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
)

// cdProvider renders the directory, as the real providers do.
type cdProvider struct{ *fakeProvider }

func (p cdProvider) ResumeCommand(r provider.WriteResult) string {
	return "cd " + r.ProjectPath + " && " + p.fakeProvider.ResumeCommand(r)
}

// A dedup hit carries only an ID and a storage path, so the directory has to
// come back from the session itself.
func TestResumeOfAnExistingMigrationEntersItsProject(t *testing.T) {
	alpha, beta := newFake(t, "alpha"), newFake(t, "beta")
	alpha.seed(t, sampleConversation("alpha-one", "/work/source", "One"))
	app := newTestApp(t, alpha, cdProvider{beta})
	mustRun(t, app, "migrate", "alpha-one", "--to", "beta", "--project", "/work/target", "--yes")
	out := mustRun(t, app, "resume", "alpha-one", "--to", "beta")
	if got := strings.TrimSpace(out); got != "cd /work/target && beta --resume beta-w1" {
		t.Fatalf("resume = %q", got)
	}
}
