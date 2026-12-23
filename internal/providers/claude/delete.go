package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

// PreflightDelete checks that the indexed path still holds this session, inside
// the projects store, and that no Claude Code process has it open.
func (p *Provider) PreflightDelete(_ context.Context, ref provider.SessionRef) error {
	rel, err := filepath.Rel(p.projectsRoot(), ref.StoragePath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !strings.HasSuffix(rel, ".jsonl") {
		return fmt.Errorf("claude: refusing to delete outside projects root: %s", ref.StoragePath)
	}
	if err := provider.ResolveInside(p.projectsRoot(), ref.StoragePath); err != nil {
		return err
	}
	sm, err := p.summarizeFile(ref.StoragePath)
	if err != nil {
		return err
	}
	// Discovery falls back to the file name, which a replacement keeps, so the
	// last session the rows themselves name has to agree as well.
	held := sm.ID
	if held == ref.ID && sm.Kind == model.SessionKindRoot {
		if err := util.ReadJSONLLines(ref.StoragePath, 0, func(line []byte) error {
			var row claudeLine
			if json.Unmarshal(line, &row) == nil && row.SessionID != "" {
				held = row.SessionID
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if held != ref.ID {
		return fmt.Errorf("claude: %s now holds session %s, not %s; nothing was deleted", ref.StoragePath, held, ref.ID)
	}
	return p.refuseOpen(ref.StoragePath, sm)
}

// refuseOpen reads Claude Code's own record of each running process,
// sessions/<pid>.json, which names the session it has open. A build that keeps
// no such directory leaves only a recent write to go by. A subagent's
// transcript is in use while its parent is.
func (p *Provider) refuseOpen(path string, sm model.Summary) error {
	dir := filepath.Join(p.root, "sessions")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return provider.RefuseRecentlyWritten(path)
	}
	if err != nil {
		return provider.Refuse(fmt.Errorf("claude: cannot read running sessions: %w", err))
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		// The name is the pid. A record a dead process left behind, readable
		// or not, holds nothing open.
		if pid, err := strconv.Atoi(strings.TrimSuffix(entry.Name(), ".json")); err == nil && util.ProcessLiveness(pid) == util.ProcessGone {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if os.IsNotExist(err) {
			continue
		}
		var record struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
			ProcStart string `json:"procStart"`
		}
		if err == nil {
			err = json.Unmarshal(data, &record)
		}
		if err != nil {
			return provider.Refuse(fmt.Errorf("claude: cannot read the running-session record %s: %w", entry.Name(), err))
		}
		if record.SessionID != sm.ID && (sm.ParentID == "" || record.SessionID != sm.ParentID) {
			continue
		}
		if util.ProcessLiveness(record.PID) != util.ProcessGone && !pidReused(record.PID, record.ProcStart) {
			return provider.Refuse(fmt.Errorf("claude: session %s is open in Claude Code (pid %d)", sm.ID, record.PID))
		}
	}
	return nil
}

// pidReused reports that pid now belongs to a process other than the one that
// wrote the record. Claude Code stores that start time as ps prints it in UTC,
// which was checked on macOS only; anywhere else nothing is proved.
func pidReused(pid int, recorded string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	was, err := parseProcStart(recorded)
	if err != nil {
		return false
	}
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = []string{"TZ=UTC", "LC_ALL=C"}
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	now, err := parseProcStart(string(out))
	return err == nil && now.Sub(was).Abs() > 2*time.Second
}

func parseProcStart(value string) (time.Time, error) {
	return time.Parse("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(value), " "))
}
