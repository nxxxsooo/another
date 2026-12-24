package grok

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/util"
)

// sidecarName holds another's migration marker. Grok does not keep unknown
// summary fields, and its agent-host import keeps no per-message times, so what
// is lost lives beside the session, where `grok sessions delete` removes it
// too.
const sidecarName = "another-migration.json"

type sidecar struct {
	Marker   model.MigrationMeta `json:"marker"`
	Messages []sidecarMessage    `json:"messages"`
}

type sidecarMessage struct {
	ID        string     `json:"id"`
	Role      model.Role `json:"role"`
	SHA256    string     `json:"sha256"`
	Timestamp time.Time  `json:"timestamp,omitzero"`
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// writeSidecar records the imported messages; ids are how the store names them,
// in the same order.
func writeSidecar(dir string, marker model.MigrationMeta, messages []model.Message, ids []string) error {
	out := sidecar{Marker: marker}
	for i, m := range messages {
		out.Messages = append(out.Messages, sidecarMessage{ID: ids[i], Role: m.Role, SHA256: digest(m.Content), Timestamp: m.Timestamp})
	}
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return util.WriteFileAtomic(filepath.Join(dir, sidecarName), data, 0o600)
}

func readSidecar(dir string) (*sidecar, error) {
	path := filepath.Join(dir, sidecarName)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out sidecar
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &out, nil
}

func (s *sidecar) readOpts(limit int) readOpts {
	if s == nil {
		return readOpts{limit: limit}
	}
	imported := make(map[sidecarMessage]bool, len(s.Messages))
	for _, m := range s.Messages {
		imported[sidecarMessage{Role: m.Role, SHA256: m.SHA256}] = true
	}
	// What another imported is matched from the start, so it is read whole.
	return readOpts{
		literal: func(role model.Role, text string) bool {
			return imported[sidecarMessage{Role: role, SHA256: digest(text)}]
		},
		dropPlaceholder: len(s.Messages) > 0 && s.Messages[0].Role == model.RoleAssistant,
	}
}

// restoreTimestamps gives a message the time recorded for the same stored
// message. Where the store's name for it is shared, or its text has changed, the
// time stays zero.
func (s *sidecar) restoreTimestamps(messages []model.Message, ids []string) {
	recorded, seen := map[string]sidecarMessage{}, map[string]int{}
	for _, m := range s.Messages {
		if _, ok := recorded[m.ID]; ok {
			seen[m.ID] = 2
		}
		recorded[m.ID] = m
	}
	count := map[string]int{}
	for _, id := range ids {
		count[id]++
	}
	for i, id := range ids {
		m, ok := recorded[id]
		if ok && seen[id] < 2 && count[id] == 1 && m.Role == messages[i].Role && m.SHA256 == digest(messages[i].Content) {
			messages[i].Timestamp = m.Timestamp
		}
	}
}
