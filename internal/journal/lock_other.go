//go:build !(darwin || linux || freebsd || netbsd || openbsd || windows)

package journal

// lockFile does nothing where another has no advisory lock to take.
func lockFile(string) (func(), error) { return func() {}, nil }
