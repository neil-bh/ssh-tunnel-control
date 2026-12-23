//go:build !windows

package updater

import (
	"os"
	"syscall"
	"time"
)

// waitPid polls with signal 0 until pid is gone (Wait only works for our own children here).
func waitPid(pid int) {
	p, _ := os.FindProcess(pid)
	for p.Signal(syscall.Signal(0)) == nil {
		time.Sleep(100 * time.Millisecond)
	}
}
