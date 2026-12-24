//go:build !unix

package grok

import "os/exec"

// Only the child itself is stopped here; WaitDelay keeps a descendant that holds
// its output from stalling another.
func ownGroup(*exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error { return cmd.Process.Kill() }
