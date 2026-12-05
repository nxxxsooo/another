package tui

import (
	"context"
	_ "embed"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

//go:embed input_source.js
var inputSourceScript string

type inputSourceRunner func(args ...string) (string, error)
type inputSourceDoneMsg struct{}

// inputSources is owned by one TUI program. The mutex orders final restoration
// after any running command and stops queued commands from switching after exit.
type inputSources struct {
	mu       sync.Mutex
	run      inputSourceRunner
	started  bool
	closed   bool
	original string
}

func newInputSources(mode string) *inputSources {
	if runtime.GOOS != "darwin" || (mode != "" && mode != "auto") {
		return nil
	}
	return &inputSources{run: runInputSource}
}

func runInputSource(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", append([]string{"-l", "JavaScript", "-"}, args...)...)
	cmd.Stdin = strings.NewReader(inputSourceScript)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func (s *inputSources) asciiCmd() tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.closed && (!s.started || s.original != "") {
			previous, _ := s.run("ascii")
			if !s.started {
				s.original = previous
			}
			s.started = true
		}
		return inputSourceDoneMsg{}
	}
}

func (s *inputSources) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		if s.original != "" {
			_, _ = s.run("restore", s.original)
		}
	}
}
