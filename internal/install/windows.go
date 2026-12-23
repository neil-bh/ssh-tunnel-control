//go:build windows

package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + AppID

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd
}

// Register writes (or re-writes) the Add/Remove Programs entry for the installed copy.
func (p Paths) Register(version string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer k.Close()
	exe := p.Exe()
	strs := map[string]string{
		"DisplayName":          DisplayName,
		"DisplayVersion":       version,
		"Publisher":            Publisher,
		"InstallLocation":      p.Dir,
		"DisplayIcon":          exe + ",0",
		"UninstallString":      `"` + exe + `" -uninstall`,
		"QuietUninstallString": `"` + exe + `" -uninstall -quiet`,
	}
	for name, v := range strs {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	if _, _, err := k.GetStringValue("InstallDate"); err != nil { // keep the first install's date
		_ = k.SetStringValue("InstallDate", time.Now().Format("20060102"))
	}
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = k.SetDWordValue("EstimatedSize", p.SizeKB())
	return nil
}

// RegisteredVersion is the DisplayVersion in Add/Remove Programs, or "" if not registered.
func RegisteredVersion() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("DisplayVersion")
	return v
}

// Unregister removes the Add/Remove Programs entry.
func Unregister() error {
	err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}

func menuDir() string {
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", MenuFolder)
}

// ShortcutPath is the Start menu shortcut.
func ShortcutPath() string { return filepath.Join(menuDir(), DisplayName+".lnk") }

// shortcutFolders are where a hand-made shortcut to the app may be: the desktop (local or OneDrive), the Startup
// folder and the taskbar pins.
const shortcutFolders = "@([Environment]::GetFolderPath('Desktop'),(Join-Path $env:USERPROFILE 'Desktop')," +
	"(Join-Path $env:USERPROFILE 'OneDrive\\Desktop'),[Environment]::GetFolderPath('Startup')," +
	"(Join-Path $env:APPDATA 'Microsoft\\Internet Explorer\\Quick Launch\\User Pinned\\TaskBar'))"

// psQuote makes a PowerShell single-quoted string. PowerShell also ends such a string at the typographic single
// quotes U+2018-U+201B, so those are doubled too.
func psQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if r == '\'' || (r >= '\u2018' && r <= '\u201B') {
			b.WriteRune(r)
		}
		b.WriteRune(r)
	}
	b.WriteByte('\'')
	return b.String()
}

// MakeShortcut writes lnk pointing at target (via the WScript.Shell COM object, through a hidden PowerShell).
func MakeShortcut(lnk, target string) error {
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	ps := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + psQuote(lnk) + ");$s.TargetPath=" + psQuote(target) +
		";$s.WorkingDirectory=" + psQuote(filepath.Dir(target)) + ";$s.Description=" + psQuote(DisplayName) + ";$s.Save()"
	return hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)).Run()
}

// EnsureShortcut makes the Start menu shortcut if it is missing.
func (p Paths) EnsureShortcut() {
	if _, err := os.Stat(ShortcutPath()); err != nil {
		_ = MakeShortcut(ShortcutPath(), p.Exe())
	}
}

// RepointShortcuts re-targets any shortcut in shortcutFolders (and the Start menu's Programs folder) that points at
// one of froms, so a shortcut made for an old location keeps working. It returns the shortcuts it changed.
func RepointShortcuts(froms []string, to string) []string {
	if len(froms) == 0 {
		return nil
	}
	var qs []string
	for _, f := range froms {
		qs = append(qs, psQuote(f))
	}
	ps := "$sh=New-Object -ComObject WScript.Shell;$from=@(" + strings.Join(qs, ",") + ");" +
		"foreach($d in (" + shortcutFolders + " + @([Environment]::GetFolderPath('Programs')))){" +
		"Get-ChildItem -LiteralPath $d -Filter *.lnk -ErrorAction SilentlyContinue | ForEach-Object {" +
		"$s=$sh.CreateShortcut($_.FullName); foreach($f in $from){ if($s.TargetPath -ieq $f){" +
		"$s.TargetPath=" + psQuote(to) + ";$s.WorkingDirectory=" + psQuote(filepath.Dir(to)) + ";$s.Save();Write-Output $_.FullName}}}}"
	out, _ := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)).Output()
	return uniqLines(string(out))
}

// RemoveRunEntriesFor deletes HKCU Run values (other than this app's own) whose command starts one of exes, and
// returns their names.
func RemoveRunEntriesFor(exes []string) []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadValueNames(0)
	var gone []string
	for _, n := range names {
		if n == RunValue {
			continue
		}
		v, _, err := k.GetStringValue(n)
		if err != nil {
			continue
		}
		lv := strings.ToLower(v)
		for _, e := range exes {
			if strings.Contains(lv, strings.ToLower(e)) {
				if k.DeleteValue(n) == nil {
					gone = append(gone, n)
				}
				break
			}
		}
	}
	return gone
}

// RemoveShortcutsTo deletes desktop shortcuts that point at target, and the Start menu shortcut (and its folder when
// empty).
func RemoveShortcutsTo(target string) {
	ps := "$sh=New-Object -ComObject WScript.Shell;" +
		"foreach($d in " + shortcutFolders + "){" +
		"Get-ChildItem -LiteralPath $d -Filter *.lnk -ErrorAction SilentlyContinue | ForEach-Object {" +
		"if($sh.CreateShortcut($_.FullName).TargetPath -ieq " + psQuote(target) + "){Remove-Item -LiteralPath $_.FullName}}}"
	_ = hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)).Run()
	_ = os.Remove(ShortcutPath())
	if MenuFolder != "" {
		_ = os.Remove(menuDir()) // only succeeds when empty
	}
}

func uniqLines(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

// StartsWithWindows reports whether the HKCU Run entry is there.
func StartsWithWindows() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(RunValue)
	return err == nil
}

// SetStartWithWindows adds or removes the HKCU Run entry (starting hidden in the tray).
func (p Paths) SetStartWithWindows(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(RunValue, `"`+p.Exe()+`" -hidden`)
	}
	if err := k.DeleteValue(RunValue); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

// StopOthers ends every other running TunnelControl.exe and the ssh processes it started (taskkill /T takes the
// whole tree, so no tunnel is left open).
func StopOthers() {
	out, _ := hidden(exec.Command("tasklist.exe", "/FI", "IMAGENAME eq "+ExeName, "/FO", "CSV", "/NH")).Output()
	me := os.Getpid()
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, ",")
		if len(f) < 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.Trim(strings.TrimSpace(f[1]), `"`))
		if err != nil || pid == me {
			continue
		}
		_ = hidden(exec.Command("taskkill.exe", "/F", "/T", "/PID", strconv.Itoa(pid))).Run()
	}
}

// tunnelSSHArgs is how the monitor starts each tunnel's ssh (internal/monitor/monitor.go); only ssh processes started
// exactly like this are ever stopped as orphans.
const tunnelSSHArgs = " -N -T -o BatchMode=yes -o ExitOnForwardFailure=yes -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -L 127.0.0.1:"

// StopOrphanTunnels ends tunnel ssh processes left running by a Tunnel Control that has gone (their parent is no
// longer a running TunnelControl.exe), and returns their pids. They hold old log files open and keep stale tunnels.
func StopOrphanTunnels() []string {
	ps := "$live=@{};Get-CimInstance Win32_Process -Filter \"Name='TunnelControl.exe'\" | ForEach-Object { $live[[int]$_.ProcessId]=1 };" +
		"Get-CimInstance Win32_Process -Filter \"Name='ssh.exe'\" | Where-Object { $_.CommandLine -and $_.CommandLine.Contains(" +
		psQuote(tunnelSSHArgs) + ") -and -not $live.ContainsKey([int]$_.ParentProcessId) } | ForEach-Object {" +
		"Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue; Write-Output $_.ProcessId }"
	out, _ := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)).Output()
	return uniqLines(string(out))
}

// RemoveDirLater deletes dir a few seconds after this process exits (a running exe cannot delete itself).
func RemoveDirLater(dir string) error {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: RemoveDirCmdLine(dir), HideWindow: true, CreationFlags: 0x08000000}
	cmd.Dir = os.TempDir()
	return cmd.Start()
}

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	pMessageBox = user32.NewProc("MessageBoxW")
)

// Ask shows a Yes/No box and reports Yes.
func Ask(text string) bool {
	const mbYesNo, mbIconQuestion, idYes = 0x4, 0x20, 6
	r := messageBox(text, mbYesNo|mbIconQuestion)
	return r == idYes
}

// Tell shows an information box.
func Tell(text string) { messageBox(text, 0x40) }

func messageBox(text string, flags uintptr) uintptr {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(DisplayName)
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
	return r
}
