// Package delegation recognizes sessions one agent started inside another on
// someone's behalf, such as an OpenCode relay running an Antigravity print
// run as a worker. Natively those runs are ordinary top-level sessions: the
// agent that ran them has no idea a parent exists. The tool that launches
// them says so instead, on the first line of the first prompt:
//
//	[another:delegated parent=opencode:ses_123]
//
// The parent is optional and names its provider, because the session that
// delegated the work usually belongs to a different agent.
package delegation

import "strings"

// Marker opens the line a launcher puts first in a delegated session's prompt.
const Marker = "[another:delegated"

// Line renders the marker for a parent session; launchers in Go use it, and
// it documents the exact form launchers in other languages must write.
func Line(parentProvider, parentID string) string {
	if parentProvider == "" || parentID == "" {
		return Marker + "]"
	}
	return Marker + " parent=" + parentProvider + ":" + parentID + "]"
}

// Parse reports whether the first user message of a session carries the
// marker, and returns the parent it names as "provider:id" ("" when none).
//
// The marker must open the message. Agents may put a mode command in front of
// what they were sent — Antigravity records a plan-mode prompt as "/plan …" —
// so one leading slash command on the same line is skipped. A real session
// that quotes the marker somewhere later stays a real session.
func Parse(text string) (parent string, ok bool) {
	line, _, _ := strings.Cut(skipCommand(text), "\n")
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, Marker) || !strings.HasSuffix(line, "]") {
		return "", false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(line, Marker), "]")
	if body != "" && !strings.HasPrefix(body, " ") {
		return "", false
	}
	for _, field := range strings.Fields(body) {
		key, value, found := strings.Cut(field, "=")
		if !found || key != "parent" {
			continue
		}
		provider, id, found := strings.Cut(value, ":")
		if found && provider != "" && id != "" {
			parent = value
		}
	}
	return parent, true
}

// Task returns a delegated prompt without its marker line and the mode command
// in front of it, so a title derived from the prompt names the task. Text
// without the marker is returned unchanged.
func Task(text string) string {
	if _, ok := Parse(text); !ok {
		return text
	}
	_, after, _ := strings.Cut(skipCommand(text), "\n")
	return strings.TrimSpace(after)
}

func skipCommand(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return text
	}
	end := strings.IndexAny(text, " \t\n")
	if end < 0 {
		return text
	}
	return strings.TrimLeft(text[end:], " \t")
}
