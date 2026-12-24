package grok

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// agent is one running `grok agent stdio`, speaking newline-delimited JSON-RPC.
type agent interface {
	Call(ctx context.Context, method string, params, result any) error
	Close() error
}

// withAgent starts an initialized agent, runs fn, and always stops the agent
// before returning, so the store is settled. closeErr reports how it exited.
func (p *Provider) withAgent(ctx context.Context, fn func(agent) error) (closeErr, err error) {
	path, err := p.lookPath("grok")
	if err != nil {
		return nil, fmt.Errorf("the grok CLI is needed on PATH: %w", err)
	}
	a, err := p.startAgent(ctx, path)
	if err != nil {
		return nil, err
	}
	err = a.Call(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, nil)
	if err == nil {
		err = fn(a)
	}
	closeErr = a.Close()
	if err != nil {
		return closeErr, errors.Join(err, closeErr)
	}
	return closeErr, nil
}

// exitGrace is how long the agent has to leave once its stdin closes; tests
// shorten it.
var exitGrace = 15 * time.Second

const (
	// waitDelay is how long a cancelled child has before it is killed, and how
	// long an exited one's descendants may hold its output.
	waitDelay = 5 * time.Second
	// stderrLimit bounds what is kept of the agent's stderr for errors.
	stderrLimit = 4 << 10
)

// processAgent talks to the child through two goroutines: one that always reads,
// so the agent can never block on a full pipe, and one that writes, so no caller
// does.
type processAgent struct {
	stdin  io.WriteCloser
	stderr *tail
	stop   context.CancelFunc

	wake   chan struct{}
	quit   chan struct{}
	broken chan struct{} // the write side failed
	eof    chan struct{} // the read side ended
	done   chan struct{} // the process was waited for
	exit   error

	mu       sync.Mutex
	queue    [][]byte
	pending  map[string]chan rpcMessage
	writeErr error
	next     int
}

func (p *Provider) defaultStartAgent(ctx context.Context, path string) (agent, error) {
	ctx, stop := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, path, "agent", "--no-leader", "stdio")
	cmd.Env = append(os.Environ(), "GROK_HOME="+p.root)
	// Keep the caller's project hooks and configuration out of this run.
	if info, err := os.Stat(p.root); err == nil && info.IsDir() {
		cmd.Dir = p.root
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		stop()
		return nil, err
	}
	output, writer := io.Pipe()
	stderr := &tail{}
	cmd.Stdout, cmd.Stderr = writer, stderr
	ownGroup(cmd)
	// Cancelling closes stdin so the agent and its daemon can leave on their
	// own; WaitDelay kills an agent that does not.
	cmd.Cancel = stdin.Close
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		stop()
		return nil, fmt.Errorf("start grok agent: %w", err)
	}
	a := &processAgent{
		stdin: stdin, stderr: stderr, stop: stop, pending: map[string]chan rpcMessage{},
		wake: make(chan struct{}, 1), quit: make(chan struct{}), broken: make(chan struct{}),
		eof: make(chan struct{}), done: make(chan struct{}),
	}
	go func() {
		a.exit = cmd.Wait()
		// The agent's daemon ends itself when the agent does; this stops
		// anything else it started.
		_ = killGroup(cmd)
		_ = writer.Close()
		close(a.done)
	}()
	go a.read(output)
	go a.write()
	return a, nil
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"error"`
}

func (a *processAgent) read(output io.Reader) {
	defer close(a.eof)
	reader := bufio.NewReader(output)
	for {
		line, err := reader.ReadBytes('\n')
		var message rpcMessage
		if json.Unmarshal(line, &message) == nil {
			a.dispatch(message)
		}
		if err != nil {
			return
		}
	}
}

func (a *processAgent) dispatch(message rpcMessage) {
	if message.Method != "" {
		// another offers the agent nothing; refuse whatever it asks.
		if message.ID != nil {
			_ = a.send(map[string]any{"jsonrpc": "2.0", "id": message.ID, "error": map[string]any{"code": -32601, "message": "not supported"}})
		}
		return
	}
	a.mu.Lock()
	waiting := a.pending[string(message.ID)]
	delete(a.pending, string(message.ID))
	a.mu.Unlock()
	if waiting != nil {
		waiting <- message
	}
}

// send queues one message and never blocks.
func (a *processAgent) send(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.queue = append(a.queue, append(data, '\n'))
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return nil
}

func (a *processAgent) write() {
	for {
		select {
		case <-a.quit:
			return
		case <-a.wake:
		}
		a.mu.Lock()
		queue := a.queue
		a.queue = nil
		a.mu.Unlock()
		for _, data := range queue {
			// Closing stdin, or the process ending, releases a blocked write.
			if _, err := a.stdin.Write(data); err != nil {
				a.mu.Lock()
				a.writeErr = err
				a.mu.Unlock()
				close(a.broken)
				return
			}
		}
	}
}

func (a *processAgent) Call(ctx context.Context, method string, params, result any) error {
	response := make(chan rpcMessage, 1)
	a.mu.Lock()
	a.next++
	id := a.next
	a.pending[strconv.Itoa(id)] = response
	a.mu.Unlock()
	if err := a.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return a.failure(method, err)
	}
	answer := func(message rpcMessage) error {
		if message.Error != nil {
			return a.failure(method, fmt.Errorf("%s (%d) %s", message.Error.Message, message.Error.Code, message.Error.Data))
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(message.Result, result)
	}
	var err error
	select {
	case message := <-response:
		return answer(message)
	case <-ctx.Done():
		err = ctx.Err()
	case <-a.broken:
		a.mu.Lock()
		err = a.writeErr
		a.mu.Unlock()
	case <-a.eof:
		err = errors.New("the agent exited without answering")
	}
	// An answer already received still counts.
	select {
	case message := <-response:
		return answer(message)
	default:
		return a.failure(method, err)
	}
}

func (a *processAgent) failure(method string, err error) error {
	if text := a.stderr.String(); text != "" {
		return fmt.Errorf("%s: %w: %s", method, err, text)
	}
	return fmt.Errorf("%s: %w", method, err)
}

// Close ends the agent by closing its stdin and waits for the process.
func (a *processAgent) Close() error {
	defer a.stop()
	close(a.quit)
	// Not waited for: closing may itself wait on a blocked write.
	go func() { _ = a.stdin.Close() }()
	select {
	case <-a.done:
	case <-time.After(exitGrace):
		a.stop()
		<-a.done
	}
	if a.exit != nil {
		return a.failure("grok agent exit", a.exit)
	}
	return nil
}

// tail keeps the end of a stream.
type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if len(t.data) > stderrLimit {
		t.data = t.data[len(t.data)-stderrLimit:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.data))
}
