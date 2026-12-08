package integrations

import (
	"os"
	"path/filepath"
	"strings"

	extension "github.com/nxxxsooo/another/integrations/omp-title-policy"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/providers/omp"
)

// OMP is the title-policy extension adapter for oh-my-pi.
const OMP = "omp-title-policy"

// OMPConfigDirEnv overrides OMP agent directory resolution for tests and
// non-standard installations.
const OMPConfigDirEnv = "ANOTHER_OMP_CONFIG_DIR"

// OMPConfigDir resolves OMP's agent directory, respecting ANOTHER_OMP_CONFIG_DIR
// and otherwise delegating to omp.AgentDir.
func OMPConfigDir() string {
	if dir := strings.TrimSpace(os.Getenv(OMPConfigDirEnv)); dir != "" {
		return config.ExpandPath(dir)
	}
	return omp.AgentDir()
}

// OMPDir returns the extension directory inside a resolved OMP agent directory.
func OMPDir(configDir string) string {
	return filepath.Join(configDir, "extensions", extension.DirName)
}

var ompBundle = bundle{
	Integration: OMP,
	Names:       extension.Names,
	Files:       extension.Files,
	Hashes:      extension.Hashes,
	Hash:        extension.Hash,
}

// OMPStatus reads the installed OMP extension and compares it with the shipped bundle.
func OMPStatus(configDir string) Status {
	return bundleStatus(configDir, OMPDir(configDir), ompBundle)
}

// InstallOMP writes the shipped OMP extension and its manifest into the resolved
// OMP agent directory.
func InstallOMP(status Status, version, language string, force bool) (Status, error) {
	if err := installBundle(status, ompBundle, version, language, force); err != nil {
		return status, err
	}
	return OMPStatus(status.ConfigDir), nil
}

// RemoveOMP removes only what another installed for OMP.
func RemoveOMP(status Status, force bool) error {
	return removeBundle(status, ompBundle, force)
}
