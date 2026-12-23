//go:build windows

package updater

import "os"

// waitPid blocks until pid exits. On Windows FindProcess opens a handle with SYNCHRONIZE, so Wait works for a
// process that is not our child; FindProcess fails when the process has already gone.
func waitPid(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	p.Wait()
	p.Release()
}
