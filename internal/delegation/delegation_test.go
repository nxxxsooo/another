package delegation

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		name, text, parent string
		ok                 bool
	}{
		{"parent", "[another:delegated parent=opencode:ses_1]\nDo it.", "opencode:ses_1", true},
		{"no parent", "[another:delegated]\nDo it.", "", true},
		{"mode command first", "/plan [another:delegated parent=opencode:ses_1]\nDo it.", "opencode:ses_1", true},
		{"surrounding space", "\n  [another:delegated parent=opencode:ses_1]  \r\nDo it.", "opencode:ses_1", true},
		{"marker only", "[another:delegated parent=opencode:ses_1]", "opencode:ses_1", true},
		{"parent without provider", "[another:delegated parent=ses_1]\nDo it.", "", true},
		{"unknown fields ignored", "[another:delegated by=relay parent=opencode:ses_1]\nx", "opencode:ses_1", true},
		{"plain prompt", "Do it.", "", false},
		{"quoted later", "Look at this:\n[another:delegated parent=opencode:ses_1]", "", false},
		{"longer word", "[another:delegatedness]\nx", "", false},
		{"unterminated", "[another:delegated parent=opencode:ses_1\nx", "", false},
		{"slash command only", "/plan Do it.", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parent, ok := Parse(tc.text)
			if ok != tc.ok || parent != tc.parent {
				t.Fatalf("Parse(%q) = %q, %t; want %q, %t", tc.text, parent, ok, tc.parent, tc.ok)
			}
		})
	}
}

func TestLineRoundTrips(t *testing.T) {
	if parent, ok := Parse(Line("opencode", "ses_9") + "\nTask"); !ok || parent != "opencode:ses_9" {
		t.Fatalf("round trip = %q, %t", parent, ok)
	}
	if parent, ok := Parse(Line("", "") + "\nTask"); !ok || parent != "" {
		t.Fatalf("bare round trip = %q, %t", parent, ok)
	}
}

func TestTask(t *testing.T) {
	if got := Task("/plan [another:delegated parent=opencode:ses_1]\nSurvey the repo.\nMore."); got != "Survey the repo.\nMore." {
		t.Fatalf("Task = %q", got)
	}
	if got := Task("/plan Survey the repo."); got != "/plan Survey the repo." {
		t.Fatalf("unmarked text changed: %q", got)
	}
}
