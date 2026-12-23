package provider

import "errors"

// ErrSessionActive marks a refusal because the agent still holds the session
// open. Nothing was changed.
var ErrSessionActive = errors.New("session is active")

type activeSessionError struct{ error }

func (activeSessionError) Is(target error) bool { return target == ErrSessionActive }

// Active marks err as ErrSessionActive without changing what the person reads.
func Active(err error) error { return activeSessionError{err} }
