package omp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nxxxsooo/another/internal/config"
)

const (
	// AgentDirEnv overrides the OMP agent directory when no non-default profile is active.
	AgentDirEnv = "PI_CODING_AGENT_DIR"
	// ConfigDirEnv overrides the config folder name under the user's home directory (default ".omp").
	ConfigDirEnv = "PI_CONFIG_DIR"
	// ProfileEnv selects a named OMP profile under <root>/profiles/<profile>/agent.
	ProfileEnv = "OMP_PROFILE"
	// LegacyProfileEnv is the Pi-inherited profile environment variable.
	LegacyProfileEnv = "PI_PROFILE"
)

// AgentDir resolves the directory OMP keeps its sessions, extensions, and
// history.db in, following OMP's profile and environment precedence.
func AgentDir() string {
	cfgDir := strings.TrimSpace(os.Getenv(ConfigDirEnv))
	if cfgDir == "" {
		cfgDir = ".omp"
	}
	root := filepath.Join(config.HomeDir(), cfgDir)

	profile := strings.TrimSpace(os.Getenv(ProfileEnv))
	if profile == "" {
		profile = strings.TrimSpace(os.Getenv(LegacyProfileEnv))
	}
	if profile != "" && profile != "default" {
		return filepath.Join(root, "profiles", profile, "agent")
	}
	if dir := config.EnvRootOrDefault(AgentDirEnv, ""); dir != "" {
		return dir
	}
	return filepath.Join(root, "agent")
}

// encodeSessionDirName mirrors OMP's getDefaultSessionDirName:
//   - under resolved os.TempDir() -> "-tmp" or "-tmp-<rel>"
//   - under config.HomeDir() -> "-" or "-<rel>"
//   - otherwise -> "--<abs>--" with leading slashes stripped and /, \, : replaced by -
func encodeSessionDirName(cwd string) string {
	return encodeSessionDirNameFor(cwd, config.HomeDir(), os.TempDir())
}

func encodeSessionDirNameFor(cwd, homeDir, tempDir string) string {
	resolvedCWD := resolvePathWithAncestor(cwd)
	if resolvedCWD == "" {
		return "----"
	}
	if resolvedTemp := resolvePathWithAncestor(tempDir); resolvedTemp != "" {
		if rel, ok := underRoot(resolvedCWD, resolvedTemp); ok {
			if rel == "" {
				return "-tmp"
			}
			return "-tmp-" + encodePathSegment(rel)
		}
	}
	if resolvedHome := resolvePathWithAncestor(homeDir); resolvedHome != "" {
		if rel, ok := underRoot(resolvedCWD, resolvedHome); ok {
			if rel == "" {
				return "-"
			}
			return "-" + encodePathSegment(rel)
		}
	}
	trimmed := strings.TrimLeft(resolvedCWD, `/\`)
	return "--" + encodePathSegment(trimmed) + "--"
}

func encodePathSegment(s string) string {
	return strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(s)
}

func decodeSessionDirName(name string) string {
	switch {
	case name == "":
		return ""
	case name == "-tmp":
		return os.TempDir()
	case strings.HasPrefix(name, "-tmp-"):
		rest := strings.TrimPrefix(name, "-tmp-")
		return filepath.Join(os.TempDir(), strings.ReplaceAll(rest, "-", string(filepath.Separator)))
	case name == "-":
		return config.HomeDir()
	case strings.HasPrefix(name, "--") && strings.HasSuffix(name, "--"):
		trimmed := strings.TrimSuffix(strings.TrimPrefix(name, "--"), "--")
		if trimmed == "" {
			return ""
		}
		return "/" + strings.ReplaceAll(trimmed, "-", "/")
	case strings.HasPrefix(name, "-"):
		rest := name[1:]
		return filepath.Join(config.HomeDir(), strings.ReplaceAll(rest, "-", string(filepath.Separator)))
	default:
		return ""
	}
}

func resolvePathWithAncestor(p string) string {
	p = stripExtendedPrefix(strings.TrimSpace(p))
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(stripExtendedPrefix(resolved))
	}
	cur := p
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			out := stripExtendedPrefix(resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return filepath.Clean(out)
		}
	}
	return p
}

func stripExtendedPrefix(p string) string {
	if strings.HasPrefix(p, `\\?\UNC\`) {
		return `\\` + strings.TrimPrefix(p, `\\?\UNC\`)
	}
	return strings.TrimPrefix(p, `\\?\`)
}

func underRoot(path, root string) (string, bool) {
	if path == "" || root == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Clean(path), filepath.Clean(root)) {
			return "", true
		}
		return "", false
	}
	if rel == "." {
		return "", true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}
