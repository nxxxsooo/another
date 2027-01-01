package titler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Timeout bounds one suggestion. A cold agent CLI plus a model round trip is
// slow; past this the suggestion is no longer worth waiting for and the person
// is already typing a title by hand.
const Timeout = 60 * time.Second

// permanentError marks a failure that a second attempt cannot fix: a missing
// CLI, an agent that cannot generate titles, a session without a provable
// date. Retrying those only spends another minute to print the same line.
type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// permanent wraps err so callers can tell it apart from a transient failure.
func permanent(err error) error { return permanentError{err: err} }

// Permanent reports whether retrying err is pointless. Everything else —
// timeouts, a busy or rate-limited agent, a CLI that died once — is treated as
// worth one more attempt.
func Permanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

// Config selects which installed agent CLI generates the title. An empty
// Provider means the feature is off. An empty Model uses that CLI's default.
type Config struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model,omitempty"`
	Language Language `json:"language,omitempty"`
}

// Enabled reports whether a suggestion should be attempted at all.
func (c Config) Enabled() bool { return NormalizeID(c.Provider) != "" }

type launcher struct {
	command string
	args    func(cfg Config, prompt string) []string
}

// launchers holds the headless invocation for each agent that can run a
// one-shot prompt. Agents missing here simply cannot generate titles; they are
// left out of the setup list rather than failing at use time.
var launchers = map[string]launcher{
	// Claude Code is the one agent here that can be told not to record the
	// run: --no-session-persistence leaves no session file at all, so a
	// title costs nothing another has to recognize and evict afterwards.
	// --disable-slash-commands stops the untrusted session content from
	// expanding a command or a skill, the same reason agy passes it; the
	// contract is inlined in the prompt, so nothing is lost by not loading
	// one.
	"claude-code": {"claude", func(c Config, p string) []string {
		args := []string{"-p", "--output-format", "text", "--no-session-persistence", "--disable-slash-commands"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		return append(args, p)
	}},
	"codex": {"codex", func(c Config, p string) []string {
		args := []string{"exec", "--skip-git-repo-check", "--color", "never", "--sandbox", "read-only"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		return append(args, p)
	}},
	"pi": {"pi", func(c Config, p string) []string {
		args := []string{"--print", "--no-session"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		return append(args, "--", p)
	}},
	// Suggest builds OpenCode argv after allocating an ID for native cleanup.
	"opencode":  {command: "opencode"},
	"opencode2": {command: "opencode2"},
	"qwen": {"qwen", func(c Config, _ string) []string {
		// --bare also drops the user's auth type and provider settings. That
		// makes a configured Qwen work interactively but fail here, especially
		// for remote/custom OpenAI-compatible providers. --safe-mode still keeps
		// project instructions, hooks, extensions, skills, and MCP out of this
		// one-shot run without discarding the connection settings it needs.
		args := []string{"--safe-mode", "--chat-recording=false", "--output-format", "text"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		// Suggest supplies the prompt through stdin: Windows npm .cmd shims
		// truncate multiline arguments and interpret shell metacharacters.
		return args
	}},
	// CodeM can run a headless prompt without recording the generated title as
	// another user session. Its model selector accepts the same managed IDs as
	// the interactive client.
	"codem": {"codem", func(c Config, p string) []string {
		args := []string{"--no-session"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		return append(args, "-p", p)
	}},
	// agy is the one CLI here that will not take the prompt as a trailing
	// argument: --print consumes the next token as its value, so a separate
	// prompt argument is silently ignored. It must be attached to the flag.
	// --disable-slash-commands stops the untrusted session content from
	// expanding a slash command or a skill; the contract is inlined in the
	// prompt anyway, so nothing is lost by not loading one.
	"agy": {"agy", func(c Config, p string) []string {
		args := []string{"--output-format", "text", "--disable-slash-commands"}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		return append(args, "--print="+p)
	}},
}

// NormalizeID accepts the ids another stores and the aliases people type.
func NormalizeID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	id = strings.ReplaceAll(id, "_", "-")
	switch id {
	case "claude", "claudecode":
		return "claude-code"
	}
	return id
}

// Supports reports whether this provider can generate titles at all.
func Supports(providerID string) bool {
	_, ok := launchers[NormalizeID(providerID)]
	return ok
}

// Available reports whether the provider can generate titles right now, which
// additionally requires its CLI on PATH.
func Available(providerID string) bool {
	l, ok := launchers[NormalizeID(providerID)]
	if !ok {
		return false
	}
	_, err := exec.LookPath(l.command)
	return err == nil
}

// Command reports the binary a provider would run, for display in setup.
func Command(providerID string) string {
	if l, ok := launchers[NormalizeID(providerID)]; ok {
		return l.command
	}
	return ""
}

// SuggestFailure names why a suggestion never reached a model, or why the
// attempt failed. Like ListFailure, it is an identifier so the screen showing
// it can choose the words.
type SuggestFailure string

const (
	// SuggestNoCreatedAt refuses a session whose date cannot be proven.
	SuggestNoCreatedAt SuggestFailure = "no-created-at"
	// SuggestNoTitles means the agent cannot write titles at all.
	SuggestNoTitles SuggestFailure = "no-titles"
	// SuggestNotInstalled means the CLI is not on PATH.
	SuggestNotInstalled SuggestFailure = "not-installed"
	// SuggestTimedOut means the CLI did not answer within Timeout.
	SuggestTimedOut SuggestFailure = "timed-out"
	// SuggestNoMatchingTitle means the CLI returned no policy-valid title.
	SuggestNoMatchingTitle SuggestFailure = "no-matching-title"
	// SuggestEmptyOutput means the CLI exited without writing a model answer.
	SuggestEmptyOutput SuggestFailure = "empty-output"
	// SuggestDeclined means the model explicitly chose to keep the title.
	SuggestDeclined SuggestFailure = "declined"
	// SuggestFailed means the CLI failed on its own terms, and Detail
	// carries its explanation verbatim.
	SuggestFailed SuggestFailure = "failed"
)

// SuggestError is what a failed suggestion returns. Command names the CLI, and
// Detail carries its process status or diagnostic output when available.
type SuggestError struct {
	Reason  SuggestFailure
	Command string
	Detail  string
}

// Error is the untranslated form, for a caller with no interface to render it.
func (e *SuggestError) Error() string {
	switch e.Reason {
	case SuggestNoCreatedAt:
		return "the session has no creation time"
	case SuggestNoTitles:
		return fmt.Sprintf("%s cannot write titles", e.Command)
	case SuggestNotInstalled:
		return fmt.Sprintf("%s is not installed", e.Command)
	case SuggestTimedOut:
		return fmt.Sprintf("%s timed out", e.Command)
	case SuggestNoMatchingTitle:
		return fmt.Sprintf("%s returned no title matching the policy", e.Command)
	case SuggestEmptyOutput:
		return fmt.Sprintf("%s returned empty output", e.Command)
	case SuggestDeclined:
		return fmt.Sprintf("%s chose to keep the current title", e.Command)
	default:
		return fmt.Sprintf("%s: %s", e.Command, e.Detail)
	}
}

// Suggest runs the configured agent once and returns a contract-valid title,
// or "" when the model explicitly declined. A missing or invalid response is
// an error, independent of whether the CLI reported a nonzero exit status.
func Suggest(ctx context.Context, cfg Config, req Request) (title string, suggestErr error) {
	// Missing creation times arrive in two shapes: a zero time from callers
	// that never had one, and Unix 0 from the index, which scans back as 1970
	// rather than a zero time. Either way the date cannot be proven, so this
	// check runs before anything that could spend a model call, and before the
	// CLI lookup so the refusal never depends on what is installed.
	if req.CreatedAt.Unix() <= 0 {
		return "", permanent(&SuggestError{Reason: SuggestNoCreatedAt})
	}
	providerID := NormalizeID(cfg.Provider)
	l, ok := launchers[providerID]
	if !ok {
		return "", permanent(&SuggestError{Reason: SuggestNoTitles, Command: cfg.Provider})
	}
	bin, err := exec.LookPath(l.command)
	if err != nil {
		return "", permanent(&SuggestError{Reason: SuggestNotInstalled, Command: l.command})
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	lang := ResolveLanguage(cfg.Language, req.Messages)
	prompt := BuildPrompt(req, lang)

	// Keep title runs outside the user's checkout and its project instructions.
	var dir, sessionID string
	if providerID == "opencode" || providerID == "opencode2" {
		if body, ok := openCodeGenerateBody(cfg, prompt); ok {
			text, supported, err := generateOpenCode(ctx, bin, l.command, body)
			if err != nil {
				return "", err
			}
			if supported {
				return titleFromOutput(l.command, text, "", lang)
			}
		}
		dir, err = openCodeWorkDir()
		if err != nil {
			return "", err
		}
		sessionID = newOpenCodeSessionID()
		defer func() {
			removeErr := removeOpenCodeSession(bin, dir, sessionID)
			dirErr := requireEmptyOpenCodeWorkDir(dir)
			if removeErr != nil || dirErr != nil {
				title = ""
				suggestErr = errors.Join(suggestErr, removeErr, dirErr)
			}
		}()
	} else {
		dir, err = os.MkdirTemp("", TempDirPrefix)
		if err != nil {
			return "", err
		}
		defer func() { _ = os.RemoveAll(dir) }()
	}

	var args []string
	if sessionID != "" {
		args = openCodeArgs(cfg, sessionID)
	} else {
		args = l.args(cfg, prompt)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if sessionID != "" || providerID == "qwen" {
		// OpenCode V2 reads piped prompts. Keep the selected launcher (it
		// may set the config directory and database), while keeping the
		// multiline prompt out of Windows .cmd argument expansion.
		cmd.Stdin = strings.NewReader(prompt)
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "CLICOLOR=0", "TERM=dumb")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", &SuggestError{Reason: SuggestTimedOut, Command: l.command}
		}
		detail := err.Error()
		if line := suggestionDiagnostic(stderr.String(), stdout.String()); line != "" {
			detail += ": " + line
		}
		return "", &SuggestError{Reason: SuggestFailed, Command: l.command, Detail: detail}
	}
	return titleFromOutput(l.command, stdout.String(), stderr.String(), lang)
}

func titleFromOutput(command, stdout, stderr string, lang Language) (string, error) {
	title, keep := cleanTitle(stdout, lang)
	if title != "" || keep {
		return title, nil
	}
	if detail := suggestionDiagnostic(stderr); detail != "" {
		return "", &SuggestError{Reason: SuggestFailed, Command: command, Detail: detail}
	}
	if suggestionDiagnostic(stdout) == "" {
		return "", &SuggestError{Reason: SuggestEmptyOutput, Command: command}
	}
	return "", &SuggestError{Reason: SuggestNoMatchingTitle, Command: command}
}

// OpenCode writes an agent/model banner ("> build · …") even if the actual
// request failed. Do not report that banner as the cause of a title failure.
func suggestionDiagnostic(sources ...string) string {
	for _, source := range sources {
		for _, line := range strings.Split(source, "\n") {
			line = normalizeLine(line)
			isBanner := strings.HasPrefix(line, "> ") && strings.Contains(line, " · ")
			if line != "" && !isBanner {
				return truncateRunes(line, 80)
			}
		}
	}
	return ""
}

// failureReason picks the one line worth showing in a status bar.
func failureReason(stderr, stdout string, err error) string {
	if line := suggestionDiagnostic(stderr, stdout); line != "" {
		return line
	}
	return err.Error()
}
