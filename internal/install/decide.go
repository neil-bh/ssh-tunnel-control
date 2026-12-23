package install

import "tunnelcontrol/internal/updater"

// Decision is what a copy started outside the install folder does about the copy already installed.
type Decision int

const (
	// Install: nothing is installed, or this copy is newer (or -force was given): install this copy.
	Install Decision = iota
	// StartInstalled: the same version is installed: start that one.
	StartInstalled
	// RefuseNewer: a newer version is installed and -force was not given: leave it in place and start it.
	RefuseNewer
)

// Decide compares this copy's version with the installed one. The installed version is the newer of the two records
// of it, the Installed apps entry and the exe's own version resource, so a missing or stale registry entry never lets
// an older copy overwrite a newer exe. It also returns that installed version ("" when unknown).
func Decide(exists bool, registered, exeVersion, mine string, force bool) (Decision, string) {
	if !exists {
		return Install, ""
	}
	installed := registered
	if updater.CompareVersions(exeVersion, installed) > 0 {
		installed = exeVersion
	}
	if installed == "" {
		return Install, "" // an installed copy of no known version: replace it
	}
	switch c := updater.CompareVersions(installed, mine); {
	case c == 0:
		return StartInstalled, installed
	case c > 0 && !force:
		return RefuseNewer, installed
	}
	return Install, installed
}
