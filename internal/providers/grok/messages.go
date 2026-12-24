package grok

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/util"
)

type rawMessage struct {
	Role            string          `json:"role"`
	Content         json.RawMessage `json:"content"`
	ProviderOptions struct {
		Cursor struct {
			IsSummary bool `json:"isSummary"`
		} `json:"cursor"`
	} `json:"providerOptions"`
}

// storedMessage turns one message blob into a portable message. Tool calls,
// tool results, reasoning, images, the system prompt, and injected context are
// not part of what the person and the model said.
func storedMessage(data []byte, literal literalFunc) (model.Message, bool) {
	var raw rawMessage
	if json.Unmarshal(data, &raw) != nil || raw.ProviderOptions.Cursor.IsSummary {
		return model.Message{}, false
	}
	return portableMessage(raw.Role, raw.Content, literal)
}

// literalFunc reports text another imported, which is shown exactly as written.
type literalFunc func(model.Role, string) bool

func portableMessage(roleName string, content json.RawMessage, literal literalFunc) (model.Message, bool) {
	var role model.Role
	switch roleName {
	case "user":
		role = model.RoleUser
	case "assistant":
		role = model.RoleAssistant
	default:
		return model.Message{}, false
	}
	var texts []string
	var single string
	if json.Unmarshal(content, &single) == nil {
		texts = []string{single}
	} else {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(content, &parts) != nil {
			return model.Message{}, false
		}
		for _, part := range parts {
			if part.Type == "text" {
				texts = append(texts, part.Text)
			}
		}
	}
	if raw := strings.Join(texts, "\n"); literal != nil && literal(role, raw) {
		return model.Message{Role: role, Content: raw}, true
	}
	visible := texts[:0]
	for _, text := range texts {
		if role == model.RoleUser {
			text = userText(text)
		}
		if strings.TrimSpace(text) != "" {
			visible = append(visible, text)
		}
	}
	if len(visible) == 0 {
		return model.Message{}, false
	}
	return model.Message{Role: role, Content: strings.Join(visible, "\n")}, true
}

var (
	// Blocks that can precede the prompt. The transcript joins them, and an
	// "[Image]" placeholder, into the same text as the prompt.
	leadingBlock = regexp.MustCompile(`(?s)^(?:(?:\[Image\]\s*)*<image_files>.*?</image_files>|<timestamp>.*?</timestamp>|<message_address>.*?</message_address>)`)
	// The blocks Grok was seen to inject as messages of their own. Any other
	// tag is the person's.
	injectedBlock = regexp.MustCompile(`^<(?:user_info|agent_skills|agent_transcripts|available_subagent_models|available_subagent_types|conversation_summary|dynamic_tools|dynamic_tool_catalog|git_status|rules|system_reminder)[ >]`)
)

func userText(text string) string {
	text = strings.TrimSpace(text)
	for {
		block := leadingBlock.FindString(text)
		if block == "" {
			break
		}
		text = strings.TrimSpace(text[len(block):])
	}
	if query, ok := strings.CutPrefix(text, "<user_query>"); ok {
		if end := strings.LastIndex(query, "</user_query>"); end >= 0 {
			query = query[:end]
		}
		return strings.TrimSpace(query)
	}
	if injectedBlock.MatchString(text) {
		return ""
	}
	return text
}

// transcriptPath finds the simplified JSONL copy under one store's directory,
// by session ID because the project directory's name is a lossy encoding of the
// workspace. It is empty when there is none.
func transcriptPath(store, id string) string {
	projects := filepath.Join(store, "projects")
	entries, err := os.ReadDir(projects)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		path := filepath.Join(projects, entry.Name(), "agent-transcripts", id, id+".jsonl")
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// readTranscript reads that copy.
func readTranscript(store, id string) ([]model.Message, error) {
	path := transcriptPath(store, id)
	if path == "" {
		return nil, nil
	}
	var out []model.Message
	err := util.ReadJSONLLines(path, 0, func(line []byte) error {
		var row struct {
			Role    string `json:"role"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &row) != nil {
			return nil
		}
		if message, ok := portableMessage(row.Role, row.Message.Content, nil); ok {
			out = append(out, message)
		}
		return nil
	})
	return out, err
}
