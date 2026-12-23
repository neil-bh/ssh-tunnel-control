//go:build windows

package monitor

import (
	"os/exec"
	"syscall"
)

// hideWindow stops child consoles (ssh, netstat) from flashing a window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// HideConsole is hideWindow for other packages (the updater's ssh).
func HideConsole(cmd *exec.Cmd) { hideWindow(cmd) }
