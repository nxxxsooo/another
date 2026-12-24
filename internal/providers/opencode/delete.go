package opencode

import (
	"context"
	"os"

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
	return db.QueryRowContext(ctx, `SELECT 1 FROM session WHERE id = ?`, id).Scan(&found) == nil
}

// PreflightDelete refuses to take the running session down with its parent:
// OpenCode deletes a session's children with it.
func (p *Provider) PreflightDelete(ctx context.Context, ref provider.SessionRef) error {
	current := os.Getenv("OPENCODE_SESSION_ID")
	if current == "" {
		return nil
	}
	db, err := p.openRO()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if !sqliteColumnExists(db, "session", "parent_id") {
		return nil
	}
	return provider.RefuseParentOfRunning(ctx, db, "session", current, ref.ID, p.Elsewhere)
}
