//go:build !windows

package monitor

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

// HideConsole is hideWindow for other packages (the updater's ssh).
func HideConsole(cmd *exec.Cmd) { hideWindow(cmd) }
