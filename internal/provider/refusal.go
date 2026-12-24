package provider

import "errors"

// ErrRefused marks a change the provider declined to make, such as to a session
// its agent still holds open. Nothing was changed.
var ErrRefused = errors.New("refused")

type refusal struct{ error }

func (refusal) Is(target error) bool { return target == ErrRefused }

// Refuse marks err as ErrRefused without changing what the person reads.
func Refuse(err error) error { return refusal{err} }
