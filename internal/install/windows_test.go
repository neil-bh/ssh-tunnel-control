//go:build windows

package install

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// TestLiveRegistryAndShortcut touches the real HKCU and a temp shortcut, so it runs only with TC_LIVE=1 on Windows.
// It leaves the registry as it found it.
func TestLiveRegistryAndShortcut(t *testing.T) {
	if os.Getenv("TC_LIVE") != "1" {
		t.Skip("set TC_LIVE=1 to run against the real registry")
	}
	if RegisteredVersion() != "" {
		t.Skip("Tunnel Control is already registered here; not touching it")
	}
	root := t.TempDir()
	p := Paths{Dir: filepath.Join(root, "Tunnel Control")}
	write(t, p.Exe(), string(make([]byte, 5000)))
	if err := p.Register("9.9.9"); err != nil {
		t.Fatal(err)
	}
	defer Unregister()
	if RegisteredVersion() != "9.9.9" {
		t.Fatal("version not readable")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"DisplayName": DisplayName, "Publisher": Publisher, "InstallLocation": p.Dir,
		"UninstallString": `"` + p.Exe() + `" -uninstall`, "QuietUninstallString": `"` + p.Exe() + `" -uninstall -quiet`} {
		if got, _, err := k.GetStringValue(name); err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, err, want)
		}
	}
	if v, _, err := k.GetIntegerValue("EstimatedSize"); err != nil || v != 5 {
		t.Errorf("EstimatedSize %d %v", v, err)
	}
	if d, _, err := k.GetStringValue("InstallDate"); err != nil || len(d) != 8 {
		t.Errorf("InstallDate %q %v", d, err)
	}
	k.Close()
	if err := p.Register("9.9.10"); err != nil || RegisteredVersion() != "9.9.10" {
		t.Fatal("re-register did not update the version")
	}
	if err := Unregister(); err != nil || RegisteredVersion() != "" {
		t.Fatal("unregister failed")
	}
	if err := Unregister(); err != nil {
		t.Fatal("second unregister must be a no-op")
	}

	lnk := filepath.Join(root, "menu", DisplayName+".lnk")
	if err := MakeShortcut(lnk, p.Exe()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lnk); err != nil {
		t.Fatal("shortcut not written")
	}
}

// TestLiveRemoveDirLater checks the real cmd.exe removes a folder with a space in its name.
func TestLiveRemoveDirLater(t *testing.T) {
	if os.Getenv("TC_LIVE") != "1" {
		t.Skip("set TC_LIVE=1")
	}
	dir := filepath.Join(t.TempDir(), "Tunnel Control")
	write(t, filepath.Join(dir, ExeName), "x")
	if err := RemoveDirLater(dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := os.Stat(dir); err != nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("folder still there after 10 s")
}
