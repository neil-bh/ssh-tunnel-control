package install

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "/la")
	if got, want := Default().Exe(), filepath.Join("/la", "Programs", "Tunnel Control", "TunnelControl.exe"); got != want {
		t.Fatalf("exe %q want %q", got, want)
	}
	t.Setenv("LOCALAPPDATA", "")
	if Default().Dir != "" || Default().IsInstalled("x") {
		t.Fatal("no LOCALAPPDATA must mean no install folder")
	}
}

func TestPlaceFreshAndOver(t *testing.T) {
	root := t.TempDir()
	p := Paths{Dir: filepath.Join(root, "Programs", "Tunnel Control")}
	src := filepath.Join(root, "bin", ExeName)
	write(t, src, "v1")
	if err := p.Place(src); err != nil {
		t.Fatal(err)
	}
	if read(t, p.Exe()) != "v1" || !p.Exists() || !p.IsInstalled(p.Exe()) {
		t.Fatal("fresh install wrong")
	}
	write(t, src, "v2")
	if err := p.Place(src); err != nil {
		t.Fatal(err)
	}
	if read(t, p.Exe()) != "v2" {
		t.Fatal("not replaced")
	}
	if read(t, filepath.Join(p.Dir, "TunnelControl.old.exe")) != "v1" {
		t.Fatal("previous copy is not the roll-back copy")
	}
	write(t, src, "v3")
	if err := p.Place(src); err != nil {
		t.Fatal(err)
	}
	if read(t, p.Exe()) != "v3" || read(t, filepath.Join(p.Dir, "TunnelControl.old.exe")) != "v2" ||
		read(t, filepath.Join(p.Dir, "TunnelControl.prev.exe")) != "v1" {
		t.Fatal("roll-back chain wrong after a second install")
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "TunnelControl.install.exe")); err == nil {
		t.Fatal("temp copy left behind")
	}
}

func TestPlaceMissingSourceKeepsInstall(t *testing.T) {
	root := t.TempDir()
	p := Paths{Dir: root}
	write(t, p.Exe(), "good")
	if err := p.Place(filepath.Join(root, "nope.exe")); err == nil {
		t.Fatal("want error")
	}
	if read(t, p.Exe()) != "good" {
		t.Fatal("install damaged")
	}
}

func TestCarryRollback(t *testing.T) {
	root := t.TempDir()
	p := Paths{Dir: filepath.Join(root, "inst")}
	src := filepath.Join(root, "bin", ExeName)
	write(t, src, "new")
	write(t, filepath.Join(root, "bin", "TunnelControl.old.exe"), "old")
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p.CarryRollback(src)
	if read(t, filepath.Join(p.Dir, "TunnelControl.old.exe")) != "old" {
		t.Fatal("roll-back copy not carried")
	}
	write(t, filepath.Join(root, "bin", "TunnelControl.old.exe"), "other")
	p.CarryRollback(src)
	if read(t, filepath.Join(p.Dir, "TunnelControl.old.exe")) != "old" {
		t.Fatal("existing roll-back copy overwritten")
	}
}

func TestRemoveOldCopy(t *testing.T) {
	root := t.TempDir()
	p := Paths{Dir: filepath.Join(root, "inst")}
	bin := filepath.Join(root, "bin")
	for _, n := range []string{ExeName, "TunnelControl.old.exe", "TunnelControl.prev.exe", "other.exe"} {
		write(t, filepath.Join(bin, n), n)
	}
	if got := p.RemoveOldCopy(filepath.Join(bin, ExeName)); len(got) != 3 {
		t.Fatalf("removed %v", got)
	}
	if _, err := os.Stat(filepath.Join(bin, "other.exe")); err != nil {
		t.Fatal("removed an unrelated file")
	}
	// refuses the install folder itself and other names
	write(t, p.Exe(), "x")
	if got := p.RemoveOldCopy(p.Exe()); got != nil || !p.Exists() {
		t.Fatal("removed the installed copy")
	}
	if got := p.RemoveOldCopy(filepath.Join(bin, "other.exe")); got != nil {
		t.Fatal("removed a file not named TunnelControl.exe")
	}
}

func TestSizeKB(t *testing.T) {
	root := t.TempDir()
	p := Paths{Dir: root}
	write(t, p.Exe(), string(make([]byte, 2048)))
	if got := p.SizeKB(); got != 2 {
		t.Fatalf("size %d", got)
	}
}

func TestRemoveDirCmdLine(t *testing.T) {
	got := RemoveDirCmdLine(`C:\Users\N\AppData\Local\Programs\Tunnel Control`)
	want := `cmd.exe /c "for /l %i in (1,1,30) do (ping -n 2 127.0.0.1 >nul & rmdir /s /q "C:\Users\N\AppData\Local\Programs\Tunnel Control" 2>nul & if not exist "C:\Users\N\AppData\Local\Programs\Tunnel Control" exit)"`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestDownloadNames(t *testing.T) {
	for n, want := range map[string]bool{"TunnelControl.exe": true, "TunnelControl (1).exe": true, "tunnelcontrol (12).EXE": true,
		"TunnelControl (x).exe": false, "TunnelControlSetup.exe": false, "OtherApp.exe": false, "TunnelControl (1).exe.bak": false} {
		if IsDownloadName(n) != want {
			t.Errorf("%q: want %v", n, want)
		}
	}
	root := t.TempDir()
	dl := filepath.Join(root, "Downloads")
	for _, n := range []string{"OtherApp.exe", "notes.txt"} {
		write(t, filepath.Join(dl, n), n)
	}
	if got := (Paths{Dir: filepath.Join(root, "inst")}).RemoveOldCopy(filepath.Join(dl, "OtherApp.exe")); len(got) != 0 {
		t.Fatalf("removed a file that is not a Tunnel Control download: %v", got)
	}
	p := Paths{Dir: filepath.Join(root, "inst")}
	write(t, filepath.Join(dl, "TunnelControl (2).exe"), "x")
	if got := p.RemoveOldCopy(filepath.Join(dl, "TunnelControl (2).exe")); len(got) != 1 {
		t.Fatalf("source copy not removed: %v", got)
	}
}
