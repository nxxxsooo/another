package opencode2_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/opencode2"
)

// guardStub answers the running-session question with active and records any
// DELETE it is sent.
func guardStub(t *testing.T, active string) (p *opencode2.Provider, deleted func() bool, db *sql.DB) {
	t.Helper()
	requireShellStub(t)
	path := fixtureDB(t)
	capture := filepath.Join(t.TempDir(), "deleted")
	script := filepath.Join(t.TempDir(), "opencode2")
	body := "#!/bin/sh\nif [ \"$2\" = GET ]; then printf '%s\\n' \"$ACTIVE\"; exit 0; fi\nprintf x > \"$CAPTURE\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPTURE", capture)
	t.Setenv("ACTIVE", active)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return opencode2.NewAt(path, script), func() bool { _, err := os.Stat(capture); return err == nil }, db
}

// family adds child under the fixture session and grandchild under that. The
// middle one is archived, which keeps it out of another's index.
func family(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`ALTER TABLE session_v2 ADD COLUMN time_archived INTEGER`,
		`INSERT INTO session_v2 (id,project_id,parent_id,slug,directory,version,time_created,time_updated,time_archived) VALUES ('child','p','ses_fixture','c','/tmp','2',1,1,5)`,
		`INSERT INTO session_v2 (id,project_id,parent_id,slug,directory,version,time_created,time_updated) VALUES ('grandchild','p','child','g','/tmp','2',1,1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeleteReadsTheRunningSessionsAncestryFromTheStore(t *testing.T) {
	for name, current := range map[string]string{"under an archived child": "grandchild", "unknown to the store": "ses_elsewhere"} {
		t.Run(name, func(t *testing.T) {
			p, deleted, db := guardStub(t, `{"data":{}}`)
			family(t, db)
			t.Setenv("OPENCODE_SESSION_ID", current)
			err := p.DeleteSession(context.Background(), provider.SessionRef{ID: "ses_fixture"})
			if !errors.Is(err, provider.ErrRefused) || deleted() {
				t.Fatalf("error = %v, deleted = %v", err, deleted())
			}
		})
	}
}

func TestDeleteRefusesSessionsRunningInAnotherTerminal(t *testing.T) {
	for name, tc := range map[string]struct{ active, want string }{
		"the target":   {`{"data":{"ses_fixture":{}}}`, "is running"},
		"a descendant": {`{"data":{"grandchild":{}}}`, "is running"},
		"no answer":    {`HTTP 500`, "running session"},
	} {
		t.Run(name, func(t *testing.T) {
			p, deleted, db := guardStub(t, tc.active)
			family(t, db)
			ref := provider.SessionRef{ID: "ses_fixture"}
			for _, err := range []error{p.PreflightDelete(context.Background(), ref), p.DeleteSession(context.Background(), ref)} {
				if !errors.Is(err, provider.ErrRefused) || !strings.Contains(err.Error(), tc.want) || deleted() {
					t.Fatalf("error = %v, deleted = %v", err, deleted())
				}
			}
		})
	}
}
