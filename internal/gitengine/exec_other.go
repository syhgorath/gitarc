//go:build !windows

package gitengine

import "os/exec"

func hideConsoleWindow(_ *exec.Cmd) {}
