package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestQwenStopPayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project with spaces", "transcript.jsonl")
	data, err := json.Marshal(map[string]any{
		"session_id":       "session",
		"transcript_path":  path,
		"stop_hook_active": false,
		"hook_event_name":  "Stop",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := readQwenStopPayload(strings.NewReader(string(data)))
	if err != nil || got.SessionID != "session" || got.TranscriptPath != path || !got.Idle {
		t.Fatalf("payload = %+v, %v", got, err)
	}

	active, err := readQwenStopPayload(strings.NewReader(`{"session_id":"s1","stop_hook_active":true}`))
	if err != nil || active.Idle {
		t.Fatalf("stop_hook_active=true payload = %+v, %v", active, err)
	}

	notIdle, err := readQwenStopPayload(strings.NewReader(`{"session_id":"s1","fullyIdle":false}`))
	if err != nil || notIdle.Idle {
		t.Fatalf("fullyIdle=false payload = %+v, %v", notIdle, err)
	}

	for _, bad := range []string{`{"session_id":"   "}`, `{"session_id":null}`, `{"session_id":123}`, `{`, strings.Repeat(" ", 1<<20+1)} {
		if _, err := readQwenStopPayload(strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted invalid input (length %d)", len(bad))
		}
	}
}

func TestQwenRenameWorkerArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	for _, tc := range []struct {
		name, transcript string
		replace          bool
	}{
		{"no custom_title", `{"uuid":"u1","parentUuid":null,"sessionId":"s1","type":"user","cwd":"/p","message":{"role":"user","parts":[{"text":"hi"}]}}`, true},
		{"auto title", `{"uuid":"t1","parentUuid":null,"sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Auto Name","titleSource":"auto"}}`, true},
		{"manual title", `{"uuid":"t1","parentUuid":null,"sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"My Name","titleSource":"manual"}}`, false},
		{"legacy title without source", `{"uuid":"t1","parentUuid":null,"sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Legacy Name"}}`, false},
		{"off-chain manual after auto with telemetry", strings.Join([]string{
			`{"uuid":"t1","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Auto Name","titleSource":"auto"}}`,
			`{"uuid":"t2","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Manual Name","titleSource":"manual"}}`,
			`{"uuid":"tel1","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"ui_telemetry","systemPayload":{"event":"end"}}`,
		}, "\n"), false},
		{"manual followed by empty auto stays manual", strings.Join([]string{
			`{"uuid":"t1","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Manual Name","titleSource":"manual"}}`,
			`{"uuid":"t2","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"  ","titleSource":"auto"}}`,
		}, "\n"), false},
		{"manual followed by auto allows replace", strings.Join([]string{
			`{"uuid":"t1","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Manual Name","titleSource":"manual"}}`,
			`{"uuid":"t2","parentUuid":"a1","sessionId":"s1","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Auto Name","titleSource":"auto"}}`,
		}, "\n"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.transcript+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			want := []string{"--from", "qwen", "--auto", "--if-stale", "--allow-current", "--refresh"}
			if tc.replace {
				want = append(want, "--replace-native")
			}
			want = append(want, "--dry-run", "--", "s1")
			if got := qwenTitleRenameArgs(context.Background(), "s1", path, true); !slices.Equal(got, want) {
				t.Fatalf("rename arguments = %q, want %q", got, want)
			}
		})
	}
}

func TestQwenRenameWorkerResolvesEmptyTranscriptPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("QWEN_HOME", home)
	chats := filepath.Join(home, "projects", "-p", "chats")
	if err := os.MkdirAll(chats, 0o700); err != nil {
		t.Fatal(err)
	}
	id := "s-resolve"
	sessionPath := filepath.Join(chats, id+".jsonl")
	if err := os.WriteFile(sessionPath, []byte(strings.Join([]string{
		`{"uuid":"u1","parentUuid":null,"sessionId":"s-resolve","type":"user","cwd":"/p","message":{"role":"user","parts":[{"text":"hi"}]}}`,
		`{"uuid":"t1","parentUuid":"u1","sessionId":"s-resolve","type":"system","subtype":"custom_title","systemPayload":{"customTitle":"Manual","titleSource":"manual"}}`,
	}, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantManual := []string{"--from", "qwen", "--auto", "--if-stale", "--allow-current", "--refresh", "--", id}
	if got := qwenTitleRenameArgs(context.Background(), id, "", false); !slices.Equal(got, wantManual) {
		t.Fatalf("resolved manual args = %q, want %q", got, wantManual)
	}

	if replace, err := qwenCanReplaceNative(context.Background(), "missing-id", ""); replace || err == nil {
		t.Fatalf("missing session: replace=%t, err=%v", replace, err)
	}
	if replace, err := qwenCanReplaceNative(context.Background(), id, filepath.Join(t.TempDir(), "missing.jsonl")); replace || err == nil {
		t.Fatalf("missing transcript: replace=%t, err=%v", replace, err)
	}
}

func TestQueueQwenTitleSkipsActiveAndInvalid(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "hook.log")
	t.Setenv("ANOTHER_TITLE_HOOK_LOG", logPath)

	if err := queueQwenTitle(strings.NewReader(`{"session_id":"s1","stop_hook_active":true}`), false); err != nil {
		t.Fatalf("active stop hook returned error: %v", err)
	}
	if err := queueQwenTitle(strings.NewReader(`not json`), false); err != nil {
		t.Fatalf("invalid payload returned error: %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "skip s1") || !strings.Contains(string(data), "skip:") {
		t.Fatalf("unexpected log contents:\n%s", data)
	}
}

func TestTitlePolicyCommandRegistersQwen(t *testing.T) {
	cmd, _, err := (&App{}).Root().Find([]string{"title-policy", "qwen"})
	if err != nil || cmd == nil || cmd.Name() != "qwen" {
		t.Fatalf("Find(title-policy qwen) = %v, %v", cmd, err)
	}
}
