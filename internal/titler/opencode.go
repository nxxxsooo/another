package titler

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// openCodeGeneratePath answers one prompt without a session. `opencode run`
// registers its working directory as a project, which then stays in the
// project picker; this endpoint leaves neither behind.
const openCodeGeneratePath = "/api/experimental/generate/text"

// openCodeGenerateBody returns false where the endpoint cannot carry the
// request. `api` takes its body only as an argument, and a Windows .cmd
// launcher would expand the prompt inside it.
func openCodeGenerateBody(cfg Config, prompt string) (string, bool) {
	if runtime.GOOS == "windows" {
		return "", false
	}
	type modelRef struct {
		ProviderID string `json:"providerID"`
		ID         string `json:"id"`
		Variant    string `json:"variant,omitempty"`
	}
	body := struct {
		Prompt string    `json:"prompt"`
		Model  *modelRef `json:"model,omitempty"`
	}{Prompt: prompt}
	if cfg.Model != "" {
		provider, id, ok := strings.Cut(cfg.Model, "/")
		if !ok {
			return "", false
		}
		id, variant, _ := strings.Cut(id, "#")
		body.Model = &modelRef{ProviderID: provider, ID: id, Variant: variant}
	}
	data, err := json.Marshal(body)
	return string(data), err == nil
}

// generateOpenCode reports supported=false when this OpenCode has no such
// route, so the caller can use a session instead.
func generateOpenCode(ctx context.Context, bin, command, body string) (text string, supported bool, err error) {
	cmd := exec.CommandContext(ctx, bin, "api", "POST", openCodeGeneratePath, "--data", body)
	// Keep title runs outside the user's checkout.
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "CLICOLOR=0", "TERM=dumb")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return "", true, &SuggestError{Reason: SuggestTimedOut, Command: command}
	}
	var response struct {
		Tag     string `json:"_tag"`
		Message string `json:"message"`
		Data    *struct {
			Text string `json:"text"`
		} `json:"data"`
	}
	decodeErr := json.Unmarshal(stdout.Bytes(), &response)
	if decodeErr == nil && response.Data != nil && runErr == nil {
		return response.Data.Text, true, nil
	}
	// A missing route is a bare 404; a missing model is a 404 with a typed body.
	if strings.TrimSpace(stdout.String()) == "" && strings.Contains(stderr.String(), "HTTP 404") {
		return "", false, nil
	}
	detail := response.Message
	if detail == "" {
		detail = response.Tag
	}
	if detail == "" {
		if runErr == nil {
			runErr = errors.New("unexpected OpenCode API response")
		}
		detail = failureReason(stderr.String(), stdout.String(), runErr)
	}
	return "", true, &SuggestError{Reason: SuggestFailed, Command: command, Detail: truncateRunes(normalizeLine(detail), 80)}
}

// OpenCode V2 accepts a caller-supplied ID beginning with "ses". Remembering
// it before starting the process lets us clean up even if it produces no output.
func newOpenCodeSessionID() string {
	var id [16]byte
	_, _ = rand.Read(id[:]) // Go 1.25's rand.Read cannot return an error.
	return fmt.Sprintf("ses_%x", id)
}

func openCodeArgs(cfg Config, sessionID string) []string {
	// Keep the synthetic title one word so cmd.exe preserves the quoting
	// around a launcher path containing spaces.
	args := []string{"run", "--archived", "--title", "another-title-suggestion", "--session", sessionID}
	if cfg.Model != "" {
		args = append(args, "--model", cfg.Model)
	}
	return args
}

// OpenCode persists one project per directory and caches services by location.
// Keep one location for both CLI names; eviction could interrupt a parallel run.
func openCodeWorkDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	const name = TempDirPrefix + "opencode"
	dir := filepath.Join(cache, "another", name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if filepath.Base(dir) != name {
		return "", fmt.Errorf("OpenCode titler directory resolved outside its reserved name: %q", dir)
	}
	return dir, requireEmptyOpenCodeWorkDir(dir)
}

func requireEmptyOpenCodeWorkDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("OpenCode titler directory is not empty: %q", dir)
	}
	return nil
}

func removeOpenCodeSession(bin, dir, sessionID string) error {
	action := "delete OpenCode titler session " + sessionID
	// Cleanup has its own deadline so cancellation of the run cannot skip it.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "api", "DELETE", "/api/session/"+sessionID)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", action, ctx.Err())
	}
	// A failed run may never have created the session. Only tolerate the
	// server's typed not-found response for this exact ID, not a missing route.
	for _, line := range strings.Split(string(out), "\n") {
		var response struct {
			Tag       string `json:"_tag"`
			SessionID string `json:"sessionID"`
		}
		if json.Unmarshal([]byte(line), &response) == nil && response.Tag == "SessionNotFoundError" && response.SessionID == sessionID {
			return nil
		}
	}
	// This route returns a silent 204. Some CLI versions print an HTTP
	// failure but still exit zero, so a nonempty response is also an error.
	if err == nil {
		if strings.TrimSpace(string(out)) == "" {
			return nil
		}
		err = errors.New("expected an empty OpenCode API response")
	}
	return fmt.Errorf("%s: %s", action, failureReason(string(out), "", err))
}
