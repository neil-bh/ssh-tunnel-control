// Package install puts Tunnel Control where a per-user Windows app belongs and takes it away again:
//
//   - the app lives at %LOCALAPPDATA%\Programs\Tunnel Control\TunnelControl.exe;
//   - the exe is its own installer: a copy started from anywhere else copies itself there and starts that copy;
//   - it is registered under HKCU\...\Uninstall\<appID> (Add/Remove Programs; appID and the publisher come from
//     build/brand.json), re-written on every start so the version shown is always right;
//   - "-uninstall" removes the Start menu entry, the start-with-Windows entry, the registry key and the folder.
//
// The file logic here is plain Go and tested on any OS; the registry, shortcut and process parts are in
// windows.go (stubs elsewhere).
package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	buildcfg "tunnelcontrol/build"
)

const (
	DisplayName = "Tunnel Control"
	ExeName     = "TunnelControl.exe"
	// RunValue is the value name under HKCU\...\Run for "start with Windows".
	RunValue = "Tunnel Control"
)

// Fixed when the app is built (build/brand.json).
var (
	AppID     = buildcfg.Current.AppID     // the Add/Remove Programs key
	Publisher = buildcfg.Current.Publisher // shown in Add/Remove Programs
	// MenuFolder is the Start menu folder; "" puts the shortcut at the top of the Start menu's Programs.
	MenuFolder = buildcfg.Current.StartMenuFolder
)

// Paths is one install location.
type Paths struct{ Dir string }

// Default is %LOCALAPPDATA%\Programs\Tunnel Control, or an empty Paths when LOCALAPPDATA is not set.
func Default() Paths {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return Paths{}
	}
	return Paths{Dir: filepath.Join(base, "Programs", DisplayName)}
}

// Exe is the installed exe's path.
func (p Paths) Exe() string { return filepath.Join(p.Dir, ExeName) }

// SamePath compares two Windows paths (case-insensitive, cleaned).
func SamePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// IsInstalled reports whether exe is the installed copy.
func (p Paths) IsInstalled(exe string) bool { return p.Dir != "" && SamePath(exe, p.Exe()) }

// Exists reports whether an installed copy is there.
func (p Paths) Exists() bool {
	if p.Dir == "" {
		return false
	}
	_, err := os.Stat(p.Exe())
	return err == nil
}

// Place copies src into the install folder as the installed exe. The copy already there may be running (Windows lets
// a running exe be renamed but not deleted), so it becomes the roll-back copy TunnelControl.old.exe, and the earlier
// roll-back copy becomes TunnelControl.prev.exe, the same way the updater swaps versions.
func (p Paths) Place(src string) error {
	if p.Dir == "" {
		return fmt.Errorf("no install folder (LOCALAPPDATA is not set)")
	}
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(p.Dir, "TunnelControl.install.exe")
	if err := CopyFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	dst := p.Exe()
	if _, err := os.Stat(dst); err != nil {
		return os.Rename(tmp, dst)
	}
	old := filepath.Join(p.Dir, "TunnelControl.old.exe")
	prev := filepath.Join(p.Dir, "TunnelControl.prev.exe")
	if _, err := os.Stat(old); err == nil {
		if os.Remove(prev) != nil {
			if _, err := os.Stat(prev); err == nil { // still running from there: move it out of the way
				_ = os.Rename(prev, filepath.Join(p.Dir, "TunnelControl.replaced-"+strconv.FormatInt(time.Now().UnixNano(), 36)+".exe"))
			}
		}
		if err := os.Rename(old, prev); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(dst, old); err != nil {
		_ = os.Rename(prev, old)
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	return nil
}

// RemoveDirCmdLine is the cmd.exe command line that removes dir after this process has exited: up to 30 tries a
// second apart, stopping once it is gone. cmd /c strips only the outermost quotes, so the inner ones survive; it must
// be passed as the raw command line (Go's argument quoting would escape the inner quotes).
func RemoveDirCmdLine(dir string) string {
	q := `"` + dir + `"`
	return `cmd.exe /c "for /l %i in (1,1,30) do (ping -n 2 127.0.0.1 >nul & rmdir /s /q ` + q +
		` 2>nul & if not exist ` + q + ` exit)"`
}

// CarryRollback copies the updater's roll-back copy (TunnelControl.old.exe beside src) into the install folder when
// the install folder has none, so Help > Roll back still works after moving.
func (p Paths) CarryRollback(src string) {
	old := filepath.Join(filepath.Dir(src), "TunnelControl.old.exe")
	dst := filepath.Join(p.Dir, "TunnelControl.old.exe")
	if _, err := os.Stat(old); err != nil {
		return
	}
	if _, err := os.Stat(dst); err == nil {
		return
	}
	if err := CopyFile(old, dst); err != nil {
		_ = os.Remove(dst)
	}
}

// CleanReplaced removes copies moved aside by earlier installs and a half-written install copy (any still running
// stays until next time).
func (p Paths) CleanReplaced() {
	if p.Dir == "" {
		return
	}
	old, _ := filepath.Glob(filepath.Join(p.Dir, "TunnelControl.replaced-*.exe"))
	for _, f := range old {
		_ = os.Remove(f)
	}
	_ = os.Remove(filepath.Join(p.Dir, "TunnelControl.install.exe"))
}

// RemoveOldCopy deletes the copy the app was installed from (TunnelControl.exe or a browser's "TunnelControl (N).exe",
// and any .old/.prev roll-back copies beside it), once it has stopped. It refuses any other name and anything inside
// the install folder itself, and reports what it removed.
func (p Paths) RemoveOldCopy(src string) []string {
	if src == "" || !IsDownloadName(filepath.Base(src)) || (p.Dir != "" && SamePath(filepath.Dir(src), p.Dir)) {
		return nil
	}
	var gone []string
	dir := filepath.Dir(src)
	for _, name := range []string{filepath.Base(src), "TunnelControl.old.exe", "TunnelControl.prev.exe"} {
		f := filepath.Join(dir, name)
		if os.Remove(f) == nil {
			gone = append(gone, f)
		}
	}
	return gone
}

// SizeKB is the install folder's size in KB, for Add/Remove Programs.
func (p Paths) SizeKB() uint32 {
	var total int64
	_ = filepath.Walk(p.Dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return uint32((total + 1023) / 1024)
}

// CopyFile copies src to dst (a plain copy: the browser's "downloaded from the internet" mark does not come along).
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

var downloadName = regexp.MustCompile(`(?i)^TunnelControl( \(\d{1,3}\))?\.exe$`)

// IsDownloadName reports whether name is how a browser saves a Tunnel Control download: TunnelControl.exe or
// TunnelControl (N).exe.
func IsDownloadName(name string) bool { return downloadName.MatchString(name) }
