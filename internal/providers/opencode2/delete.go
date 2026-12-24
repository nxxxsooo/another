package opencode2

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/nxxxsooo/another/internal/provider"
)

// HasSession reports whether this store holds the session.
func (p *Provider) HasSession(ctx context.Context, id string) bool {
	if !p.Installed() {
		return false
	}
	db, err := p.openRO()
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	var found int
	return db.QueryRowContext(ctx, `SELECT 1 FROM session_v2 WHERE id = ?`, id).Scan(&found) == nil
}

// PreflightDelete reads what the delete would take, which is the session and
// every child of it, and refuses when one of them is the running session or has
// a turn running in the shared service.
func (p *Provider) PreflightDelete(ctx context.Context, ref provider.SessionRef) error {
	if ref.ID == "" {
		return fmt.Errorf("OpenCode: missing session id")
	}
	db, err := p.openRO()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := provider.RefuseParentOfRunning(ctx, db, "session_v2", os.Getenv("OPENCODE_SESSION_ID"), ref.ID, p.Elsewhere); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `WITH RECURSIVE taken(id) AS (
  SELECT ? UNION SELECT child.id FROM session_v2 child JOIN taken ON child.parent_id = taken.id
) SELECT id FROM taken`, ref.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var taken []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		taken = append(taken, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	active, err := p.activeSessions(ctx)
	if err != nil {
		return provider.Refuse(fmt.Errorf("OpenCode delete: %w", err))
	}
	for _, id := range taken {
		if _, running := active[id]; running {
			return provider.Refuse(fmt.Errorf("OpenCode delete: session %s is running", id))
		}
	}
	return nil
}

// activeSessions asks the shared service which turns are running, which
// includes those started from other terminals.
func (p *Provider) activeSessions(ctx context.Context) (map[string]json.RawMessage, error) {
	out, err := p.apiOnce(ctx, "GET", "/api/session/active", nil)
	if err != nil {
		return nil, fmt.Errorf("cannot check running sessions: %w: %s", err, strings.TrimSpace(out))
	}
	var result struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.Data == nil {
		return nil, fmt.Errorf("cannot read OpenCode's running session status")
	}
	return result.Data, nil
}
