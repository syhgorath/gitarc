//go:build windows

package gitengine

import (
	"os/exec"
	"syscall"
)

// hideConsoleWindow prevents child git/gh invocations from flashing a cmd.exe window
// when GitArc runs as a GUI desktop app on Windows.
func hideConsoleWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
