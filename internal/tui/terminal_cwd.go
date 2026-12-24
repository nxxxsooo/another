package tui

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/charmbracelet/x/term"
)

// reportResumeDirectory tells a ghost-complete proxy inside Herdr where the
// agent is about to run. Herdr reads the folder of a terminal's foreground
// process, which there is the proxy, and the proxy only follows OSC 7. Shells
// send that from an interactive cd hook; the resume command's own cd has none.
// Everywhere else the agent's real working directory is already visible.
func reportResumeDirectory(w io.Writer, project string) {
	if os.Getenv("HC_TERMINAL_ID") == "" || os.Getenv("GHOST_COMPLETE_ACTIVE") == "" ||
		!term.IsTerminal(os.Stdout.Fd()) {
		return
	}
	host, _ := os.Hostname()
	fmt.Fprint(w, directoryReport(host, project))
}

// directoryReport is the OSC 7 sequence for dir, or nothing when dir is not an
// existing absolute directory: the resume command's cd would fail there too.
func directoryReport(host, dir string) string {
	if !filepath.IsAbs(dir) {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	path := filepath.ToSlash(dir)
	if path[0] != '/' {
		path = "/" + path
	}
	return "\x1b]7;" + (&url.URL{Scheme: "file", Host: host, Path: path}).String() + "\a"
}
