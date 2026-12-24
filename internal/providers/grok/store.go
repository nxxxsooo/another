package grok

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nxxxsooo/another/internal/model"
	_ "modernc.org/sqlite"
)

const (
	blobKeyPrefix = "agentKv:blob:"
	// What Grok puts in front of an imported conversation that starts with a
	// reply: a message of its own, and the prompt of the turn holding it.
	importPlaceholder = "[Imported conversation continues below.]"
	promptPlaceholder = "(No prompt was recorded for this turn in the original session.)"
	// readBatch bounds how many list entries are fetched per query.
	readBatch = 64
)

type storedSession struct {
	messages []model.Message
	// ids names each message stably: the blob it came from, or for a reply in
	// a turn, the prompt's blob and the step's place after it.
	ids         []string
	title       string
	updatedAtMs int64
}

type readOpts struct {
	// limit keeps the last messages only; zero keeps all.
	limit   int
	literal literalFunc
	// dropPlaceholder is set when the conversation is known to have been
	// imported starting with a reply.
	dropPlaceholder bool
}

// afterManifest lets a test change the store between two reads.
var afterManifest func()

// openReadOnly uses a file: URI because SQLite ignores mode=ro on a plain path,
// and a read-write handle checkpoints the daemon's WAL when it closes.
// immutable reports that the WAL is being ignored.
func openReadOnly(ctx context.Context, path string) (db *sql.DB, immutable bool, err error) {
	db, err = openURI(path, "mode=ro")
	if err != nil {
		return nil, false, err
	}
	var version int
	err = db.QueryRowContext(ctx, `PRAGMA schema_version`).Scan(&version)
	if err == nil {
		return db, false, nil
	}
	_ = db.Close()
	// A cleanly closed WAL database may refuse a read-only open: "cannot open"
	// (14), or "readonly directory" (1544). immutable=1 ignores the WAL, so it
	// is safe only when there is none.
	closedCleanly := strings.Contains(err.Error(), "(14)") || strings.Contains(err.Error(), "(1544)")
	if hasWAL(path) || !closedCleanly {
		return nil, false, fmt.Errorf("grok: open %s: %w", path, err)
	}
	db, err = openURI(path, "immutable=1")
	return db, true, err
}

func hasWAL(path string) bool {
	_, err := os.Stat(path + "-wal")
	return !os.IsNotExist(err)
}

func openURI(path, mode string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	uri := url.URL{Scheme: "file", Path: slashed, RawQuery: mode + "&_pragma=busy_timeout(5000)"}
	return sql.Open("sqlite", uri.String())
}

// readStore reads the conversation in order, all from one snapshot.
func readStore(ctx context.Context, path, metaRoot string, opts readOpts) (storedSession, error) {
	if _, err := os.Stat(path); err != nil {
		return storedSession{}, err
	}
	for attempt := 0; ; attempt++ {
		db, immutable, err := openReadOnly(ctx, path)
		if err != nil {
			return storedSession{}, err
		}
		out, err := readSnapshot(ctx, db, path, metaRoot, opts)
		_ = db.Close()
		// A WAL that appeared meanwhile holds changes the read ignored.
		if immutable && attempt == 0 && hasWAL(path) {
			continue
		}
		return out, err
	}
}

func readSnapshot(ctx context.Context, db *sql.DB, path, metaRoot string, opts readOpts) (storedSession, error) {
	var out storedSession
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("grok: read %s: %w", path, err)
	}
	defer func() { _ = tx.Rollback() }()

	item := func(key string, target any) error {
		var value []byte
		err := tx.QueryRowContext(ctx, `SELECT value FROM ItemTable WHERE key = ?`, key).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(value, target)
	}
	var manifest struct {
		Version   int    `json:"manifestVersion"`
		Root      string `json:"latestRootBlobIdHex"`
		ListHeads struct {
			Prompt int `json:"prompt"`
			Turns  int `json:"turns"`
		} `json:"listHeads"`
	}
	if err := item("agentHost:sessionManifest", &manifest); err != nil {
		return out, fmt.Errorf("grok: read %s: %w", path, err)
	}
	if afterManifest != nil {
		afterManifest()
	}
	var listing struct {
		Title       string `json:"title"`
		UpdatedAtMs int64  `json:"updatedAtMs"`
	}
	if err := item("agentHost:listingProjection", &listing); err != nil {
		return out, fmt.Errorf("grok: read %s: %w", path, err)
	}
	out.title, out.updatedAtMs = listing.Title, listing.UpdatedAtMs
	r := &reader{ctx: ctx, tx: tx, path: path}

	var turns, prompts list
	switch manifest.Version {
	case 0, 1:
		// The root blob lists the message blobs (field 1) and turns (field 8).
		rootID := manifest.Root
		if rootID == "" {
			rootID = metaRoot
		}
		// A session that never had a turn points at the hash of nothing.
		empty := sha256.Sum256(nil)
		if rootID == "" || rootID == hex.EncodeToString(empty[:]) {
			return out, nil
		}
		root, err := r.blob(rootID)
		if err != nil {
			return out, err
		}
		fields, err := protoFields(root)
		if err != nil {
			return out, fmt.Errorf("grok: root blob in %s: %w", path, err)
		}
		prompts, turns = fixedList(references(fields, 1)), fixedList(references(fields, 8))
	case 2:
		// The "linear" layout of the desktop app: one row per entry.
		prompts = r.rowList("agentHost:prompt:", manifest.ListHeads.Prompt)
		turns = r.rowList("agentHost:turns:", manifest.ListHeads.Turns)
	default:
		return out, fmt.Errorf("grok: unsupported manifest version %d in %s", manifest.Version, path)
	}

	// The turns keep the whole conversation; the message list is what the model
	// is given, which compaction shortens. It stands in where there are none.
	entries, read := prompts, r.messages
	if turns.n > 0 {
		entries, read = turns, r.turns
	}
	lo := entries.n
	for lo > 0 && (opts.limit <= 0 || len(out.messages) < opts.limit) {
		hi := lo
		lo = max(0, hi-readBatch)
		refs, err := entries.fetch(lo, hi)
		if err != nil {
			return out, err
		}
		messages, ids, err := read(refs, opts.literal)
		if err != nil {
			return out, err
		}
		out.messages, out.ids = append(messages, out.messages...), append(ids, out.ids...)
	}
	if opts.dropPlaceholder && lo == 0 && len(out.messages) > 0 && out.messages[0].Role == model.RoleUser &&
		(out.messages[0].Content == importPlaceholder || out.messages[0].Content == promptPlaceholder) {
		out.messages, out.ids = out.messages[1:], out.ids[1:]
	}
	if opts.limit > 0 && len(out.messages) > opts.limit {
		drop := len(out.messages) - opts.limit
		out.messages, out.ids = out.messages[drop:], out.ids[drop:]
	}
	return out, nil
}

// list is an ordered list of blob IDs, fetched a range at a time.
type list struct {
	n     int
	fetch func(lo, hi int) ([]string, error)
}

func fixedList(refs []string) list {
	return list{n: len(refs), fetch: func(lo, hi int) ([]string, error) { return refs[lo:hi], nil }}
}

type reader struct {
	ctx  context.Context
	tx   *sql.Tx
	path string
}

// values reads several rows with one query; a missing row is an error.
func (r *reader) values(keys []string) (map[string][]byte, error) {
	out := make(map[string][]byte, len(keys))
	for chunk := range slices.Chunk(keys, 4*readBatch) {
		args := make([]any, len(chunk))
		for i, key := range chunk {
			args[i] = key
		}
		query := `SELECT key, value FROM cursorDiskKV WHERE key IN (?` + strings.Repeat(",?", len(chunk)-1) + `)`
		rows, err := r.tx.QueryContext(r.ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("grok: read %s: %w", r.path, err)
		}
		for rows.Next() {
			var key string
			var value []byte
			if err := rows.Scan(&key, &value); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("grok: read %s: %w", r.path, err)
			}
			out[key] = value
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, fmt.Errorf("grok: read %s: %w", r.path, err)
		}
	}
	for _, key := range keys {
		if _, ok := out[key]; !ok {
			return nil, fmt.Errorf("grok: %s is missing from %s", key, r.path)
		}
	}
	return out, nil
}

func (r *reader) blobs(ids []string) (map[string][]byte, error) {
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = blobKeyPrefix + id
	}
	values, err := r.values(keys)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(ids))
	for i, id := range ids {
		out[id] = values[keys[i]]
	}
	return out, nil
}

func (r *reader) blob(id string) ([]byte, error) {
	blobs, err := r.blobs([]string{id})
	return blobs[id], err
}

func (r *reader) rowList(prefix string, n int) list {
	return list{n: n, fetch: func(lo, hi int) ([]string, error) {
		keys := make([]string, 0, hi-lo)
		for i := lo; i < hi; i++ {
			keys = append(keys, fmt.Sprintf("%s%012d", prefix, i))
		}
		values, err := r.values(keys)
		if err != nil {
			return nil, err
		}
		refs := make([]string, len(keys))
		for i, key := range keys {
			refs[i] = hex.EncodeToString(values[key])
		}
		return refs, nil
	}}
}

// messages decodes entries of the message list.
func (r *reader) messages(refs []string, literal literalFunc) ([]model.Message, []string, error) {
	blobs, err := r.blobs(refs)
	if err != nil {
		return nil, nil, err
	}
	var out []model.Message
	var ids []string
	for _, ref := range refs {
		if message, ok := storedMessage(blobs[ref], literal); ok {
			out, ids = append(out, message), append(ids, ref)
		}
	}
	return out, ids, nil
}

// turns decodes turn blobs: {1: {1: prompt blob, 2: step blob...}}. A prompt is
// {1: text}; a step with {1: {1: text}} is a reply, and the other kinds are
// thinking and tool calls. The texts are what was said, without the context
// Grok adds for the model.
func (r *reader) turns(refs []string, _ literalFunc) ([]model.Message, []string, error) {
	blobs, err := r.blobs(refs)
	if err != nil {
		return nil, nil, err
	}
	type turn struct {
		prompt string
		steps  []string
	}
	var turns []turn
	var wanted []string
	for _, ref := range refs {
		outer, err := protoFields(blobs[ref])
		if err != nil {
			return nil, nil, fmt.Errorf("grok: turn blob in %s: %w", r.path, err)
		}
		for _, agentTurn := range outer {
			if agentTurn.number != 1 {
				continue
			}
			inner, err := protoFields(agentTurn.value)
			if err != nil {
				return nil, nil, fmt.Errorf("grok: turn blob in %s: %w", r.path, err)
			}
			var t turn
			if prompt := references(inner, 1); len(prompt) > 0 {
				t.prompt = prompt[0]
				wanted = append(wanted, t.prompt)
			}
			t.steps = references(inner, 2)
			wanted = append(wanted, t.steps...)
			turns = append(turns, t)
		}
	}
	parts, err := r.blobs(wanted)
	if err != nil {
		return nil, nil, err
	}
	var out []model.Message
	var ids []string
	add := func(role model.Role, id string, data []byte, path ...int) error {
		text, err := protoString(data, path...)
		if err != nil {
			return fmt.Errorf("grok: turn blob in %s: %w", r.path, err)
		}
		if strings.TrimSpace(text) != "" {
			out, ids = append(out, model.Message{Role: role, Content: text}), append(ids, id)
		}
		return nil
	}
	for _, t := range turns {
		if t.prompt != "" {
			if err := add(model.RoleUser, t.prompt, parts[t.prompt], 1); err != nil {
				return nil, nil, err
			}
		}
		for i, step := range t.steps {
			if err := add(model.RoleAssistant, t.prompt+"/"+strconv.Itoa(i), parts[step], 1, 1); err != nil {
				return nil, nil, err
			}
		}
	}
	return out, ids, nil
}

type protoField struct {
	number int
	// value is set for length-delimited fields only.
	value []byte
}

func protoFields(data []byte) ([]protoField, error) {
	var out []protoField
	malformed := errors.New("malformed protobuf")
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 {
			return nil, malformed
		}
		data = data[n:]
		var skip uint64
		switch tag & 7 {
		case 0:
			_, n = binary.Uvarint(data)
			if n <= 0 {
				return nil, malformed
			}
			skip = uint64(n)
		case 1:
			skip = 8
		case 2:
			length, size := binary.Uvarint(data)
			if size <= 0 || length > uint64(len(data)-size) {
				return nil, malformed
			}
			out = append(out, protoField{number: int(tag >> 3), value: data[size : size+int(length)]})
			skip = uint64(size) + length
		case 5:
			skip = 4
		default:
			return nil, malformed
		}
		if skip > uint64(len(data)) {
			return nil, malformed
		}
		data = data[skip:]
	}
	return out, nil
}

// references returns the blob IDs held by a repeated field.
func references(fields []protoField, number int) []string {
	var refs []string
	for _, f := range fields {
		if f.number == number && len(f.value) == sha256.Size {
			refs = append(refs, hex.EncodeToString(f.value))
		}
	}
	return refs
}

// protoString follows nested field numbers to a string, empty when absent.
func protoString(data []byte, path ...int) (string, error) {
	for _, number := range path {
		fields, err := protoFields(data)
		if err != nil {
			return "", err
		}
		data = nil
		for _, f := range fields {
			if f.number == number {
				data = f.value
			}
		}
	}
	return string(data), nil
}
