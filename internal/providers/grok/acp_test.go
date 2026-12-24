package grok

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/util"
)

const fakeAgentEnv = "ANOTHER_TEST_GROK_AGENT"

// TestMain lets the test binary stand in for the grok binary, so the real
// process handling is exercised on every platform.
func TestMain(m *testing.M) {
	switch mode := os.Getenv(fakeAgentEnv); mode {
	case "":
		os.Exit(m.Run())
	case "sleep":
		time.Sleep(time.Minute)
	case "cli-hang", "cli-leave":
		// A descendant that keeps the output pipe open.
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), fakeAgentEnv+"=sleep")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(1)
		}
		_ = os.WriteFile(os.Getenv("ANOTHER_TEST_GROK_PID"), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		if mode == "cli-hang" {
			time.Sleep(time.Minute)
		}
	default:
		fakeStdio(mode)
	}
	os.Exit(0)
}

func fakeStdio(mode string) {
	// "flood" fills stdout before it reads anything.
	if mode == "flood" {
		for range 4000 {
			fmt.Printf("{\"jsonrpc\":\"2.0\",\"method\":\"session/update\",\"params\":\"%01000d\"}\n", 0)
		}
	}
	input := bufio.NewReaderSize(os.Stdin, 1<<20)
	type message struct {
		ID     int             `json:"id"`
		Method string          `json:"method"`
		Error  json.RawMessage `json:"error"`
	}
	read := func() (message, bool) {
		var m message
		line, err := input.ReadBytes('\n')
		return m, err == nil && json.Unmarshal(line, &m) == nil
	}
	for {
		request, ok := read()
		if !ok {
			return
		}
		switch request.Method {
		case "hang":
			// Stops reading stdin altogether.
			fmt.Fprintln(os.Stderr, "still working")
			time.Sleep(time.Minute)
		case "die":
			fmt.Fprintln(os.Stderr, "agent blew up")
			os.Exit(3)
		default:
			// A notification and a request of its own come first, and the
			// answer waits for that request to be refused.
			fmt.Println(`{"jsonrpc":"2.0","method":"session/update","params":{}}`)
			fmt.Println(`{"jsonrpc":"2.0","id":99,"method":"fs/read_text_file","params":{}}`)
			reply, ok := read()
			if !ok || reply.ID != 99 || reply.Error == nil {
				fmt.Fprintf(os.Stderr, "no refusal: %+v\n", reply)
				os.Exit(4)
			}
			if request.Method == "fail" {
				fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"error\":{\"code\":-32600,\"message\":\"bad\",\"data\":\"why\"}}\n", request.ID)
			} else {
				fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"home\":%q}}\n", request.ID, os.Getenv("GROK_HOME"))
			}
		}
	}
}

func startFake(t *testing.T, p *Provider) agent {
	t.Helper()
	self, err := os.Executable()
	must(t, err)
	a, err := p.defaultStartAgent(context.Background(), self)
	must(t, err)
	return a
}

// within fails instead of hanging when call does not return.
func within(t *testing.T, limit time.Duration, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("still running after %s", limit)
		return nil
	}
}

func TestAgentProcess(t *testing.T) {
	t.Setenv(fakeAgentEnv, "1")
	grace := exitGrace
	exitGrace = time.Second
	defer func() { exitGrace = grace }()
	p := NewAt(t.TempDir())

	a := startFake(t, p)
	var result struct {
		Home string `json:"home"`
	}
	must(t, a.Call(context.Background(), "ok", nil, &result))
	if result.Home != p.root {
		t.Fatalf("GROK_HOME = %q, want %q", result.Home, p.root)
	}
	if err := a.Call(context.Background(), "fail", nil, nil); err == nil || !strings.Contains(err.Error(), "why") {
		t.Fatalf("rpc error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := a.Call(ctx, "hang", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled call = %v", err)
	}
	// The agent no longer reads, so a large request cannot be written either.
	ctx, cancel = context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	err := within(t, 10*time.Second, func() error { return a.Call(ctx, "ok", strings.Repeat("x", 4<<20), nil) })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked write = %v", err)
	}
	if err := within(t, 30*time.Second, a.Close); err == nil {
		t.Fatal("an agent that had to be killed must be reported")
	}

	a = startFake(t, p)
	if err := a.Call(context.Background(), "die", nil, nil); err == nil || !strings.Contains(err.Error(), "agent blew up") {
		t.Fatalf("exit = %v", err)
	}
	if err := a.Close(); err == nil {
		t.Fatal("a failed exit must be reported")
	}
}

func TestAgentFloodingStdoutDoesNotStall(t *testing.T) {
	t.Setenv(fakeAgentEnv, "flood")
	a := startFake(t, NewAt(t.TempDir()))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	must(t, within(t, 30*time.Second, func() error { return a.Call(ctx, "ok", strings.Repeat("x", 4<<20), nil) }))
	must(t, a.Close())
}

func TestCLIIsBounded(t *testing.T) {
	self, err := os.Executable()
	must(t, err)
	for _, mode := range []string{"cli-leave", "cli-hang"} {
		t.Run(mode, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			t.Setenv(fakeAgentEnv, mode)
			t.Setenv("ANOTHER_TEST_GROK_PID", pidFile)
			p := NewAt(t.TempDir())
			p.cliTimeout = 2 * time.Second
			err := within(t, 30*time.Second, func() error { return p.defaultRunCLI(context.Background(), self) })
			if mode == "cli-leave" {
				must(t, err)
			} else if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("err = %v", err)
			}
			data, err := os.ReadFile(pidFile)
			must(t, err)
			pid, err := strconv.Atoi(string(data))
			must(t, err)
			if runtime.GOOS == "windows" {
				// Only the direct child is killed there. Stop the descendant
				// here, or it holds the test binary open after the run.
				if descendant, err := os.FindProcess(pid); err == nil {
					_ = descendant.Kill()
					_, _ = descendant.Wait()
				}
				return
			}
			for deadline := time.Now().Add(5 * time.Second); util.ProcessLiveness(pid) != util.ProcessGone; time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("descendant %d still running", pid)
				}
			}
		})
	}
}
