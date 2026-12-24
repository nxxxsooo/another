//go:build !windows

package grok

import "github.com/nxxxsooo/another/internal/util"

func processLiveness(pid int) util.Liveness { return util.ProcessLiveness(pid) }
