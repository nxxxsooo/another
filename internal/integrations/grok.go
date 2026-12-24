package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/util"
)

// Grok is the title-policy hook adapter for Grok Build. Grok loads every
// hooks/*.json file in its home, so another owns one file there outright and
// never edits a document someone else writes.
const Grok = "grok-title-policy"

// GrokCommand is the hook command. It detaches the rename and returns at once:
// Stop sits on the turn's path, and Grok reads what a Stop hook answers.
const GrokCommand = "another title-policy grok"

const (
	grokTimeoutSec = 15
	grokHookFile   = "another-title-policy.json"
)

// GrokConfigDir resolves the Grok home, the same root the provider reads.
func GrokConfigDir() string {
	return config.EnvRootOrDefault("GROK_HOME", filepath.Join(config.HomeDir(), ".grok"))
}

// grokHookDocument registers Stop alone. It fires as each turn completes;
// SessionEnd would be a second run for a turn already handled.
func grokHookDocument() []byte {
	return fmt.Appendf(nil, `{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": %q,
            "timeout": %d
          }
        ]
      }
    ]
  }
}
`, GrokCommand, grokTimeoutSec)
}

// GrokTitleStatus compares the hook file by meaning, so reformatting it is not
// an edit.
func GrokTitleStatus(configDir string) Status {
	status := Status{ConfigDir: configDir, Dir: filepath.Join(configDir, "hooks", grokHookFile), State: StateMissing}
	data, err := os.ReadFile(status.Dir)
	if os.IsNotExist(err) {
		return status
	}
	status.State = StateForeign
	var got, want any
	if err != nil || json.Unmarshal(data, &got) != nil || json.Unmarshal(grokHookDocument(), &want) != nil {
		return status
	}
	switch {
	case reflect.DeepEqual(got, want):
		status.State = StateCurrent
	case hasGrokCommand(data):
		status.State = StateModified
	}
	return status
}

func hasGrokCommand(data []byte) bool {
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	_ = json.Unmarshal(data, &doc)
	for _, groups := range doc.Hooks {
		for _, group := range groups {
			for _, hook := range group.Hooks {
				if hook.Command == GrokCommand {
					return true
				}
			}
		}
	}
	return false
}

// InstallGrokTitle writes the hook file, refusing to replace content another
// did not write unless forced.
func InstallGrokTitle(status Status, _, _ string, force bool) (Status, error) {
	if status.State == StateCurrent {
		return status, nil
	}
	if status.State.Blocked() && !force {
		return status, fmt.Errorf("%s holds a hook another did not write; edit it by hand or rerun with --force", util.TildePath(status.Dir))
	}
	if err := os.MkdirAll(filepath.Dir(status.Dir), 0o700); err != nil {
		return status, fmt.Errorf("create %s: %w", util.TildePath(filepath.Dir(status.Dir)), err)
	}
	if err := util.WriteFileAtomic(status.Dir, grokHookDocument(), 0o644); err != nil {
		return status, fmt.Errorf("write %s: %w", util.TildePath(status.Dir), err)
	}
	return GrokTitleStatus(status.ConfigDir), nil
}

// RemoveGrokTitle deletes the hook file and nothing around it.
func RemoveGrokTitle(status Status, force bool) error {
	if !status.State.Installed() {
		return nil
	}
	if status.State.Blocked() && !force {
		return fmt.Errorf("%s holds a hook another did not write; remove it by hand or rerun with --force", util.TildePath(status.Dir))
	}
	if err := os.Remove(status.Dir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove %s: %w", util.TildePath(status.Dir), err)
	}
	return nil
}
