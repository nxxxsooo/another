package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/tailscale/hujson"
)

const (
	Crush             = "crush-title-policy"
	CrushCommand      = "another title-policy crush"
	crushTimeoutSec   = 15
	CrushName         = "another-title-policy"
	CrushConfigDirEnv = "ANOTHER_CRUSH_CONFIG_DIR"
)

// CrushConfigDir resolves the directory holding Crush's global crush.json.
func CrushConfigDir() string {
	if dir := strings.TrimSpace(os.Getenv(CrushConfigDirEnv)); dir != "" {
		return config.ExpandPath(dir)
	}
	return config.EnvRootOrDefault("CRUSH_GLOBAL_CONFIG", defaultCrushConfigDir(runtime.GOOS, os.Getenv))
}

func defaultCrushConfigDir(goos string, getenv func(string) string) string {
	if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(config.ExpandPath(xdg), "crush")
	}
	if goos == "windows" {
		if dir := strings.TrimSpace(getenv("LOCALAPPDATA")); dir != "" {
			return filepath.Join(dir, "crush")
		}
		if dir := strings.TrimSpace(getenv("USERPROFILE")); dir != "" {
			return filepath.Join(dir, "AppData", "Local", "crush")
		}
	}
	return filepath.Join(config.HomeDir(), ".config", "crush")
}

// CrushConfigFile returns the crush.json path inside a resolved config directory.
func CrushConfigFile(configDir string) string {
	return filepath.Join(configDir, "crush.json")
}

func CrushTitleStatus(configDir string) Status {
	status := Status{ConfigDir: configDir, Dir: CrushConfigFile(configDir), State: StateMissing}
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
	_, entries, err := crushTitleEntries(root)
	if err != nil {
		return status
	}
	switch len(entries) {
	case 0:
		status.State = StateMissing
	case 1:
		status.State = entries[0].state
	default:
		status.State = StateOutdated
		for _, entry := range entries {
			if entry.state.Blocked() {
				status.State = StateForeign
				break
			}
		}
	}
	return status
}

type crushTitleEntry struct {
	index int
	hook  *hujson.Object
	state State
}

func crushTurnEnd(root *hujson.Object) (*hujson.Array, error) {
	i := memberIndex(root, "hooks")
	if i < 0 {
		return nil, nil
	}
	hooks, ok := root.Members[i].Value.Value.(*hujson.Object)
	if !ok {
		return nil, fmt.Errorf("hooks is not an object")
	}
	i = memberIndex(hooks, "TurnEnd")
	if i < 0 {
		return nil, nil
	}
	event, ok := hooks.Members[i].Value.Value.(*hujson.Array)
	if !ok {
		return nil, fmt.Errorf("hooks.TurnEnd is not an array")
	}
	return event, nil
}

func crushTitleEntries(root *hujson.Object) (*hujson.Array, []crushTitleEntry, error) {
	event, err := crushTurnEnd(root)
	if err != nil || event == nil {
		return event, nil, err
	}
	var entries []crushTitleEntry
	for i, value := range event.Elements {
		hook, ok := value.Value.(*hujson.Object)
		if !ok {
			return nil, nil, fmt.Errorf("TurnEnd entry %d is not an object", i)
		}
		state, err := crushHookState(hook)
		if err != nil {
			return nil, nil, fmt.Errorf("TurnEnd entry %d: %w", i, err)
		}
		if state != StateMissing {
			entries = append(entries, crushTitleEntry{index: i, hook: hook, state: state})
		}
	}
	return event, entries, nil
}

func crushHookState(hook *hujson.Object) (State, error) {
	name := ""
	if i := memberIndex(hook, "name"); i >= 0 {
		lit, ok := hook.Members[i].Value.Value.(hujson.Literal)
		if !ok || lit.Kind() != '"' {
			return StateForeign, fmt.Errorf("name is not a string")
		}
		name = lit.String()
	}
	cmd := ""
	if i := memberIndex(hook, "command"); i >= 0 {
		lit, ok := hook.Members[i].Value.Value.(hujson.Literal)
		if !ok || lit.Kind() != '"' {
			return StateForeign, fmt.Errorf("command is not a string")
		}
		cmd = lit.String()
	}

	if name == CrushName {
		if cmd == CrushCommand {
			if ti := memberIndex(hook, "timeout"); ti >= 0 {
				if seconds, ok := hook.Members[ti].Value.Value.(hujson.Literal); ok && seconds.Int() == crushTimeoutSec {
					return StateCurrent, nil
				}
			}
			return StateOutdated, nil
		}
		return StateForeign, nil
	}

	if cmd == CrushCommand {
		return StateOutdated, nil
	}
	fields := strings.Fields(cmd)
	if len(fields) >= 3 && strings.Join(fields[:3], " ") == CrushCommand {
		return StateForeign, nil
	}
	return StateMissing, nil
}

func InstallCrushTitle(status Status, _, _ string, force bool) (Status, error) {
	if err := editCrushTitle(status.Dir, true, force); err != nil {
		return status, err
	}
	return CrushTitleStatus(status.ConfigDir), nil
}

func RemoveCrushTitle(status Status, force bool) error {
	if _, err := os.Stat(status.Dir); os.IsNotExist(err) {
		return nil
	}
	return editCrushTitle(status.Dir, false, force)
}

func editCrushTitle(file string, install, force bool) error {
	return patchJSONC(file, func(root *hujson.Object, nl string) error {
		event, entries, err := crushTitleEntries(root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.state.Blocked() && !force {
				return fmt.Errorf("TurnEnd holds a locally edited another hook; edit it by hand or rerun with --force")
			}
		}
		if install && len(entries) == 0 {
			hook := map[string]any{
				"name":    CrushName,
				"command": CrushCommand,
				"timeout": crushTimeoutSec,
			}
			if event == nil {
				return setMember(root, nl, []string{"hooks", "TurnEnd"}, []any{hook})
			}
			data, err := json.Marshal(hook)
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
				}{{"name", CrushName}, {"command", CrushCommand}, {"timeout", crushTimeoutSec}} {
					if err := setMember(entry.hook, nl, []string{field.name}, field.value); err != nil {
						return err
					}
				}
				continue
			}
			removeJSONCArrayElement(event, entry.index)
		}
		if len(entries) != 0 && len(event.Elements) == 0 && strings.TrimSpace(string(event.AfterExtra)) == "" {
			removeMember(root, []string{"hooks", "TurnEnd"})
		}
		return nil
	})
}
