package provider

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/model"
)

type PathSpec struct {
	Label string
	Path  string
	Env   string
}

type SessionRef struct {
	ID          string
	Provider    string
	StoragePath string
	ProjectPath string
}

type DiscoverOpts struct {
	ProjectFilter string
	Limit         int
	// SkipUnchanged, when set, lets file-walking providers skip summarizing a
	// storage path whose Unix-seconds mtime already matches the index.
	SkipUnchanged func(storagePath string, mtime int64) bool
	// SkipSource is the precise variant used by the index. mtime is UnixNano;
	// size catches filesystems whose timestamp resolution is coarse.
	SkipSource func(storagePath string, mtime, size int64) bool
}

// SQLiteSourceStamp includes uncheckpointed WAL data in a database fingerprint.
func SQLiteSourceStamp(path string, main os.FileInfo) (time.Time, int64, error) {
	mtime, size := main.ModTime(), main.Size()
	// SQLite uses the resolved database name for sidecars, not a symlink
	// alias that may have a stale -wal beside it.
	info, err := os.Lstat(path)
	if err != nil {
		return time.Time{}, 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return time.Time{}, 0, err
		}
	}
	wal, err := os.Stat(path + "-wal")
	if os.IsNotExist(err) {
		return mtime, size, nil
	}
	if err != nil {
		return time.Time{}, 0, err
	}
	if wal.ModTime().After(mtime) {
		mtime = wal.ModTime()
	}
	return mtime, size + wal.Size(), nil
}

// RowFingerprint stamps one session inside a database that holds many. A stamp
// of the whole file changes whenever any session does, which makes every
// session look edited: each is read again and loses its indexed text.
func RowFingerprint(fields ...any) (mtime, size int64) {
	h := fnv.New64a()
	for _, field := range fields {
		text := fmt.Sprint(field)
		_, _ = h.Write([]byte(text))
		_, _ = h.Write([]byte{0})
		size += int64(len(text))
	}
	return int64(h.Sum64() >> 1), size
}

type WriteOpts struct {
	ProjectPath string
	DryRun      bool
}

type WriteResult struct {
	SessionID     string
	StoragePath   string
	ProjectPath   string
	AlreadyExists bool
}

type Provider interface {
	ID() string
	DisplayName() string
	DefaultPaths() []PathSpec
	Installed() bool
	Discover(ctx context.Context, opts DiscoverOpts) ([]model.Summary, error)
	Load(ctx context.Context, ref SessionRef) (*model.Conversation, error)
	Write(ctx context.Context, conv *model.Conversation, opts WriteOpts) (*WriteResult, error)
	SupportsResume() bool
	ResumeCommand(result WriteResult) string
}

// PreviewLoader lets providers with large native stores load a bounded recent
// preview without weakening full loads used by migration and verification.
type PreviewLoader interface {
	LoadPreview(context.Context, SessionRef, int) (*model.Conversation, error)
}

// ResumeEnsurer is implemented by targets that must register sessions in a local index (e.g. Codex threads DB).
type ResumeEnsurer interface {
	Provider
	EnsureResumable(conv *model.Conversation, ref WriteResult) error
}

// ResumeBlocker explains why an otherwise resumable provider cannot resume one
// particular session. This is distinct from SupportsResume: some native stores
// bind a session to state that can later become invalid, such as a working
// directory hash.
type ResumeBlocker interface {
	ResumeUnavailableReason(WriteResult) string
}

// WriteCleaner removes only the exact artifact returned by Write. Engines use
// it when post-write verification fails; providers must not perform broad scans.
type WriteCleaner interface {
	CleanupWrite(context.Context, WriteResult) error
}

// SessionDeleter is an explicit user-facing destructive capability. It is
// separate from WriteCleaner: rollback owns only an artifact just written by a
// failed migration, while deleting an existing session requires confirmation
// and may need to clean provider indexes as well as files.
type SessionDeleter interface {
	DeleteSession(context.Context, SessionRef) error
}

// ErrPartial marks a change that landed in the agent's own state but could not
// reach every surface that agent reads. The change is real and must not be
// reported as a failure; the caveat must not be swallowed either, because the
// person is looking at the surface that still shows the old value.
var ErrPartial = errors.New("applied with a caveat")

// SessionRenamer updates the title in the provider's native source of truth.
// another never stores private display aliases that disappear on refresh.
type SessionRenamer interface {
	RenameSession(context.Context, SessionRef, string) error
}

// NativeTitler reports the name a session holds in the agent's own store, or
// "" when it has none. A provider implements it when its summaries show a
// display fallback in place of a missing name, such as the first prompt:
// the title policy must not mistake that fallback for a name a person chose.
type NativeTitler interface {
	NativeTitle(context.Context, SessionRef) (string, error)
}

// SessionArchiver toggles a provider's native reversible archive state. It is
// intentionally separate from deletion: archived sessions remain recoverable.
type SessionArchiver interface {
	ArchiveSession(context.Context, SessionRef, bool) error
}

// RelocateMode selects whether the source session survives a relocate.
type RelocateMode string

const (
	// RelocateFork copies the session into the target directory and leaves the
	// source exactly where it was.
	RelocateFork RelocateMode = "fork"
	// RelocateMove carries the session itself into the target directory. The
	// old directory no longer has it.
	RelocateMove RelocateMode = "move"
)

func ParseRelocateMode(value string) (RelocateMode, error) {
	mode := RelocateMode(strings.ToLower(strings.TrimSpace(value)))
	if mode == "" {
		mode = RelocateFork
	}
	switch mode {
	case RelocateFork, RelocateMove:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid relocate mode %q (use fork or move)", value)
	}
}

type RelocateOpts struct {
	// Directory is an existing absolute path the session should belong to.
	Directory string
	Mode      RelocateMode
	DryRun    bool
}

type RelocateResult struct {
	SessionID   string
	StoragePath string
	ProjectPath string
	// Moved reports whether the source session was carried rather than copied.
	Moved bool
	// Pending reports a move the agent accepted but applies only once the
	// session's running turn reaches a boundary, so the old directory still
	// holds it for now.
	Pending bool
}

// SessionRelocator changes the project directory a session belongs to, in the
// provider's own state. Fork leaves the source untouched; move does not. A
// provider implements this only where it owns a native, verifiable contract —
// re-rendering the conversation through the portable model is migration, not
// relocation, and would silently drop tool calls and reasoning.
type SessionRelocator interface {
	RelocateSession(context.Context, SessionRef, RelocateOpts) (*RelocateResult, error)
	// SupportsRelocate reports per-mode support, because a provider may own a
	// native copy without owning a native move.
	SupportsRelocate(RelocateMode) bool
}

// SessionCapabilities describes native operations for one session. Composite
// providers use it when old and current storage generations have different
// contracts; callers should fall back to interface assertions when it is not
// implemented.
type SessionCapabilities struct {
	Rename, Archive, RelocateFork, RelocateMove, Delete, ReversibleDelete bool
}

type SessionCapabilityProvider interface {
	Capabilities(SessionRef) SessionCapabilities
}

// ErrRelocateUnsupported is returned when a provider cannot relocate at all, or
// cannot perform the requested mode.
var ErrRelocateUnsupported = errors.New("relocate is not supported")
