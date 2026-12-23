package main

// Installing and uninstalling: the exe is its own installer (see internal/install).

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"tunnelcontrol/internal/install"
	"tunnelcontrol/internal/monitor"
)

// launch is what main knows about how this process was started.
type launch struct {
	exe          string   // this exe ("" when unknown)
	afterUpdate  int      // started by the updater (pid of the old version)
	hidden       bool     // -hidden
	portable     bool     // -portable or TUNNELCONTROL_PORTABLE: never install
	force        bool     // -force: install even over a newer version
	passArgs     []string // explicit flags to hand on
	installedFrm string   // -installed-from: the updater-managed copy this one was moved from
	waitTimedOut bool     // the process it was told to wait for is still running: do not install this time
}

// selfInstall runs before the window. A copy started from anywhere but the install folder puts itself there,
// registers, stops any other running copy, starts the installed copy and returns true (this process then exits).
// When the same or a newer version is already installed it just starts that one. Anything that goes wrong leaves it
// running from where it is.
func selfInstall(l launch) bool {
	p := install.Default()
	if runtime.GOOS != "windows" || l.portable || os.Getenv("TUNNELCONTROL_PORTABLE") != "" || p.Dir == "" || l.exe == "" ||
		p.IsInstalled(l.exe) || l.waitTimedOut {
		return false
	}
	args := append([]string{}, l.passArgs...)
	if l.hidden {
		args = append(args, "-hidden")
	}
	exists := p.Exists()
	exeVer := ""
	if exists {
		exeVer = install.ExeVersion(p.Exe())
	}
	switch d, installed := install.Decide(exists, install.RegisteredVersion(), exeVer, version, l.force); d {
	case install.StartInstalled:
		log.Printf("version %s is already installed at %s; starting it", installed, p.Exe())
		return exec.Command(p.Exe(), args...).Start() == nil
	case install.RefuseNewer:
		msg := fmt.Sprintf("Tunnel Control %s is installed, which is newer than this copy (%s). The installed version "+
			"is kept and started. To replace it with this older copy, run this copy with -force.", installed, version)
		log.Print(msg)
		if !l.hidden {
			install.Tell(msg)
		}
		return exec.Command(p.Exe(), args...).Start() == nil
	}
	if err := p.Place(l.exe); err != nil {
		log.Printf("cannot install to %s: %v; running from %s", p.Dir, err, l.exe)
		return false
	}
	p.CarryRollback(l.exe)
	if err := p.Register(version); err != nil {
		log.Printf("cannot register with Add/Remove Programs: %v", err)
	}
	_ = install.MakeShortcut(install.ShortcutPath(), p.Exe())
	install.RepointShortcuts([]string{l.exe}, p.Exe())
	install.StopOthers() // an older copy still running would keep the single-instance lock
	pid := strconv.Itoa(os.Getpid())
	if l.afterUpdate > 0 { // moved by an update: keep the update's safety net
		args = append(args, "-after-update", pid)
	} else {
		args = append(args, "-after-install", pid)
	}
	args = append(args, "-installed-from", l.exe) // the copy it came from is tidied away once the installed one runs
	if err := exec.Command(p.Exe(), args...).Start(); err != nil {
		log.Printf("cannot start the installed copy: %v; running from %s", err, l.exe)
		return false
	}
	return true
}

// installedStart runs in the installed copy on every start: keeps the Add/Remove Programs entry (version, size) and
// the Start menu shortcut right, clears copies left by earlier installs, and removes the copy it was moved from.
func installedStart(l launch, mon *monitor.Monitor) {
	p := install.Default()
	if runtime.GOOS != "windows" || !p.IsInstalled(l.exe) {
		return
	}
	p.CleanReplaced()
	if err := p.Register(version); err != nil {
		mon.Note("warn", "install: cannot update the Add/Remove Programs entry: "+err.Error())
	}
	p.EnsureShortcut()
	if l.installedFrm != "" {
		where := install.DisplayName
		if install.MenuFolder != "" {
			where = install.MenuFolder + " › " + where
		}
		mon.Note("good", "install: installed at "+p.Exe()+" (Start menu: "+where+")")
	}
	// Tidy what the copy it was installed from left behind, once things settle.
	time.AfterFunc(10*time.Second, func() { tidyAfterInstall(p, l, mon) })
}

// tidyAfterInstall removes the copy this one was installed from, re-points shortcuts and start-up entries made for
// that copy at the installed one, stops tunnel ssh processes an earlier copy left running, and notes each thing it did.
func tidyAfterInstall(p install.Paths, l launch, mon *monitor.Monitor) {
	note := func(what string) { mon.Note("info", "install: "+what) }
	if pids := install.StopOrphanTunnels(); len(pids) > 0 { // first: they hold old log files open
		note(fmt.Sprintf("stopped %d tunnel ssh process(es) left running by an earlier copy", len(pids)))
		time.Sleep(time.Second)
	}
	if l.installedFrm == "" {
		return
	}
	exes := []string{l.installedFrm}
	for _, s := range install.RepointShortcuts(exes, p.Exe()) {
		note("shortcut now opens the installed copy: " + s)
	}
	for _, n := range install.RemoveRunEntriesFor(exes) {
		note("removed the old start-up entry " + n)
	}
	for _, f := range p.RemoveOldCopy(l.installedFrm) {
		note("removed the copy it was installed from, " + f)
	}
}

// uninstall is "-uninstall": it stops the app, removes the Start menu and desktop shortcuts, the start-with-Windows
// entry, the Add/Remove Programs entry and the install folder. Tunnels and settings (stateDir) stay unless purge.
func uninstall(stateDir string, quiet, purge bool) int {
	p := install.Default()
	kept := "Your tunnels and settings stay in " + stateDir + "."
	if purge {
		kept = "Your tunnels and settings in " + stateDir + " are removed too."
	}
	if !quiet && !install.Ask("Remove Tunnel Control from this computer?\n\nThis stops its tunnels. "+kept) {
		return 1
	}
	install.StopOthers()
	install.RemoveShortcutsTo(p.Exe())
	_ = p.SetStartWithWindows(false)
	if err := install.Unregister(); err != nil {
		log.Printf("cannot remove the Add/Remove Programs entry: %v", err)
	}
	if purge {
		_ = os.RemoveAll(stateDir)
	}
	if !quiet { // before the folder goes: this exe stays locked while the message is open
		install.Tell("Tunnel Control has been removed.")
	}
	exe, _ := os.Executable()
	if p.Dir != "" {
		if p.IsInstalled(exe) || install.SamePath(p.Dir, filepath.Dir(exe)) {
			_ = install.RemoveDirLater(p.Dir)
		} else {
			_ = os.RemoveAll(p.Dir)
		}
	}
	return 0
}
