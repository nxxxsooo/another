package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/qwen"
	"github.com/spf13/cobra"
)

type qwenStopPayload struct {
	SessionID      string
	TranscriptPath string
	Idle           bool
}

func readQwenStopPayload(r io.Reader) (qwenStopPayload, error) {
	const maxPayload = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxPayload+1))
	if err != nil {
		return qwenStopPayload{}, fmt.Errorf("read Stop payload: %w", err)
	}
	if len(data) > maxPayload {
		return qwenStopPayload{}, fmt.Errorf("stop payload exceeds %d bytes", maxPayload)
	}
	id, idle, err := parseHookPayload(data)
	if err != nil {
		return qwenStopPayload{}, err
	}
	var paths struct {
		TranscriptPath      string `json:"transcript_path"`
		TranscriptPathCamel string `json:"transcriptPath"`
	}
	_ = json.Unmarshal(data, &paths)
	tp := strings.TrimSpace(paths.TranscriptPath)
	if tp == "" {
		tp = strings.TrimSpace(paths.TranscriptPathCamel)
	}
	return qwenStopPayload{SessionID: id, TranscriptPath: tp, Idle: idle}, nil
}

func (a *App) qwenTitleHookCmd() *cobra.Command {
	var worker, dryRun bool
	cmd := &cobra.Command{
		Use:   "qwen",
		Short: "Queue a title update from a Qwen Code Stop payload on stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			if worker {
				if err := cobra.ExactArgs(2)(cmd, args); err != nil {
					return err
				}
				rename := a.renameCmd()
				rename.SilenceUsage, rename.SilenceErrors = true, true
				rename.SetArgs(qwenTitleRenameArgs(cmd.Context(), args[0], args[1], dryRun))
				return rename.ExecuteContext(cmd.Context())
			}
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			return queueQwenTitle(cmd.InOrStdin(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&worker, "worker", false, "run the detached rename worker")
	_ = cmd.Flags().MarkHidden("worker")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "suggest in the background without writing a title")
	return cmd
}

func queueQwenTitle(stdin io.Reader, dryRun bool) error {
	file, logger, err := openTitleHookLog()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	payload, err := readQwenStopPayload(stdin)
	if err != nil {
		logger.Printf("skip: %v", err)
		return nil
	}
	if !payload.Idle {
		logger.Printf("skip %s: agent still working", payload.SessionID)
		return nil
	}
	return launchTitleHookWorker(file, logger, "qwen", payload.SessionID, payload.TranscriptPath, dryRun)
}

func qwenTitleRenameArgs(ctx context.Context, id, transcript string, dryRun bool) []string {
	args := []string{"--from", "qwen", "--auto", "--if-stale", "--allow-current", "--refresh"}
	replace, err := qwenCanReplaceNative(ctx, id, transcript)
	if err != nil {
		log.Printf("keeping any existing title for %s: %v", id, err)
	}
	if replace {
		args = append(args, "--replace-native")
	}
	if dryRun {
		args = append(args, "--dry-run")
	}
	return append(args, "--", id)
}

func qwenCanReplaceNative(ctx context.Context, id, transcript string) (bool, error) {
	if transcript == "" {
		conv, err := qwen.New().Load(ctx, provider.SessionRef{ID: id})
		if err != nil {
			return false, fmt.Errorf("resolve transcript for %s: %w", id, err)
		}
		transcript = conv.StoragePath
	}
	title, source, err := qwen.TitleInfo(ctx, transcript)
	if err != nil {
		return false, err
	}
	if title == "" {
		return true, nil
	}
	return source == "auto", nil
}
