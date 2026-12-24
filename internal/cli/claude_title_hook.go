package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/util"
	"github.com/spf13/cobra"
)

type claudeSessionEndPayload struct {
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
}

const maxClaudePayload = 1 << 20

func readClaudeSessionEnd(r io.Reader) (claudeSessionEndPayload, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxClaudePayload+1))
	var payload claudeSessionEndPayload
	if err != nil {
		return payload, fmt.Errorf("read SessionEnd payload: %w", err)
	}
	if len(data) > maxClaudePayload {
		return payload, fmt.Errorf("SessionEnd payload exceeds %d bytes", maxClaudePayload)
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return payload, fmt.Errorf("invalid SessionEnd payload: %w", err)
	}
	if strings.TrimSpace(payload.SessionID) == "" {
		return payload, fmt.Errorf("SessionEnd payload carries no session_id")
	}
	return payload, nil
}

func (a *App) claudeTitleHookCmd() *cobra.Command {
	var worker, dryRun bool
	cmd := &cobra.Command{
		Use:   "claude-code",
		Short: "Queue a title update from a Claude Code SessionEnd payload on stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			if worker {
				if err := cobra.ExactArgs(2)(cmd, args); err != nil {
					return err
				}
				rename := a.renameCmd()
				rename.SilenceUsage, rename.SilenceErrors = true, true
				rename.SetArgs(claudeTitleRenameArgs(args[0], args[1], dryRun))
				return rename.ExecuteContext(cmd.Context())
			}
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			return queueClaudeTitle(cmd.InOrStdin(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&worker, "worker", false, "run the detached rename worker")
	_ = cmd.Flags().MarkHidden("worker")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "suggest in the background without writing a title")
	return cmd
}

func openTitleHookLog() (*os.File, *log.Logger, error) {
	path := os.Getenv("ANOTHER_TITLE_HOOK_LOG")
	if path == "" {
		path = filepath.Join(config.CacheDir(), "another-title-hook.log")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, nil, fmt.Errorf("create title hook log directory: %w", err)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open title hook log: %w", err)
	}
	return file, log.New(file, "", log.LstdFlags|log.LUTC), nil
}

func launchTitleHookWorker(file *os.File, logger *log.Logger, providerCmd, sessionID, transcriptPath string, dryRun bool) error {
	exe, err := os.Executable()
	if err != nil {
		logger.Printf("skip %s: %v", sessionID, err)
		return err
	}
	args := []string{"title-policy", providerCmd, "--worker"}
	if dryRun {
		args = append(args, "--dry-run")
	}
	args = append(args, "--", sessionID, transcriptPath)
	child := exec.Command(exe, args...)
	child.Stdout, child.Stderr = file, file
	logger.Printf("queue %s", sessionID)
	if err := startHookWorker(child); err != nil {
		logger.Printf("could not launch %s: %v", sessionID, err)
		return err
	}
	return nil
}

func queueClaudeTitle(stdin io.Reader, dryRun bool) error {
	file, logger, err := openTitleHookLog()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(stdin, maxClaudePayload+1))
	if err != nil {
		logger.Printf("skip: read SessionEnd payload: %v", err)
		return nil
	}
	// Grok Build runs Claude Code's hooks too; its own hook names those.
	if fromGrok(data) {
		logger.Printf("skip: payload is from Grok Build")
		return nil
	}
	payload, err := readClaudeSessionEnd(bytes.NewReader(data))
	if err != nil {
		logger.Printf("skip: %v", err)
		return nil
	}
	return launchTitleHookWorker(file, logger, "claude-code", payload.SessionID, payload.TranscriptPath, dryRun)
}

func claudeTitleRenameArgs(id, transcript string, dryRun bool) []string {
	args := []string{"--from", "claude-code", "--auto", "--if-stale", "--allow-current", "--refresh"}
	replace, err := claudeCanReplaceNative(transcript)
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

func claudeCanReplaceNative(transcript string) (bool, error) {
	if transcript == "" {
		return false, fmt.Errorf("no transcript_path in SessionEnd payload")
	}
	customTitle := errors.New("custom-title row")
	err := util.ReadJSONLLines(transcript, 0, func(line []byte) error {
		var row struct{ Type string }
		if json.Unmarshal(line, &row) == nil && row.Type == "custom-title" {
			return customTitle
		}
		return nil
	})
	if errors.Is(err, customTitle) {
		return false, nil
	}
	return err == nil, err
}

// startHookWorker is a variable so tests can see what a hook would launch.
var startHookWorker = startDetached

func startDetached(cmd *exec.Cmd) error {
	detachProcess(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
