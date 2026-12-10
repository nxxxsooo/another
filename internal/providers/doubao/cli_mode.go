package doubao

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
)

var _ provider.SessionCapabilityProvider = (*Provider)(nil)

type exportTurn struct {
	Query    string `json:"query"`
	Response string `json:"response"`
}

// desktopPresent is local-only: it never opens Keychain or the network.
func desktopPresent(root string) bool {
	if _, err := os.Stat(filepath.Join(root, "Local State")); err == nil {
		return true
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && (e.Name() == "Default" || strings.HasPrefix(e.Name(), "Profile ")) && hasCookies(filepath.Join(root, e.Name())) {
			return true
		}
	}
	return false
}

// cliOnly selects the CLI's own login when no desktop profile exists. An
// explicit DOUBAO_PROFILE or any desktop profile keeps the desktop contract,
// so a broken desktop login never silently switches accounts.
func (p *Provider) cliOnly() bool {
	return p.profile == "" && p.cliInstalled() && !desktopPresent(p.profileRoot)
}

func (p *Provider) Capabilities(provider.SessionRef) provider.SessionCapabilities {
	return provider.SessionCapabilities{Rename: true, Delete: true, Archive: !p.cliOnly()}
}

func cliSummary(id string, s cliSession) model.Summary {
	sm := model.Summary{ID: id, Provider: ProviderID, Title: s.Title, Kind: model.SessionKindRoot,
		UpdatedAt: s.UpdatedAt, StoragePath: "doubao://conversation/" + id, ProjectPath: s.CWD}
	if !s.UpdatedAt.IsZero() {
		sm.SourceMtime = s.UpdatedAt.UnixNano()
	}
	return sm
}

func (p *Provider) cliDiscover(ctx context.Context, opts provider.DiscoverOpts) ([]model.Summary, error) {
	sessions, err := p.listCLI(ctx)
	if err != nil {
		return nil, err
	}
	var out []model.Summary
	for id, s := range sessions {
		sm := cliSummary(id, s)
		if opts.ProjectFilter != "" && filepath.Clean(opts.ProjectFilter) != filepath.Clean(sm.ProjectPath) {
			continue
		}
		out = append(out, sm)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	if opts.Limit > 0 && len(out) > opts.Limit {
		out = out[:opts.Limit]
	}
	return out, nil
}

func (p *Provider) cliFind(ctx context.Context, id string) (cliSession, error) {
	if !validID(id) {
		return cliSession{}, provider.ErrNotFound
	}
	sessions, err := p.listCLI(ctx)
	if err != nil {
		return cliSession{}, err
	}
	s, ok := sessions[id]
	if !ok {
		return cliSession{}, provider.ErrNotFound
	}
	return s, nil
}

func (p *Provider) cliLoad(ctx context.Context, ref provider.SessionRef, limit int) (*model.Conversation, error) {
	s, err := p.cliFind(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	turns, err := p.exportCLI(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	var messages []model.Message
	for _, t := range turns {
		if t.Query != "" {
			messages = append(messages, model.Message{Role: model.RoleUser, Content: t.Query})
		}
		if t.Response != "" {
			messages = append(messages, model.Message{Role: model.RoleAssistant, Content: t.Response})
		}
	}
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	sm := cliSummary(ref.ID, s)
	return &model.Conversation{ID: sm.ID, Provider: ProviderID, ProjectPath: sm.ProjectPath, Title: sm.Title, StoragePath: sm.StoragePath,
		UpdatedAt: sm.UpdatedAt, Messages: messages, MessageCount: len(messages)}, nil
}

func (p *Provider) cliRename(ctx context.Context, ref provider.SessionRef, title string) error {
	if _, err := p.cliFind(ctx, ref.ID); err != nil {
		return err
	}
	if err := p.renameCLI(ctx, ref.ID, title); err != nil {
		return err
	}
	updated, err := p.cliFind(ctx, ref.ID)
	if err != nil {
		return fmt.Errorf("%w: Doubao accepted rename but readback failed: %v", provider.ErrPartial, err)
	}
	if updated.Title != strings.TrimSpace(title) {
		return fmt.Errorf("%w: Doubao accepted rename but the current title has not matched yet; refresh before retrying", provider.ErrPartial)
	}
	return nil
}

func (p *Provider) cliDelete(ctx context.Context, ref provider.SessionRef) error {
	if _, err := p.cliFind(ctx, ref.ID); err != nil {
		return err
	}
	return p.deleteCLI(ctx, ref.ID)
}

// runCLI hides native output on failure: it may contain account details.
func runCLI(ctx context.Context, action string, args ...string) ([]byte, error) {
	b, err := exec.CommandContext(ctx, "doubao", args...).Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("doubao %s failed; check CLI login (doubao auth status)", action)
	}
	return b, nil
}

func cliExport(ctx context.Context, id string) ([]exportTurn, error) {
	b, err := runCLI(ctx, "--export", "--export", id)
	if err != nil {
		return nil, err
	}
	return parseCLIExport(string(b))
}

func parseCLIExport(output string) ([]exportTurn, error) {
	// Tolerate log lines before the JSON array, never inside it.
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "[") {
			continue
		}
		var turns []exportTurn
		if json.Unmarshal([]byte(strings.TrimSpace(strings.Join(lines[i:], "\n"))), &turns) == nil {
			return turns, nil
		}
	}
	return nil, fmt.Errorf("invalid doubao --export output")
}

func cliRename(ctx context.Context, id, title string) error {
	_, err := runCLI(ctx, "rename", "rename", id, title)
	return err
}

func cliDelete(ctx context.Context, id string) error {
	_, err := runCLI(ctx, "delete", "delete", id, "--yes")
	return err
}
