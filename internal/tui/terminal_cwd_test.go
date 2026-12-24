package tui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectoryReportEncodesProjectPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "项目 100%")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	got := directoryReport("mac.local", dir)
	body, ok := strings.CutPrefix(got, "\x1b]7;")
	if !ok || !strings.HasSuffix(body, "\a") {
		t.Fatalf("not an OSC 7 sequence: %q", got)
	}
	body = strings.TrimSuffix(body, "\a")
	if strings.ContainsAny(body, " 项") {
		t.Fatalf("path is not percent-encoded: %q", body)
	}
	u, err := url.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	want := "/" + strings.TrimPrefix(filepath.ToSlash(dir), "/")
	if u.Scheme != "file" || u.Host != "mac.local" || u.Path != want {
		t.Fatalf("got %q %q %q, want path %q", u.Scheme, u.Host, u.Path, want)
	}
}

func TestDirectoryReportSkipsUnusablePaths(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	for _, dir := range []string{"", "relative", missing} {
		if got := directoryReport("mac.local", dir); got != "" {
			t.Errorf("directoryReport(%q) = %q, want nothing", dir, got)
		}
	}
}
