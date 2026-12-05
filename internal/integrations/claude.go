package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/tailscale/hujson"
)

const (
	ClaudeCode         = "claude-code-title-policy"
	ClaudeCommand      = "another title-policy claude-code"
	claudeTimeoutSec   = 15
	claudeLegacySuffix = "integrations/claude-code-title-hook/session-end-title.sh"
)

// ClaudeSettingsDir holds settings.json; ClaudeConfigDir (recall) resolves
// the directory holding .claude.json, which defaults to the user's home.
func ClaudeSettingsDir() string {
	return config.EnvRootOrDefault("CLAUDE_CONFIG_DIR", filepath.Join(config.HomeDir(), ".claude"))
}

func ClaudeTitleStatus(dir string) Status {
	status := Status{ConfigDir: dir, Dir: filepath.Join(dir, "settings.json"), State: StateMissing}
	data, err := os.ReadFile(status.Dir)
	if os.IsNotExist(err) {
		return status
	}
	status.State = StateForeign
	if err != nil {
		return status
	}
	doc, err := hujson.Parse(data)
	if err != nil {
		return status
	}
	root, ok := doc.Value.(*hujson.Object)
	if !ok {
		return status
	}
	_, entries, err := claudeTitleEntries(root)
	if err != nil {
		return status
	}
	switch len(entries) {
	case 0:
		status.State = StateMissing
	case 1:
		status.State = entries[0].state
	default:
		status.State = StateOutdated // reinstall also removes duplicates
		for _, entry := range entries {
			if entry.state.Blocked() {
				status.State = StateForeign
				break
			}
		}
	}
	return status
}

type claudeTitleEntry struct {
	groupIndex, hookIndex int
	group, hook           *hujson.Object
	hooks                 *hujson.Array
	state                 State
}

func claudeSessionEnd(root *hujson.Object) (*hujson.Array, error) {
	i := memberIndex(root, "hooks")
	if i < 0 {
		return nil, nil
	}
	hooks, ok := root.Members[i].Value.Value.(*hujson.Object)
	if !ok {
		return nil, fmt.Errorf("hooks is not an object")
	}
	i = memberIndex(hooks, "SessionEnd")
	if i < 0 {
		return nil, nil
	}
	event, ok := hooks.Members[i].Value.Value.(*hujson.Array)
	if !ok {
		return nil, fmt.Errorf("hooks.SessionEnd is not an array")
	}
	return event, nil
}

func claudeTitleEntries(root *hujson.Object) (*hujson.Array, []claudeTitleEntry, error) {
	event, err := claudeSessionEnd(root)
	if err != nil || event == nil {
		return event, nil, err
	}
	var entries []claudeTitleEntry
	for gi, value := range event.Elements {
		group, ok := value.Value.(*hujson.Object)
		if !ok {
			return nil, nil, fmt.Errorf("SessionEnd group %d is not an object", gi)
		}
		hi := memberIndex(group, "hooks")
		if hi < 0 {
			return nil, nil, fmt.Errorf("SessionEnd group %d has no hooks", gi)
		}
		hooks, ok := group.Members[hi].Value.Value.(*hujson.Array)
		if !ok {
			return nil, nil, fmt.Errorf("SessionEnd group %d hooks is not an array", gi)
		}
		for i, value := range hooks.Elements {
			hook, ok := value.Value.(*hujson.Object)
			if !ok {
				return nil, nil, fmt.Errorf("SessionEnd group %d hook %d is not an object", gi, i)
			}
			state, err := claudeHookState(hook)
			if err != nil {
				return nil, nil, fmt.Errorf("SessionEnd group %d hook %d: %w", gi, i, err)
			}
			if state != StateMissing {
				entries = append(entries, claudeTitleEntry{gi, i, group, hook, hooks, state})
			}
		}
	}
	return event, entries, nil
}

func claudeHookState(hook *hujson.Object) (State, error) {
	i := memberIndex(hook, "command")
	if i < 0 {
		return StateMissing, nil // e.g. an HTTP hook
	}
	command, ok := hook.Members[i].Value.Value.(hujson.Literal)
	if !ok || command.Kind() != '"' {
		return StateForeign, fmt.Errorf("command is not a string")
	}
	cmd := command.String()
	switch {
	case cmd == ClaudeCommand:
		typ, timeout := memberIndex(hook, "type"), memberIndex(hook, "timeout")
		if typ >= 0 && timeout >= 0 {
			kind, _ := hook.Members[typ].Value.Value.(hujson.Literal)
			seconds, _ := hook.Members[timeout].Value.Value.(hujson.Literal)
			if kind.String() == "command" && seconds.Int() == claudeTimeoutSec {
				return StateCurrent, nil
			}
		}
		return StateOutdated, nil
	case strings.HasSuffix(strings.ReplaceAll(strings.Trim(strings.TrimSpace(cmd), `"'`), `\`, "/"), claudeLegacySuffix):
		return StateOutdated, nil
	}
	fields := strings.Fields(cmd)
	if len(fields) >= 3 && strings.Join(fields[:3], " ") == ClaudeCommand {
		return StateForeign, nil // another hook command with local edits
	}
	return StateMissing, nil
}

func InstallClaudeTitle(status Status, _, _ string, force bool) (Status, error) {
	if err := editClaudeTitle(status.Dir, true, force); err != nil {
		return status, err
	}
	return ClaudeTitleStatus(status.ConfigDir), nil
}

func RemoveClaudeTitle(status Status, force bool) error {
	if _, err := os.Stat(status.Dir); os.IsNotExist(err) {
		return nil
	}
	return editClaudeTitle(status.Dir, false, force)
}

func editClaudeTitle(file string, install, force bool) error {
	return patchJSONC(file, func(root *hujson.Object, nl string) error {
		event, entries, err := claudeTitleEntries(root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.state.Blocked() && !force {
				return fmt.Errorf("SessionEnd holds a locally edited another hook; edit it by hand or rerun with --force")
			}
		}
		if install && len(entries) == 0 {
			hook := map[string]any{"type": "command", "command": ClaudeCommand, "timeout": claudeTimeoutSec}
			group := map[string]any{"hooks": []any{hook}}
			if event == nil {
				return setMember(root, nl, []string{"hooks", "SessionEnd"}, []any{group})
			}
			data, err := json.Marshal(group)
			if err != nil {
				return err
			}
			value, err := hujson.Parse(data)
			if err != nil {
				return err
			}
			value.BeforeExtra = hujson.Extra(" ")
			if n := len(event.Elements); n > 0 {
				value.BeforeExtra = event.Elements[n-1].BeforeExtra
				if len(value.BeforeExtra) > 0 && strings.TrimSpace(string(value.BeforeExtra)) != "" {
					value.BeforeExtra = hujson.Extra(nl + "    ")
				}
				if event.Elements[n-1].AfterExtra != nil {
					value.AfterExtra = hujson.Extra{}
				}
			}
			event.Elements = append(event.Elements, value)
			return nil
		}
		for i := len(entries) - 1; i >= 0; i-- {
			entry := entries[i]
			if install && i == 0 {
				if entry.state == StateCurrent {
					continue
				}
				for _, field := range []struct {
					name  string
					value any
				}{{"type", "command"}, {"command", ClaudeCommand}, {"timeout", claudeTimeoutSec}} {
					if err := setMember(entry.hook, nl, []string{field.name}, field.value); err != nil {
						return err
					}
				}
				continue
			}
			removeClaudeArrayElement(entry.hooks, entry.hookIndex)
			if len(entry.hooks.Elements) == 0 && len(entry.group.Members) == 1 &&
				strings.TrimSpace(string(entry.hooks.AfterExtra)) == "" &&
				strings.TrimSpace(string(entry.group.AfterExtra)) == "" {
				removeClaudeArrayElement(event, entry.groupIndex)
			}
		}
		if len(entries) != 0 && len(event.Elements) == 0 && strings.TrimSpace(string(event.AfterExtra)) == "" {
			removeMember(root, []string{"hooks", "SessionEnd"})
		}
		return nil
	})
}

func removeClaudeArrayElement(array *hujson.Array, i int) {
	trailing := array.Elements[len(array.Elements)-1].AfterExtra != nil
	array.Elements = slices.Delete(array.Elements, i, i+1)
	if n := len(array.Elements); n > 0 {
		restoreTrailingComma(&array.Elements[n-1], &array.AfterExtra, trailing)
	}
}
