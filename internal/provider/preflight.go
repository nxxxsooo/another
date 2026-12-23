package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DeletePreflighter reports why DeleteSession would not delete ref, without
// changing anything. DeleteSession makes the same checks again itself.
type DeletePreflighter interface {
	PreflightDelete(context.Context, SessionRef) error
}

// ResolveInside refuses a path that, with every symlink followed, is not below
// root. A path that is not there is ErrNotFound.
func ResolveInside(root, path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("refusing to delete %s: it leads outside %s", path, root)
	}
	return nil
}

// RecentWrite is how long a transcript must have been quiet before it is
// deleted, for an agent that leaves no other sign of being open elsewhere.
const RecentWrite = 5 * time.Minute

// RefuseRecentlyWritten refuses a session whose transcript was just written.
func RefuseRecentlyWritten(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if time.Since(st.ModTime()) < RecentWrite {
		return Refuse(fmt.Errorf("%s was written in the last %d minutes and may be open in another terminal; try again later", filepath.Base(path), int(RecentWrite.Minutes())))
	}
	return nil
}
