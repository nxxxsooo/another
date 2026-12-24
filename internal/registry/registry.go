package registry

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/agy"
	"github.com/nxxxsooo/another/internal/providers/claude"
	"github.com/nxxxsooo/another/internal/providers/codem"
	"github.com/nxxxsooo/another/internal/providers/codex"
	"github.com/nxxxsooo/another/internal/providers/commandcode"
	"github.com/nxxxsooo/another/internal/providers/crush"
	"github.com/nxxxsooo/another/internal/providers/cursor"
	"github.com/nxxxsooo/another/internal/providers/doubao"
	"github.com/nxxxsooo/another/internal/providers/grok"
	"github.com/nxxxsooo/another/internal/providers/hermes"
	"github.com/nxxxsooo/another/internal/providers/omp"
	"github.com/nxxxsooo/another/internal/providers/opencodeunified"
	"github.com/nxxxsooo/another/internal/providers/pi"
	"github.com/nxxxsooo/another/internal/providers/qwen"
)

type Registry struct {
	byID map[string]provider.Provider
	all  []provider.Provider
}

func New() *Registry { return newRegistry(nil) }

func NewEnabled(enabled []string) *Registry {
	allowed := make(map[string]bool, len(enabled))
	for _, id := range enabled {
		allowed[NormalizeID(id)] = true
	}
	reg := newRegistry(allowed)
	reg.preferOrder(enabled)
	return reg
}

// NewOrdered keeps every provider available to setup while putting a saved
// preference first. Providers absent from the preference retain their native
// registry order after the configured entries.
func NewOrdered(preferred []string) *Registry {
	reg := newRegistry(nil)
	reg.preferOrder(preferred)
	return reg
}

// NewWith builds a registry from the given providers in the given order. It
// exists for tests and audit tools that need the CLI, index, and migration
// engine to run against providers they control instead of the ten real ones.
func NewWith(providers ...provider.Provider) *Registry {
	byID := make(map[string]provider.Provider, len(providers))
	all := make([]provider.Provider, 0, len(providers))
	for _, p := range providers {
		if _, dup := byID[p.ID()]; dup {
			continue
		}
		byID[p.ID()] = p
		all = append(all, p)
	}
	return &Registry{byID: byID, all: all}
}

func newRegistry(allowed map[string]bool) *Registry {
	available := []provider.Provider{
		claude.New(),
		codex.New(),
		cursor.New(),
		opencodeunified.New(),
		commandcode.New(),
		codem.New(),
		hermes.New(),
		pi.New(),
		qwen.New(),
		agy.New(),
		crush.New(),
		omp.New(),
		doubao.New(),
		grok.New(),
	}
	providers := make([]provider.Provider, 0, len(available))
	for _, p := range available {
		if allowed == nil || allowed[p.ID()] {
			providers = append(providers, p)
		}
	}
	byID := make(map[string]provider.Provider, len(providers))
	for _, p := range providers {
		byID[p.ID()] = p
	}
	return &Registry{byID: byID, all: providers}
}

func (r *Registry) preferOrder(preferred []string) {
	rank := make(map[string]int, len(preferred))
	for _, raw := range preferred {
		id := NormalizeID(raw)
		if _, exists := rank[id]; exists {
			continue
		}
		rank[id] = len(rank)
	}
	sort.SliceStable(r.all, func(i, j int) bool {
		ri, iPreferred := rank[r.all[i].ID()]
		rj, jPreferred := rank[r.all[j].ID()]
		if iPreferred != jPreferred {
			return iPreferred
		}
		return iPreferred && ri < rj
	})
}

func (r *Registry) All() []provider.Provider {
	out := make([]provider.Provider, len(r.all))
	copy(out, r.all)
	return out
}

func (r *Registry) Get(id string) (provider.Provider, error) {
	id = NormalizeID(id)
	p, ok := r.byID[id]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", id)
	}
	return p, nil
}

func (r *Registry) Installed() []provider.Provider {
	var out []provider.Provider
	for _, p := range r.all {
		if p.Installed() {
			out = append(out, p)
		}
	}
	return out
}

func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.all))
	for _, p := range r.all {
		ids = append(ids, p.ID())
	}
	sort.Strings(ids)
	return ids
}

// DisplayName returns the human-readable provider name for an ID.
func CLICommand(id string) string {
	commands := map[string]string{
		"claude-code": "claude",
		"codex":       "codex",
		"cursor":      "cursor-agent",
		"opencode":    "opencode",
		"opencode2":   "opencode",
		"commandcode": "commandcode",
		"codem":       "codem",
		"hermes":      "hermes",
		"pi":          "pi",
		"qwen":        "qwen",
		"agy":         "agy",
		"crush":       "crush",
		"omp":         "omp",
		"doubao":      "doubao",
		"grok":        "grok",
	}
	return commands[NormalizeID(id)]
}

func CLIAvailable(id string) bool {
	command := CLICommand(id)
	if command == "" {
		return false
	}
	_, err := exec.LookPath(command)
	return err == nil
}

// compatibilityAdapters are the agents another keeps working but does not put
// through an end-to-end maintainer pass on every release. They are real
// providers, not deprecated ones; the tier only decides how prominently setup
// offers them, so a list of ten does not bury the six that are tested.
//
// The map is empty for now: setup offers every listed agent in one flat list
// and the fold it drives stays dormant. Put an agent back here to fold it.
var compatibilityAdapters = map[string]bool{}

// IsCompatibilityAdapter reports whether an agent belongs to the second tier.
func IsCompatibilityAdapter(id string) bool { return compatibilityAdapters[NormalizeID(id)] }

// hiddenFromSetup are the agents setup no longer offers. Their providers stay
// registered — a saved configuration that already enables one keeps working
// and still shows the row so it can be turned off — but a fresh run does not
// list them.
var hiddenFromSetup = map[string]bool{
	"cursor": true, "commandcode": true, "hermes": true,
}

// HiddenFromSetup reports whether setup leaves an agent off the page unless it
// is already enabled.
func HiddenFromSetup(id string) bool { return hiddenFromSetup[NormalizeID(id)] }

func DisplayName(reg *Registry, id string) string {
	id = NormalizeID(id)
	if p, err := reg.Get(id); err == nil {
		return p.DisplayName()
	}
	return id
}

func NormalizeID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	replacements := map[string]string{
		"claude": "claude-code", "claude_code": "claude-code", "claude-code": "claude-code",
		"codex":  "codex",
		"cursor": "cursor", "cursor-agent": "cursor",
		"opencode": "opencode", "open-code": "opencode",
		"opencode2": "opencode", "open-code-2": "opencode", "o2": "opencode",
		"commandcode": "commandcode", "command-code": "commandcode",
		"codem": "codem", "code-m": "codem", "lark-codem": "codem", "feishu-codem": "codem",
		"hermes": "hermes", "hermes-agent": "hermes",
		"pi": "pi", "pi-coding-agent": "pi",
		"qwen": "qwen", "qwen-code": "qwen", "qwencode": "qwen",
		"agy": "agy", "antigravity": "agy", "antigravity-cli": "agy", "antigravity_cli": "agy",
		"crush": "crush",
		"omp":   "omp", "oh-my-pi": "omp",
		"grok": "grok", "grok-build": "grok", "grokbuild": "grok", "xai": "grok",
	}
	if v, ok := replacements[id]; ok {
		return v
	}
	return id
}
