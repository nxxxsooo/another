package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

// parseHookPayload reads the JSON document an agent CLI pipes to a lifecycle
// hook and pulls out the one thing another needs: the session's own id, and
// whether the agent is done. The payload shapes differ per agent — agy spells
// the key conversationId and adds fullyIdle, claude-code and qwen spell
// session_id and qwen's Stop hook may carry stop_hook_active — so the keys
// are tried in order and the first hit wins.
//
// A missing fullyIdle reads as idle: an older CLI that never heard of the
// field still ended its turn, and refusing every one of those would make the
// hook useless. Only an explicit false on fullyIdle or an explicit true on
// stop_hook_active says the agent is still working.
func parseHookPayload(data []byte) (id string, idle bool, err error) {
	idle = true
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", false, fmt.Errorf("hook payload is not a JSON object: %w", err)
	}
	for _, key := range []string{"conversation_id", "conversationId", "session_id", "sessionId"} {
		if s, ok := payload[key].(string); ok && strings.TrimSpace(s) != "" {
			id = strings.TrimSpace(s)
			break
		}
	}
	if id == "" {
		return "", false, fmt.Errorf("hook payload carries no session id")
	}
	if b, ok := payload["fullyIdle"].(bool); ok {
		idle = b
	}
	if b, ok := payload["stop_hook_active"].(bool); ok && b {
		idle = false
	}
	return id, idle, nil
}

// fromGrok reports a payload Grok Build sent. It names the event in camelCase
// beside the snake_case keys it copies from Claude Code, which only sends the
// latter. The environment is not consulted: a Claude Code started from a Grok
// shell could inherit GROK_SESSION_ID.
func fromGrok(data []byte) bool {
	var payload struct {
		Event string `json:"hookEventName"`
	}
	return json.Unmarshal(data, &payload) == nil && payload.Event != ""
}
