package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const SettingsVersion = 1

type Settings struct {
	Version          int      `json:"version"`
	EnabledProviders []string `json:"enabled_providers"`
	// TitleModel is the agent CLI another asks for title suggestions. It is
	// absent until a person picks one, and absent means the feature is off:
	// another never calls a model on its own initiative.
	TitleModel *TitleModel `json:"title_model,omitempty"`
	// TitlePolicy is shared with native-client adapters such as OpenCode 2
	// and Pi. It remains available even when another's suggestion model is
	// disabled. Missing language means the new default, auto.
	TitlePolicy TitlePolicy `json:"title_policy,omitempty"`
	// UI is how another speaks to the person running it, which is a
	// different question from what language it writes titles in. A config
	// written before this existed has no ui at all, and that means auto.
	UI UI `json:"ui,omitempty"`
	// Integrations records which adapters another may install into another
	// agent's own configuration. Writing into someone else's config
	// directory needs consent that outlives the run that gave it, so the
	// answer is stored rather than asked again on every upgrade. Absent
	// means no, which is what a person who has never been asked expects.
	Integrations Integrations `json:"integrations,omitempty"`
	// PathAliases follow a project that moved. Agents record the directory
	// they ran in, so renaming or relocating a project strands every earlier
	// session at a path that no longer exists. Each alias is a person's
	// decision, never a guess another made on its own.
	PathAliases []PathAlias `json:"path_aliases,omitempty"`
}

// Integrations is one flag per adapter another can install. The flag is
// permission and intent, not state: whether the files are actually in place,
// current, or edited is read from the agent's configuration directory.
type Integrations struct {
	OpenCode2TitlePolicy  bool `json:"opencode2_title_policy,omitempty"`
	PiTitlePolicy         bool `json:"pi_title_policy,omitempty"`
	AgyTitlePolicy        bool `json:"agy_title_policy,omitempty"`
	QwenTitlePolicy       bool `json:"qwen_title_policy,omitempty"`
	ClaudeCodeTitlePolicy bool `json:"claude_code_title_policy,omitempty"`
	CrushTitlePolicy      bool `json:"crush_title_policy,omitempty"`
	OMPTitlePolicy        bool `json:"omp_title_policy,omitempty"`
	GrokTitlePolicy       bool `json:"grok_title_policy,omitempty"`
	// Recall adapters register another's MCP server with an agent.
	ClaudeCodeRecall bool `json:"claude_code_recall,omitempty"`
	OpenCodeRecall   bool `json:"opencode_recall,omitempty"`
	QwenRecall       bool `json:"qwen_recall,omitempty"`
}

// PathAlias redirects sessions recorded under From to where that project lives
// now. It matches From itself and anything below it, on path-segment
// boundaries, so /a/Projects/fit never captures /a/Projects/fitx.
type PathAlias struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type TitlePolicy struct {
	Language     string `json:"language,omitempty"`
	DoubaoEvents bool   `json:"doubao_events,omitempty"`
	// DoubaoEnabledAt is the consent cutoff (Unix seconds): existing unmarked
	// conversations are never adopted or renamed by a newly enabled policy.
	DoubaoEnabledAt int64 `json:"doubao_enabled_at,omitempty"`
}

// UI collects preferences about another's own screens rather than the content
// it produces. Language is "en", "zh", or "auto" to follow the terminal's
// locale; absent means auto.
type UI struct {
	Language string `json:"language,omitempty"`
	// InputSource sets macOS TUI input-source switching: "auto" (the
	// default) or "off".
	InputSource string `json:"input_source,omitempty"`
	// Theme is "light", "dark", or "auto" to follow the background the
	// terminal reports; absent means auto. It exists for terminals that do
	// not report one, tmux among them, which auto reads as dark.
	Theme string `json:"theme,omitempty"`
	// PathBase is the directory a globally-listed row is read against. With
	// every session on screen the rows come from unrelated trees, and what
	// they share is stated on each one: a column of "Documents/sync/…" spends
	// its width on a prefix the reader already lives in. Naming that prefix
	// once lets a row say "huatu/projects/smart-note" instead. It is a
	// person's decision like a path alias, not something another infers from
	// whatever the list happens to hold — an inferred base moves when the
	// list does, and a path that renames itself while it is being read is
	// worse than a long one. Absent or "~" means home.
	PathBase string `json:"path_base,omitempty"`
	// PathDepth is how many segments a globally-listed row keeps. Three says
	// whose project a path is as well as what it is called; four adds the
	// workspace above that, which is what a person working in one tree reads
	// anyway. Absent means 3. When the column cannot hold that many, the
	// generic segments go before the name or the owner do.
	PathDepth int `json:"path_depth,omitempty"`
	// RecentDays is the display window: sessions whose last message is older
	// than this are not listed, while staying indexed and reachable by
	// widening the window. Absent means no window, which is how another
	// behaved before it existed; the t key walks a few presets from whatever
	// this states.
	RecentDays int `json:"recent_days,omitempty"`
	// Last is how the browser was left, so the next launch opens on the same
	// view instead of the per-run defaults. It is state, not a preference:
	// another writes it on exit and reads it on open, and a person never
	// edits it. Absent means a person has not closed the browser since this
	// existed, and the per-run defaults apply.
	Last *LastView `json:"last,omitempty"`
}

// LastView remembers the view the browser closed with. Each field restates a
// toggle the reader set rather than a guess: the agent filter by its ID (so it
// survives a provider reordering), the scope as a direction rather than a
// resolved mode (so "project" still means the directory it opens in), the
// window in days (zero is the no-window stop), and the grouping as its index.
type LastView struct {
	Source string `json:"source,omitempty"`
	// Scope is "all" or "project". Anything else, including absent, leaves the
	// opening scope to be derived from the directory as before.
	Scope string `json:"scope,omitempty"`
	// RecentDays is written even when zero, because zero is a real stop on the
	// t key — every session, however old — and only the presence of LastView
	// says whether it was ever chosen.
	RecentDays int `json:"recent_days"`
	Group      int `json:"group,omitempty"`
}

// TitleModel names an installed agent CLI, not an API credential. another
// stays local-first by borrowing an agent the user already authenticated
// instead of holding provider keys of its own. An empty Model uses that CLI's
// own default model.
type TitleModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	// Language is the vocabulary suggested titles are written in: "zh",
	// "en", or "auto" to follow each session. Absent means auto.
	Language string `json:"language,omitempty"`
}

func SettingsPath() string { return filepath.Join(ConfigDir(), "config.json") }

func LoadSettings() (Settings, error) {
	data, err := os.ReadFile(SettingsPath())
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, err
	}
	if settings.Version != SettingsVersion {
		return Settings{}, errors.New("unsupported another config version")
	}
	// Migrate either representation in memory. Keeping the policy separate
	// lets native clients share it when TitleModel is nil.
	if settings.TitlePolicy.Language == "" && settings.TitleModel != nil {
		settings.TitlePolicy.Language = settings.TitleModel.Language
	}
	if settings.TitleModel != nil && settings.TitleModel.Language == "" {
		settings.TitleModel.Language = settings.TitlePolicy.Language
	}
	settings.EnabledProviders = canonicalProviderIDs(settings.EnabledProviders)
	if settings.TitleModel != nil && isOldOpenCodeID(settings.TitleModel.Provider) {
		settings.TitleModel.Provider = "opencode"
	}
	return settings, nil
}

func SaveSettings(settings Settings) error {
	if err := os.MkdirAll(ConfigDir(), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(ConfigDir(), 0o700); err != nil {
		return err
	}
	settings.Version = SettingsVersion
	settings.EnabledProviders = canonicalProviderIDs(settings.EnabledProviders)
	if settings.TitleModel != nil && isOldOpenCodeID(settings.TitleModel.Provider) {
		settings.TitleModel.Provider = "opencode"
	}
	if settings.TitleModel != nil {
		if settings.TitlePolicy.Language == "" {
			settings.TitlePolicy.Language = settings.TitleModel.Language
		}
		settings.TitleModel.Language = settings.TitlePolicy.Language
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(ConfigDir(), ".config-*.json")
	if err != nil {
		return err
	}
	path := tmp.Name()
	defer func() { _ = os.Remove(path) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(path, SettingsPath())
}

func isOldOpenCodeID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "opencode2", "open-code-2", "o2":
		return true
	}
	return false
}

func canonicalProviderIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if isOldOpenCodeID(id) {
			id = "opencode"
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func SettingsExist() bool {
	_, err := os.Stat(SettingsPath())
	return err == nil
}
