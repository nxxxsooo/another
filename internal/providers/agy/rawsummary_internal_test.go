package agy

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
)

func wire(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

var (
	// Fields another does not know, one per wire type.
	varintField  = []byte{2 << 3, 0xac, 0x02}
	fixed64Field = []byte{3<<3 | 1, 1, 2, 3, 4, 5, 6, 7, 8}
	fixed32Field = []byte{4<<3 | 5, 9, 9, 9, 9}
	stringField  = bytesField(16, []byte("kept"))
)

func TestRetitleSummaryBlobKeepsGroups(t *testing.T) {
	// Field 5 is a group holding its own field 1 and a nested group.
	group := wire([]byte{5<<3 | 3}, bytesField(1, []byte("inner")), []byte{6<<3 | 3, 6<<3 | 4}, []byte{5<<3 | 4})
	got, err := retitleSummaryBlob(wire(group, bytesField(1, []byte("old")), bytesField(15, group)), "new")
	want := wire(group, bytesField(1, []byte("new")), bytesField(15, wire(bytesField(1, []byte("new")), group)))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("got %x, %v\nwant %x", got, err, want)
	}
}

func TestRetitleSummaryBlob(t *testing.T) {
	cases := []struct {
		name, title string
		in, want    []byte
	}{
		{
			name: "both titles, unknown fields in place", title: "new",
			in: wire(varintField, bytesField(1, []byte("first prompt")), fixed64Field,
				bytesField(15, wire(varintField, bytesField(1, []byte("old")), stringField)), fixed32Field, stringField),
			want: wire(varintField, bytesField(1, []byte("new")), fixed64Field,
				bytesField(15, wire(varintField, bytesField(1, []byte("new")), stringField)), fixed32Field, stringField),
		},
		{
			name: "field 15 absent", title: "new",
			in:   wire(bytesField(1, []byte("old")), stringField),
			want: wire(bytesField(1, []byte("new")), stringField),
		},
		{
			name: "no title yet", title: "new",
			in:   wire(varintField, bytesField(15, stringField)),
			want: wire(bytesField(1, []byte("new")), varintField, bytesField(15, wire(bytesField(1, []byte("new")), stringField))),
		},
		{
			name: "lengths past one byte", title: string(bytes.Repeat([]byte("t"), 200)),
			in:   bytesField(1, []byte("old")),
			want: bytesField(1, bytes.Repeat([]byte("t"), 200)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := retitleSummaryBlob(tc.in, tc.title)
			if err != nil || !bytes.Equal(got, tc.want) {
				t.Fatalf("got %x, %v\nwant %x", got, err, tc.want)
			}
		})
	}
}

var malformedBlobs = map[string][]byte{
	"truncated length":    {1<<3 | 2, 40, 'x'},
	"truncated tag":       {0x80},
	"truncated fixed":     {3<<3 | 1, 1},
	"unterminated group":  {5<<3 | 3},
	"stray group end":     {5<<3 | 4},
	"mismatched group":    {5<<3 | 3, 6<<3 | 4},
	"field zero":          {0, 0},
	"title not a string":  {1 << 3, 1},
	"bad annotations":     bytesField(15, []byte{0x80}),
	"annotations numeric": {15 << 3, 1},
	"plain text":          []byte("not protobuf"),
}

func TestRetitleSummaryBlobRejectsMalformed(t *testing.T) {
	for name, blob := range malformedBlobs {
		if got, err := retitleSummaryBlob(blob, "new"); err == nil {
			t.Errorf("%s: got %x, want an error", name, got)
		}
	}
}

const renameID = "00000000-0000-4000-8000-0000000000b1"

func summaryDB(t *testing.T, schema string) (*Provider, *sql.DB) {
	t.Helper()
	p := &Provider{root: t.TempDir()}
	db, err := sql.Open("sqlite", filepath.Join(p.root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	return p, db
}

func insertSummary(t *testing.T, db *sql.DB, blob []byte) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO conversation_summaries (conversation_id, title, last_modified_time, workspace_uris, last_user_input_time, raw_summary)
VALUES (?, 'old', '', '[]', '', ?)`, renameID, blob); err != nil {
		t.Fatal(err)
	}
}

func readSummary(t *testing.T, db *sql.DB) (title string, blob []byte) {
	t.Helper()
	if err := db.QueryRow(`SELECT title, raw_summary FROM conversation_summaries WHERE conversation_id = ?`, renameID).Scan(&title, &blob); err != nil {
		t.Fatal(err)
	}
	return title, blob
}

func TestRenameSummaryRowBlobs(t *testing.T) {
	cases := map[string]struct{ in, want []byte }{
		"rewritten": {bytesField(1, []byte("old")), bytesField(1, []byte("new"))},
		"null":      {nil, nil},
		"empty":     {[]byte{}, []byte{}},
	}
	for name, blob := range malformedBlobs {
		cases[name] = struct{ in, want []byte }{blob, blob}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p, db := summaryDB(t, summariesSchema)
			insertSummary(t, db, tc.in)
			err := p.renameSummaryRow(context.Background(), renameID, "new")
			if _, malformed := malformedBlobs[name]; malformed != errors.Is(err, provider.ErrPartial) || !malformed && err != nil {
				t.Fatalf("error = %v", err)
			}
			title, got := readSummary(t, db)
			var null bool
			if err := db.QueryRow(`SELECT raw_summary IS NULL FROM conversation_summaries`).Scan(&null); err != nil {
				t.Fatal(err)
			}
			if title != "new" || !bytes.Equal(got, tc.want) || null != (tc.want == nil) {
				t.Fatalf("title = %q, raw_summary = %x, want %x", title, got, tc.want)
			}
		})
	}
}

func TestRenameSummaryRowReportsABlobThatWillNotSwap(t *testing.T) {
	p, db := summaryDB(t, summariesSchema)
	insertSummary(t, db, bytesField(1, []byte("old")))
	// The swap matching no row is what a concurrent rewrite looks like.
	if _, err := db.Exec(`CREATE TRIGGER busy BEFORE UPDATE OF raw_summary ON conversation_summaries BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	if err := p.renameSummaryRow(context.Background(), renameID, "new"); !errors.Is(err, provider.ErrPartial) {
		t.Fatalf("error = %v, want ErrPartial", err)
	}
}

func TestRenameSummaryRowWithoutTheColumnOrTable(t *testing.T) {
	p, db := summaryDB(t, `CREATE TABLE conversation_summaries (conversation_id text, title text)`)
	if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?, 'old')`, renameID); err != nil {
		t.Fatal(err)
	}
	if err := p.renameSummaryRow(context.Background(), renameID, "new"); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM conversation_summaries`).Scan(&title); err != nil || title != "new" {
		t.Fatalf("title = %q, %v", title, err)
	}

	empty, _ := summaryDB(t, `CREATE TABLE unrelated (x)`)
	if err := empty.renameSummaryRow(context.Background(), renameID, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(empty.summariesDBPath()); err != nil {
		t.Fatal(err)
	}
}
