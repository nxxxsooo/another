// Package omptitle carries the OMP title-policy extension inside the another
// binary, mirroring integrations/pi-title-policy so the Go embed package lives
// beside the TypeScript it ships.
package omptitle

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"sort"
)

// DirName is the directory another installs into, under OMP's extensions
// directory. OMP discovers */index.ts modules natively.
const DirName = "another-title-policy"

//go:embed src/index.ts
var indexTS []byte

// Files is the extension as it must appear on disk, keyed by the path each
// file takes inside the installed directory.
func Files() map[string][]byte {
	return map[string][]byte{"index.ts": indexTS}
}

// Names lists the installed files in a stable order.
func Names() []string {
	files := Files()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Hashes reduces the shipped extension to SHA-256 hex digests for drift checks.
func Hashes() map[string]string {
	hashes := make(map[string]string, len(Files()))
	for name, content := range Files() {
		hashes[name] = Hash(content)
	}
	return hashes
}

func Hash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
