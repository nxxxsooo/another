//go:build !darwin && !linux

package grok

// lockHeld has no probe here; active_sessions.json decides.
func lockHeld(string) (bool, error) { return false, nil }
