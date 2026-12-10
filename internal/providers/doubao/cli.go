package doubao

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type cliSession struct {
	Title     string
	CWD       string
	UpdatedAt time.Time
}

func cliAvailable() bool { _, err := exec.LookPath("doubao"); return err == nil }

func cliList(ctx context.Context) (map[string]cliSession, error) {
	for _, args := range [][]string{
		{"--list", "--all", "--json"},
		{"--list", "--json"},
	} {
		b, err := exec.CommandContext(ctx, "doubao", args...).Output()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			if parsed, parseErr := parseCLIListJSON(string(b)); parseErr == nil {
				return parsed, nil
			}
		}
	}

	b, err := exec.CommandContext(ctx, "doubao", "--list").Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// ExitError output may contain sensitive native account details.
		return nil, fmt.Errorf("doubao --list failed; check CLI login")
	}
	return parseCLIList(string(b))
}

func parseCLIListJSON(output string) (map[string]cliSession, error) {
	result := map[string]cliSession{}
	s := bufio.NewScanner(strings.NewReader(output))
	s.Buffer(make([]byte, 4096), 16<<20)
	foundResult := false
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var env struct {
			Type    string `json:"type"`
			IsError bool   `json:"is_error"`
			Result  struct {
				Type     string `json:"type"`
				Sessions []struct {
					SessionID string `json:"session_id"`
					Title     string `json:"title"`
					CWD       string `json:"cwd"`
					UpdatedAt string `json:"updated_at"`
				} `json:"sessions"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(line), &env) != nil || env.Type != "result" {
			continue
		}
		if env.IsError {
			return nil, fmt.Errorf("doubao --list --json failed; check CLI login")
		}
		if env.Result.Type != "session_list" {
			continue
		}
		foundResult = true
		for _, item := range env.Result.Sessions {
			id := strings.TrimSpace(item.SessionID)
			if !validID(id) {
				continue
			}
			cwd := strings.TrimSpace(item.CWD)
			if cwd != "" {
				cwd = filepath.Clean(cwd)
			}
			entry := cliSession{Title: strings.TrimSpace(item.Title), CWD: cwd}
			if updated, err := time.Parse(time.RFC3339, strings.TrimSpace(item.UpdatedAt)); err == nil {
				entry.UpdatedAt = updated.UTC()
			}
			if previous, ok := result[id]; ok && previous != entry {
				return nil, fmt.Errorf("doubao --list returned conflicting duplicate identities")
			}
			result[id] = entry
		}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("invalid doubao --list --json output")
	}
	if !foundResult && strings.TrimSpace(output) != "" {
		return nil, fmt.Errorf("doubao --list --json returned no recognizable session list; check CLI login")
	}
	return result, nil
}

// Native cloud IDs stay strings throughout, including IDs above 2^53.
func parseCLIList(output string) (map[string]cliSession, error) {
	result := map[string]cliSession{}
	s := bufio.NewScanner(strings.NewReader(output))
	s.Buffer(make([]byte, 4096), 1<<20)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		i := strings.IndexFunc(line, unicode.IsSpace)
		if i < 0 {
			i = len(line)
		}
		id := line[:i]
		if !validID(id) {
			// The CLI may print headings, but never treat arbitrary text as an ID.
			continue
		}
		entry := cliSession{Title: strings.TrimSpace(line[i:])}
		if previous, ok := result[id]; ok && previous != entry {
			return nil, fmt.Errorf("doubao --list returned conflicting duplicate identities")
		}
		result[id] = entry
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("invalid doubao --list output")
	}
	if len(result) == 0 && strings.TrimSpace(output) != "" {
		return nil, fmt.Errorf("doubao --list returned no recognizable session identities; check CLI login")
	}
	return result, nil
}
