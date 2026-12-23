package opencodeunified

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	v1 "github.com/nxxxsooo/another/internal/providers/opencode"
	v2 "github.com/nxxxsooo/another/internal/providers/opencode2"
)

func TestStrictLookupReadsADatabasePathWithURICharacters(t *testing.T) {
	names := []string{"a#b", "100%25 done", "with space #v2"}
	// Windows file names cannot hold a question mark.
	if runtime.GOOS != "windows" {
		names = append(names, "why?#not")
	}
	command, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), name)
			path := filepath.Join(root, "opencode.db")
			// Built under a plain name and renamed, so the fixture itself does
			// not depend on how a DSN reads the path.
			plain := filepath.Join(t.TempDir(), "plain.db")
			if err := createStore(plain, `CREATE TABLE session_v2 (id TEXT); INSERT INTO session_v2 VALUES ('two');
CREATE TABLE session (id TEXT); INSERT INTO session VALUES ('one')`); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(plain, path); err != nil {
				t.Fatal(err)
			}
			p := &Provider{backends: []backend{{p: v2.NewAt(path, command), path: path, v2: true}, {p: v1.NewAt(path, command), path: path}}}
			for marker, id := range map[string]string{"v2:": "two", "v1:": "one"} {
				ref := provider.SessionRef{ID: id, StoragePath: path + "#" + marker + id}
				if _, err := p.boundBackend(context.Background(), ref); err != nil {
					t.Errorf("%s: %v", marker, err)
				}
			}
			entries, err := os.ReadDir(filepath.Dir(root))
			if err != nil || len(entries) != 1 {
				t.Errorf("a stray database was created: %v, %v", entries, err)
			}
		})
	}
}
