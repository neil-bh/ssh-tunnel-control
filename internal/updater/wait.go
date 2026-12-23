package updater

import "time"

// WaitForExit waits until process pid has exited, or the timeout passes. It reports whether the process is gone.
func WaitForExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	done := make(chan struct{})
	go func() {
		waitPid(pid)
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}
