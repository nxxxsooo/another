package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

type crushHookPayload struct {
	SessionID     string `json:"session_id"`
	CWD           string `json:"cwd"`
	Event         string `json:"event"`
	HookEventName string `json:"hook_event_name"`
}

func readCrushHookPayload(r io.Reader) (crushHookPayload, error) {
	const maxPayload = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxPayload+1))
	var payload crushHookPayload
	if err != nil {
		return payload, fmt.Errorf("read Crush hook payload: %w", err)
	}
	if len(data) > maxPayload {
		return payload, fmt.Errorf("crush hook payload exceeds %d bytes", maxPayload)
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return payload, fmt.Errorf("invalid Crush hook payload: %w", err)
	}
	payload.SessionID = strings.TrimSpace(payload.SessionID)
	if payload.SessionID == "" {
		return payload, fmt.Errorf("crush hook payload carries no session_id")
	}
	event := strings.TrimSpace(payload.HookEventName)
	if event == "" {
		event = strings.TrimSpace(payload.Event)
	}
	if event != "" && !isCrushTitleEvent(event) {
		return payload, fmt.Errorf("ignoring Crush hook event %q", event)
	}
	return payload, nil
}

func isCrushTitleEvent(event string) bool {
	switch strings.ToLower(strings.TrimSpace(event)) {
	case "turnend", "turn_end", "sessionend", "session_end":
		return true
	default:
		return false
	}
}

func (a *App) crushTitleHookCmd() *cobra.Command {
	var worker, dryRun bool
	cmd := &cobra.Command{
		Use:   "crush",
		Short: "Queue a title update from a Crush TurnEnd or SessionEnd payload on stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			if worker {
				if err := cobra.RangeArgs(1, 2)(cmd, args); err != nil {
					return err
				}
				rename := a.renameCmd()
				rename.SilenceUsage, rename.SilenceErrors = true, true
				rename.SetArgs(crushTitleRenameArgs(args[0], dryRun))
				return rename.ExecuteContext(cmd.Context())
			}
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			return queueCrushTitle(cmd.InOrStdin(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&worker, "worker", false, "run the detached rename worker")
	_ = cmd.Flags().MarkHidden("worker")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "suggest in the background without writing a title")
	return cmd
}

func queueCrushTitle(stdin io.Reader, dryRun bool) error {
	file, logger, err := openTitleHookLog()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	payload, err := readCrushHookPayload(stdin)
	if err != nil {
		logger.Printf("skip: %v", err)
		return nil
	}
	return launchTitleHookWorker(file, logger, "crush", payload.SessionID, "", dryRun)
}

func crushTitleRenameArgs(id string, dryRun bool) []string {
	args := []string{"--from", "crush", "--auto", "--if-stale", "--replace-native", "--allow-current", "--refresh"}
	if dryRun {
		args = append(args, "--dry-run")
	}
	return append(args, "--", id)
}
