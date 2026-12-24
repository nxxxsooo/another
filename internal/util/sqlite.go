package util

import (
	"net/url"
	"path/filepath"
	"strings"
)

// SQLiteDSN names path to the sqlite driver as a file URI, so that a "?", "#"
// or "%" in a directory name is not read as part of a query.
func SQLiteDSN(path, query string) string {
	drive := len(path) > 1 && path[1] == ':'
	if !drive {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String()
}
