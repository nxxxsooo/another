// Package grok reads Grok Build's three session stores: the classic one of the
// publicly installed CLI, the agent-host one of the unified build, and the
// separate one of the Grok Build desktop app, which the CLI cannot see.
package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nxxxsooo/another/internal/config"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/util"
)

const ProviderID = "grok"

const (
	untitled  = "(grok session)"
	storeName = "session.sqlite"

	cliStoreDir     = "agent-host"
	desktopStoreDir = "agent-host-daemon"

	desktopResumeReason = "Grok Build desktop app session: the grok CLI cannot open it, continue it in the app"
)

var (
	_ provider.PreviewLoader             = (*Provider)(nil)
	_ provider.SessionDeleter            = (*Provider)(nil)
	_ provider.DeletePreflighter         = (*Provider)(nil)
	_ provider.SessionRenamer            = (*Provider)(nil)
	_ provider.NativeTitler              = (*Provider)(nil)
	_ provider.WriteCleaner              = (*Provider)(nil)
	_ provider.ResumeBlocker             = (*Provider)(nil)
	_ provider.SessionCapabilityProvider = (*Provider)(nil)
)

// importOrigin is what Grok records on a session its import created.
const importOrigin = "migrated-from-renderer-cas"

// Provider adapts the stores. Reads go to the files; every change goes through
// the grok binary and touches only the two CLI stores.
type Provider struct {
	root       string
	lookPath   func(string) (string, error)
	runCLI     func(ctx context.Context, path string, args ...string) error
	startAgent func(ctx context.Context, path string) (agent, error)
	liveness   func(int) util.Liveness
	newID      func() string
	// Bounds grok's own commands; tests shorten it.
	cliTimeout time.Duration
}

// New returns a provider rooted at $GROK_HOME, or ~/.grok.
func New() *Provider {
	return NewAt(config.EnvRootOrDefault("GROK_HOME", filepath.Join(config.HomeDir(), ".grok")))
}

// NewAt returns a provider over an explicit Grok home.
func NewAt(root string) *Provider {
	p := &Provider{root: root, lookPath: exec.LookPath, liveness: processLiveness, newID: uuid.NewString, cliTimeout: time.Minute}
	p.runCLI = p.defaultRunCLI
	p.startAgent = p.defaultStartAgent
	return p
}

// WithCLI overrides how the grok binary is found and run.
func (p *Provider) WithCLI(lookPath func(string) (string, error), run func(context.Context, string, ...string) error) *Provider {
	p.lookPath, p.runCLI = lookPath, run
	return p
}

func (p *Provider) ID() string          { return ProviderID }
func (p *Provider) DisplayName() string { return "Grok Build" }

func (p *Provider) sessionsRoot() string { return filepath.Join(p.root, cliStoreDir, "sessions") }

func (p *Provider) desktopSessionsRoot() string {
	return filepath.Join(p.root, desktopStoreDir, "sessions")
}

func (p *Provider) DefaultPaths() []provider.PathSpec {
	return []provider.PathSpec{
		{Label: "sessions", Path: p.classicRoot(), Env: "GROK_HOME"},
		{Label: "agent-host sessions", Path: p.sessionsRoot(), Env: "GROK_HOME"},
		{Label: "desktop app sessions", Path: p.desktopSessionsRoot(), Env: "GROK_HOME"},
	}
}

func (p *Provider) Installed() bool {
	for _, root := range []string{p.classicRoot(), p.sessionsRoot(), p.desktopSessionsRoot()} {
		if _, err := os.Stat(root); err == nil {
			return true
		}
	}
	_, err := p.lookPath("grok")
	return err == nil
}

// sameDir compares two directories through symlinks and other aliases.
func sameDir(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// pointsAt reports whether a storage path is that of the session in dir.
func (p *Provider) pointsAt(storagePath, dir string) bool {
	return filepath.Base(storagePath) == filepath.Base(p.storagePath(dir)) && sameDir(filepath.Dir(storagePath), dir)
}

// realSession reports whether dir holds a session in place: neither it nor its
// files may be links leading somewhere else.
func realSession(dir string) bool {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return false
	}
	if info, err := os.Lstat(filepath.Join(dir, "meta.json")); err != nil || !info.Mode().IsRegular() {
		return false
	}
	info, err := os.Lstat(filepath.Join(dir, storeName))
	return os.IsNotExist(err) || err == nil && info.Mode().IsRegular()
}

// storeOf says which store a result's path lies in. A path under a directory
// that does not exist yet, as in a dry run, is taken for the CLI store.
func (p *Provider) storeOf(storagePath string) (desktop, foreign bool) {
	if storagePath == "" {
		return false, false
	}
	root := filepath.Dir(filepath.Dir(storagePath))
	if filepath.Base(storagePath) == updatesName {
		root = filepath.Dir(root)
		if sameDir(root, p.classicRoot()) {
			return false, false
		}
		_, err := os.Stat(root)
		return false, err == nil
	}
	switch {
	case sameDir(root, p.desktopSessionsRoot()):
		return true, false
	case sameDir(root, p.sessionsRoot()):
		return false, false
	}
	_, err := os.Stat(root)
	return false, err == nil
}

type sessionMeta struct {
	SessionID      string   `json:"sessionId"`
	CreatedAtMs    int64    `json:"createdAtMs"`
	UpdatedAtMs    int64    `json:"updatedAtMs"`
	Title          string   `json:"title"`
	IsArchived     bool     `json:"isArchived"`
	WorkspacePaths []string `json:"workspacePaths"`
	RootBlobID     string   `json:"latestRootBlobIdHex"`
	Origin         string   `json:"origin"`
}

func readMeta(dir string) (sessionMeta, error) {
	var meta sessionMeta
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, fmt.Errorf("parse %s: %w", filepath.Join(dir, "meta.json"), err)
	}
	return meta, nil
}

func (m sessionMeta) project() string {
	if len(m.WorkspacePaths) == 0 {
		return ""
	}
	path := m.WorkspacePaths[0]
	if !filepath.IsAbs(path) {
		return path
	}
	return util.NormalizeProjectPath(path)
}

func millis(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(value)
}

var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

// tombstoned reports a deletion recorded by the store that owns sessionsRoot.
func tombstoned(sessionsRoot, id string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(sessionsRoot), "deleted-sessions", id))
	return err == nil
}

// sourceStamp covers everything a summary is read from: the database, its WAL,
// meta.json, the files beside them, and the transcript that stands in for an
// unreadable database.
func sourceStamp(dir, transcript string) (time.Time, int64, error) {
	meta, err := os.Stat(filepath.Join(dir, "meta.json"))
	if err != nil {
		return time.Time{}, 0, err
	}
	mtime, size := meta.ModTime(), meta.Size()
	add := func(changed time.Time, bytes int64) {
		if changed.After(mtime) {
			mtime = changed
		}
		size += bytes
	}
	for _, path := range []string{
		filepath.Join(dir, sidecarName), filepath.Join(dir, "grok-imported-created-at"),
		filepath.Join(dir, "grok-imported-updated-at"), transcript,
	} {
		if info, err := os.Stat(path); err == nil {
			add(info.ModTime(), info.Size())
		}
	}
	store := filepath.Join(dir, storeName)
	info, err := os.Stat(store)
	if os.IsNotExist(err) {
		return mtime, size, nil
	}
	if err != nil {
		return time.Time{}, 0, err
	}
	stamp, storeSize, err := provider.SQLiteSourceStamp(store, info)
	if err != nil {
		return time.Time{}, 0, err
	}
	add(stamp, storeSize)
	return mtime, size, nil
}

func (p *Provider) Discover(ctx context.Context, opts provider.DiscoverOpts) ([]model.Summary, error) {
	var out []model.Summary
	// Should one ID exist in several stores, the agent-host copy wins over the
	// classic one, and either over the desktop app's.
	for _, store := range []func() ([]model.Summary, error){
		func() ([]model.Summary, error) { return p.discoverStore(ctx, p.desktopSessionsRoot(), 0, opts) },
		func() ([]model.Summary, error) { return p.discoverClassic(ctx, 1, opts) },
		func() ([]model.Summary, error) { return p.discoverStore(ctx, p.sessionsRoot(), 2, opts) },
	} {
		found, err := store()
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if opts.Limit > 0 && len(out) > opts.Limit {
		out = out[:opts.Limit]
	}
	return out, nil
}

func (p *Provider) discoverStore(ctx context.Context, root string, priority int, opts provider.DiscoverOpts) ([]model.Summary, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []model.Summary
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := entry.Name()
		if !entry.IsDir() || !sessionIDPattern.MatchString(id) || tombstoned(root, id) {
			continue
		}
		dir := filepath.Join(root, id)
		if !realSession(dir) {
			continue
		}
		sm, err := p.summarize(ctx, id, dir, opts)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		// One session that cannot be read, or has nothing to show, must not
		// hide the others.
		if err != nil || sm == nil {
			continue
		}
		sm.SourcePriority = priority
		out = append(out, *sm)
	}
	return out, nil
}

// summarize returns nil for a session that is not listed. Every session that
// stays listed is offered to the skip filters, readable or not, so that an
// incremental scan keeps its row.
func (p *Provider) summarize(ctx context.Context, id, dir string, opts provider.DiscoverOpts) (*model.Summary, error) {
	meta, metaErr := readMeta(dir)
	project := meta.project()
	// Archived sessions leave the list, as they do for other agents with a
	// native archive flag.
	if meta.IsArchived || metaErr == nil && opts.ProjectFilter != "" && !strings.Contains(project, opts.ProjectFilter) {
		return nil, nil
	}
	stamp, size, err := sourceStamp(dir, transcriptPath(filepath.Dir(filepath.Dir(dir)), id))
	if err != nil {
		return nil, err
	}
	storage := filepath.Join(dir, storeName)
	if opts.SkipSource != nil && opts.SkipSource(storage, stamp.UnixNano(), size) {
		return nil, nil
	}
	if opts.SkipSource == nil && opts.SkipUnchanged != nil && opts.SkipUnchanged(storage, stamp.Unix()) {
		return nil, nil
	}
	if metaErr != nil {
		return nil, metaErr
	}
	conv, err := p.load(ctx, id, dir, meta, 0)
	if err != nil {
		return nil, err
	}
	return &model.Summary{
		ID: id, Provider: ProviderID, ProjectPath: conv.ProjectPath, Title: conv.Title,
		CreatedAt: conv.CreatedAt, UpdatedAt: conv.UpdatedAt, MessageCount: conv.MessageCount,
		StoragePath: storage, SourceMtime: stamp.UnixNano(), SourceSize: size,
		Kind: model.SessionKindRoot, Migration: conv.Migration,
	}, nil
}

// sessionDir locates a session in one of this provider's stores. A storage
// path, when given, must name that very session: a row indexed from another
// Grok home must not reach the one with the same ID here.
func (p *Provider) sessionDir(ref provider.SessionRef) (string, error) {
	if !sessionIDPattern.MatchString(ref.ID) {
		return "", provider.ErrNotFound
	}
	classic, err := p.classicDirs(ref.ID)
	if err != nil {
		return "", err
	}
	dirs := append([]string{filepath.Join(p.sessionsRoot(), ref.ID)}, classic...)
	for _, dir := range append(dirs, filepath.Join(p.desktopSessionsRoot(), ref.ID)) {
		if ref.StoragePath != "" && !p.pointsAt(ref.StoragePath, dir) {
			continue
		}
		if p.isClassic(dir) {
			if realClassicSession(dir) && !p.classicTombstoned(ref.ID) {
				return dir, nil
			}
		} else if realSession(dir) && !tombstoned(filepath.Dir(dir), ref.ID) {
			return dir, nil
		}
	}
	return "", provider.ErrNotFound
}

func (p *Provider) Load(ctx context.Context, ref provider.SessionRef) (*model.Conversation, error) {
	return p.loadRef(ctx, ref, 0)
}

func (p *Provider) LoadPreview(ctx context.Context, ref provider.SessionRef, limit int) (*model.Conversation, error) {
	if limit <= 0 {
		limit = 40
	}
	return p.loadRef(ctx, ref, limit)
}

func (p *Provider) loadRef(ctx context.Context, ref provider.SessionRef, limit int) (*model.Conversation, error) {
	dir, err := p.sessionDir(ref)
	if err != nil {
		return nil, err
	}
	if p.isClassic(dir) {
		return p.loadClassic(ref.ID, dir, limit)
	}
	meta, err := readMeta(dir)
	if err != nil {
		return nil, err
	}
	return p.load(ctx, ref.ID, dir, meta, limit)
}

// load reads one session, keeping the last limit messages when limit > 0. The
// database is authoritative; the transcript stands in only when it cannot be
// read.
func (p *Provider) load(ctx context.Context, id, dir string, meta sessionMeta, limit int) (*model.Conversation, error) {
	created := importedTime(dir, "grok-imported-created-at")
	if created.IsZero() {
		created = millis(meta.CreatedAtMs)
	}
	updated := millis(meta.UpdatedAtMs)
	if updated.IsZero() {
		updated = importedTime(dir, "grok-imported-updated-at")
	}
	conv := &model.Conversation{
		ID: id, Provider: ProviderID, StoragePath: filepath.Join(dir, storeName),
		ProjectPath: meta.project(), Title: strings.TrimSpace(meta.Title),
		CreatedAt: created, UpdatedAt: updated,
	}
	migration, err := readSidecar(dir)
	if err != nil {
		return nil, err
	}
	stored, storeErr := readStore(ctx, conv.StoragePath, meta.RootBlobID, migration.readOpts(limit))
	if storeErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var err error
		stored = storedSession{}
		stored.messages, err = readTranscript(filepath.Dir(filepath.Dir(dir)), id)
		if err != nil {
			return nil, errors.Join(storeErr, err)
		}
		// Nothing to fall back to: report the store failure rather than an
		// empty session, so the index keeps what it has.
		if len(stored.messages) == 0 && !errors.Is(storeErr, os.ErrNotExist) {
			return nil, storeErr
		}
	}
	if migration != nil {
		conv.Migration = &migration.Marker
		// Without the store's names for them, the times cannot be placed.
		if stored.ids != nil {
			migration.restoreTimestamps(stored.messages, stored.ids)
		}
	}
	if limit > 0 && len(stored.messages) > limit {
		stored.messages = stored.messages[len(stored.messages)-limit:]
	}
	if len(stored.messages) == 0 {
		return nil, provider.ErrNotFound
	}
	conv.Messages, conv.MessageCount = stored.messages, len(stored.messages)
	if conv.Title == "" {
		conv.Title = strings.TrimSpace(stored.title)
	}
	if conv.Title == "" {
		picker := util.NewTitlePicker(80)
		for _, m := range conv.Messages {
			if m.Role == model.RoleUser {
				picker.Note(m.Content)
			}
		}
		conv.Title = picker.TitleOr(untitled)
	}
	if conv.UpdatedAt.IsZero() {
		conv.UpdatedAt = millis(stored.updatedAtMs)
	}
	if conv.UpdatedAt.IsZero() {
		conv.UpdatedAt = conv.CreatedAt
	}
	return conv, nil
}

// importedTime reads the times Grok keeps beside a session it imported, whose
// meta.json records the import instead.
func importedTime(dir, name string) time.Time {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return time.Time{}
	}
	value, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}
	}
	return value
}

func (p *Provider) SupportsResume() bool { return true }

func (p *Provider) ResumeUnavailableReason(r provider.WriteResult) string {
	switch desktop, foreign := p.storeOf(r.StoragePath); {
	case desktop:
		return desktopResumeReason
	case foreign:
		return "this session belongs to another Grok home; run another with that GROK_HOME to resume it"
	}
	return ""
}

func (p *Provider) ResumeCommand(r provider.WriteResult) string {
	if p.ResumeUnavailableReason(r) != "" {
		return ""
	}
	cmd := "grok --resume " + util.QuoteArg(r.SessionID)
	if !sameDir(p.root, filepath.Join(config.HomeDir(), ".grok")) {
		cmd = util.EnvAnd("GROK_HOME", p.root, cmd)
	}
	if r.ProjectPath != "" {
		return util.CdAnd(r.ProjectPath, cmd)
	}
	return cmd
}

// Capabilities leaves desktop app sessions read-only: the CLI cannot see them.
func (p *Provider) Capabilities(ref provider.SessionRef) provider.SessionCapabilities {
	if _, err := p.cliSession(ref); err != nil {
		return provider.SessionCapabilities{}
	}
	return provider.SessionCapabilities{Rename: true, Delete: true}
}

// cliSession resolves a ref to a session the grok binary can change: one in a
// CLI store of this home whose metadata agrees on its ID.
func (p *Provider) cliSession(ref provider.SessionRef) (string, error) {
	dir, err := p.sessionDir(ref)
	if err != nil {
		return "", fmt.Errorf("grok: no session %s in %s: %w", ref.ID, p.root, err)
	}
	if p.isClassic(dir) {
		if _, err := readClassicSummary(dir); err != nil {
			return "", err
		}
		return dir, nil
	}
	if !sameDir(filepath.Dir(dir), p.sessionsRoot()) {
		return "", fmt.Errorf("grok: %s belongs to the Grok Build desktop app; change it in the app", ref.ID)
	}
	meta, err := readMeta(dir)
	if err != nil {
		return "", err
	}
	if meta.SessionID != ref.ID {
		return "", fmt.Errorf("grok: %s names session %q, not %s", filepath.Join(dir, "meta.json"), meta.SessionID, ref.ID)
	}
	return dir, nil
}

// TitleIsManual reports a title set with /rename or through the rename method,
// which Grok records, in the summary or in a file of its own, and stops
// replacing itself.
func (p *Provider) TitleIsManual(ref provider.SessionRef) (bool, error) {
	dir, err := p.cliSession(ref)
	if err != nil {
		return false, err
	}
	if p.isClassic(dir) {
		summary, err := readClassicSummary(dir)
		return summary.TitleIsManual, err
	}
	_, err = os.Stat(filepath.Join(dir, "grok-manual-title"))
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

func (p *Provider) NativeTitle(ctx context.Context, ref provider.SessionRef) (string, error) {
	dir, err := p.sessionDir(ref)
	if err != nil {
		return "", err
	}
	if p.isClassic(dir) {
		summary, err := readClassicSummary(dir)
		return summary.title(), err
	}
	meta, err := readMeta(dir)
	if err != nil {
		return "", err
	}
	if title := strings.TrimSpace(meta.Title); title != "" {
		return title, nil
	}
	stored, err := readStore(ctx, filepath.Join(dir, storeName), meta.RootBlobID, readOpts{limit: 1})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(stored.title), nil
}

// DeleteSession runs `grok sessions delete`, which is permanent.
func (p *Provider) DeleteSession(ctx context.Context, ref provider.SessionRef) error {
	if err := p.PreflightDelete(ctx, ref); err != nil {
		return err
	}
	dir, err := p.cliSession(ref)
	if err != nil {
		return err
	}
	return p.deleteCLISession(ctx, ref.ID, dir)
}

// PreflightDelete reports why DeleteSession would refuse: the session is not
// in a CLI store of this home, or a running Grok has it open.
func (p *Provider) PreflightDelete(_ context.Context, ref provider.SessionRef) error {
	if _, err := p.cliSession(ref); err != nil {
		return err
	}
	return p.refuseOpenSession(ref.ID)
}

// refuseOpenSession stops a delete while a Grok process holds the session: by
// its ownership locks where they can be probed, and by the PID Grok lists in
// active_sessions.json. A PID that cannot be checked counts as running.
func (p *Provider) refuseOpenSession(id string) error {
	open := fmt.Errorf("grok: refusing to delete %s: a running Grok process has it open; close it there first", id)
	for _, kind := range []string{"session-leases", "session-writers"} {
		held, err := lockHeld(filepath.Join(p.root, cliStoreDir, kind, id+".lock"))
		if err != nil {
			return fmt.Errorf("grok: check whether %s is open: %w", id, err)
		}
		if held {
			return open
		}
	}
	data, err := os.ReadFile(filepath.Join(p.root, "active_sessions.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var active []struct {
		SessionID string `json:"session_id"`
		PID       int    `json:"pid"`
	}
	if err := json.Unmarshal(data, &active); err != nil {
		return fmt.Errorf("grok: check whether %s is open: parse active_sessions.json: %w", id, err)
	}
	for _, entry := range active {
		if entry.SessionID == id && p.liveness(entry.PID) != util.ProcessGone {
			return open
		}
	}
	return nil
}

// deleteCLISession has grok delete id, and checks that dir went when it is
// given.
func (p *Provider) deleteCLISession(ctx context.Context, id, dir string) error {
	path, err := p.lookPath("grok")
	if err != nil {
		return fmt.Errorf("grok: delete needs the grok CLI on PATH: %w", err)
	}
	if err := p.runCLI(ctx, path, "sessions", "delete", id); err != nil {
		return err
	}
	if dir == "" {
		return nil
	}
	if _, err := os.Stat(dir); err == nil && !tombstoned(p.sessionsRoot(), id) {
		return fmt.Errorf("grok: the CLI reported success but session %s is still in %s", id, filepath.Dir(dir))
	}
	return nil
}

func (p *Provider) defaultRunCLI(ctx context.Context, path string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, p.cliTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	// The CLI must act on the store another read, not on an inherited sandbox
	// home that New refused.
	cmd.Env = append(os.Environ(), "GROK_HOME="+p.root)
	output := &tail{}
	cmd.Stdout, cmd.Stderr = output, output
	ownGroup(cmd)
	cmd.Cancel = func() error { return killGroup(cmd) }
	// A descendant may keep the output open after grok has left.
	cmd.WaitDelay = waitDelay
	err := cmd.Run()
	if cmd.Process != nil {
		_ = killGroup(cmd)
	}
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("grok %s: %w: %s", strings.Join(args, " "), errors.Join(ctx.Err(), err), output.String())
	}
	return nil
}
