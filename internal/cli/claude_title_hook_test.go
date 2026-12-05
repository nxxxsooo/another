package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClaudeSessionEndPayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project with spaces", "transcript.jsonl")
	data, err := json.Marshal(map[string]string{"session_id": "session", "transcript_path": path, "reason": "other"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := readClaudeSessionEnd(strings.NewReader(string(data)))
	if err != nil || got.SessionID != "session" || got.TranscriptPath != path {
		t.Fatalf("payload = %+v, %v", got, err)
	}
	for _, bad := range []string{`{"sessionId":"wrong provider"}`, `{"session_id":null}`, `{"session_id":123}`, `{`, strings.Repeat(" ", 1<<20+1)} {
		if _, err := readClaudeSessionEnd(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted invalid input (length %d)", len(bad))
		}
	}
}

func TestClaudeRenameWorkerArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	for _, tc := range []struct {
		name, transcript string
		replace          bool
	}{
		{"automatic title", `{"type":"ai-title","title":"Claude's title"}`, true},
		{"text does not count", `{"type":"user","text":"{\"type\":\"custom-title\"}"}`, true},
		{"custom title", "{\"type\":\"ai-title\"}\n{ \"type\" : \"custom-title\", \"customTitle\": \"my title\" }\n", false},
		{"empty custom title row", `{"type":"custom-title"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.transcript), 0o600); err != nil {
				t.Fatal(err)
			}
			want := []string{"--from", "claude-code", "--auto", "--if-stale", "--allow-current", "--refresh"}
			if tc.replace {
				want = append(want, "--replace-native")
			}
			want = append(want, "--dry-run", "--", "session")
			if got := claudeTitleRenameArgs("session", path, true); !slices.Equal(got, want) {
				t.Fatalf("rename arguments = %q, want %q", got, want)
			}
		})
	}
	for _, unknown := range []string{"", filepath.Join(t.TempDir(), "missing.jsonl")} {
		if replace, err := claudeCanReplaceNative(unknown); replace || err == nil {
			t.Fatalf("missing transcript: replace=%t, error=%v", replace, err)
		}
	}
}
