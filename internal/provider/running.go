package provider

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// RefuseParentOfRunning protects the running session from an agent whose delete
// takes a session's children with it. It walks up from current through the
// native table, archived rows included, and refuses when target is on the way
// or when the chain cannot be followed to a root. elsewhere reports whether
// another store of the same agent holds current, which a delete here cannot
// reach; it may be nil.
func RefuseParentOfRunning(ctx context.Context, db *sql.DB, table, current, target string, elsewhere func(context.Context, string) bool) error {
	if current == "" {
		return nil
	}
	if current == target {
		return Refuse(fmt.Errorf("refusing to delete %s: it is the session this process is running in", target))
	}
	query := `SELECT COALESCE(parent_id, '') FROM ` + table + ` WHERE id = ?`
	seen := map[string]bool{}
	for id := current; id != "" && !seen[id]; {
		seen[id] = true
		var parent string
		err := db.QueryRowContext(ctx, query, id).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) && id == current && elsewhere != nil && elsewhere(ctx, current) {
			return nil
		}
		if err != nil {
			return Refuse(fmt.Errorf("refusing to delete %s: cannot tell whether the running session %s is its child: %w", target, current, err))
		}
		if parent == target {
			return Refuse(fmt.Errorf("refusing to delete %s: the session this process is running in is its child", target))
		}
		id = parent
	}
	return nil
}
