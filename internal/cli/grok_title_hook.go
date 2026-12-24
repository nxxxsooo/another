package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"log"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/grok"
	"github.com/spf13/cobra"
)

type grokStopPayload struct {
	SessionID      string
	TranscriptPath string
	// Skip is why this event names nothing; empty means run the policy.
	Skip string
}

func readGrokStopPayload(r io.Reader) (grokStopPayload, error) {
	const maxPayload = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxPayload+1))
	if err != nil {
		return grokStopPayload{}, fmt.Errorf("read Stop payload: %w", err)
	}
	if len(data) > maxPayload {
		return grokStopPayload{}, fmt.Errorf("stop payload exceeds %d bytes", maxPayload)
	}
	id, idle, err := parseHookPayload(data)
	if err != nil {
		return grokStopPayload{}, err
	}
	var event struct {
		Name       string `json:"hookEventName"`
		Reason     string `json:"reason"`
		Subagent   string `json:"subagentType"`
		Transcript string `json:"transcriptPath"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return grokStopPayload{}, fmt.Errorf("invalid Stop payload: %w", err)
	}
	payload := grokStopPayload{SessionID: id, TranscriptPath: event.Transcript}
	switch {
	case event.Name != "stop":
		payload.Skip = "not a Grok Stop event"
	case event.Subagent != "":
		payload.Skip = "subagent turn"
	case event.Reason != "" && event.Reason != "end_turn":
		// Stop fires again as the session closes, after the turn already ran.
		payload.Skip = "session closing"
	case !idle:
		payload.Skip = "agent still working"
	}
	return payload, nil
}

func (a *App) grokTitleHookCmd() *cobra.Command {
	var worker, dryRun bool
	cmd := &cobra.Command{
		Use:   "grok",
		Short: "Queue a title update from a Grok Build Stop payload on stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			if worker {
				if err := cobra.ExactArgs(2)(cmd, args); err != nil {
					return err
				}
				rename := a.renameCmd()
				rename.SilenceUsage, rename.SilenceErrors = true, true
				rename.SetArgs(grokTitleRenameArgs(args[0], dryRun))
				return rename.ExecuteContext(cmd.Context())
			}
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			return queueGrokTitle(cmd.InOrStdin(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&worker, "worker", false, "run the detached rename worker")
	_ = cmd.Flags().MarkHidden("worker")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "suggest in the background without writing a title")
	return cmd
}

func queueGrokTitle(stdin io.Reader, dryRun bool) error {
	file, logger, err := openTitleHookLog()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	payload, err := readGrokStopPayload(stdin)
	if err != nil {
		logger.Printf("skip: %v", err)
		return nil
	}
	if payload.Skip != "" {
		logger.Printf("skip %s: %s", payload.SessionID, payload.Skip)
		return nil
	}
	return launchTitleHookWorker(file, logger, "grok", payload.SessionID, payload.TranscriptPath, dryRun)
}

// Grok names sessions itself, so its own name may be replaced; one set with
// /rename, which Grok marks, is kept.
func grokTitleRenameArgs(id string, dryRun bool) []string {
	args := []string{"--from", "grok", "--auto", "--if-stale", "--allow-current", "--refresh"}
	manual, err := grok.New().TitleIsManual(provider.SessionRef{ID: id})
	if err != nil {
		log.Printf("keeping any existing title for %s: %v", id, err)
	} else if !manual {
		args = append(args, "--replace-native")
	}
	if dryRun {
		args = append(args, "--dry-run")
	}
	return append(args, "--", id)
}
