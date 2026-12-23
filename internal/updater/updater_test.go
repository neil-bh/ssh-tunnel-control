package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.5.0", "1.4.2", 1},
		{"1.4.2", "1.5.0", -1},
		{"1.5.0", "1.5.0", 0},
		{"1.10.0", "1.9.9", 1},
		{"2.0.0", "1.99.99", 1},
		{"1.5.1", "dev", 1},
		{"dev", "1.5.1", -1},
		{"v1.5.1", "1.5.1", 0},
		{"1.5", "1.4.0", -1}, // not x.y.z: never newer
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseRelease(t *testing.T) {
	good := `{"version":"1.5.1","sha256":"` + strings.Repeat("AB", 32) + `","notes":" Notes "}`
	r, err := ParseRelease([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1.5.1" || r.SHA256 != strings.Repeat("ab", 32) || r.Notes != "Notes" {
		t.Fatalf("parsed %+v", r)
	}
	for _, bad := range []string{
		`not json`,
		`{"version":"1.5","sha256":"` + strings.Repeat("ab", 32) + `"}`,
		`{"version":"1.5.1","sha256":"abc"}`,
		`{"version":"1.5.1"}`,
	} {
		if _, err := ParseRelease([]byte(bad)); err == nil {
			t.Errorf("ParseRelease(%s) accepted", bad)
		}
	}
}

// fakeServer serves release.json and the exe from memory in place of ssh.
type fakeServer struct {
	json  string
	exe   []byte
	fail  error
	calls []string
}

func (f *fakeServer) run(_ context.Context, out io.Writer, args ...string) error {
	cmd := args[len(args)-1]
	f.calls = append(f.calls, strings.Join(args, " "))
	if f.fail != nil {
		return f.fail
	}
	switch cmd {
	case "cat " + ReleaseDir + "/release.json":
		_, err := io.WriteString(out, f.json)
		return err
	case "cat " + ReleaseDir + "/TunnelControl.exe":
		_, err := out.Write(f.exe)
		return err
	}
	return fmt.Errorf("unexpected command %q", cmd)
}

func setup(t *testing.T, current string, exe []byte, sum string) (*Updater, *fakeServer, string) {
	t.Helper()
	dir := t.TempDir()
	exePath := filepath.Join(dir, "TunnelControl.exe")
	if err := os.WriteFile(exePath, []byte("running "+current), 0o755); err != nil {
		t.Fatal(err)
	}
	if sum == "" {
		h := sha256.Sum256(exe)
		sum = hex.EncodeToString(h[:])
	}
	fd := &fakeServer{json: `{"version":"1.5.1","sha256":"` + sum + `","notes":"Notes only."}`, exe: exe}
	u := &Updater{Current: current, ExePath: exePath, Host: func() string { return "my-server" }, Run: fd.run}
	u.st.Current = current
	return u, fd, dir
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheckAndInstall(t *testing.T) {
	u, fd, dir := setup(t, "1.5.0", []byte("new 1.5.1"), "")
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Available || st.Latest != "1.5.1" || st.Notes != "Notes only." || st.LastCheck.IsZero() {
		t.Fatalf("status %+v", st)
	}
	if !strings.Contains(fd.calls[0], "ClearAllForwardings=yes") || !strings.Contains(fd.calls[0], "my-server") {
		t.Fatalf("ssh args %q", fd.calls[0])
	}
	if st.CanRollBack {
		t.Fatal("no rollback copy yet")
	}
	if _, err := u.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "TunnelControl.exe")); got != "new 1.5.1" {
		t.Fatalf("exe now %q", got)
	}
	if got := read(t, filepath.Join(dir, "TunnelControl.old.exe")); got != "running 1.5.0" {
		t.Fatalf("old now %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "TunnelControl.new.exe")); !os.IsNotExist(err) {
		t.Fatal("new.exe should have been moved into place")
	}
	if !u.Status().CanRollBack || !u.Status().Installing {
		t.Fatalf("status after prepare %+v", u.Status())
	}

	// A rollback is refused while the install still holds the slot.
	if err := u.RollBack(); err == nil {
		t.Fatal("rollback must wait for the install")
	}
}

// The restart into the new version failed: the running version goes back, the bad build is dropped, the earlier
// rollback copy returns and the bad version is not offered again.
func TestRevertAfterFailedStart(t *testing.T) {
	u, _, dir := setup(t, "1.5.0", []byte("new 1.5.1"), "")
	u.SkipFile = filepath.Join(dir, "skip")
	os.WriteFile(filepath.Join(dir, "TunnelControl.old.exe"), []byte("older 1.4.2"), 0o755)
	u.Check(context.Background())
	if _, err := u.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "TunnelControl.prev.exe")) != "older 1.4.2" {
		t.Fatal("earlier rollback copy not kept aside")
	}
	if err := u.Revert("1.5.1"); err != nil {
		t.Fatal(err)
	}
	u.Failed(errors.New("would not start"))
	if read(t, filepath.Join(dir, "TunnelControl.exe")) != "running 1.5.0" || read(t, filepath.Join(dir, "TunnelControl.old.exe")) != "older 1.4.2" {
		t.Fatal("revert did not restore both copies")
	}
	for _, n := range []string{"TunnelControl.prev.exe", "TunnelControl.failed.exe", "TunnelControl.new.exe"} {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", n)
		}
	}
	st, _ := u.Check(context.Background())
	if st.Available || !st.Skipped {
		t.Fatalf("failed version offered again: %+v", st)
	}
}

// The new exe vanished (say, quarantined): revert must still leave an exe at the launch path.
func TestRevertWhenNewExeVanished(t *testing.T) {
	u, _, dir := setup(t, "1.5.0", []byte("new 1.5.1"), "")
	u.Check(context.Background())
	u.Prepare(context.Background())
	os.Remove(filepath.Join(dir, "TunnelControl.exe"))
	if err := u.Revert(""); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "TunnelControl.exe")) != "running 1.5.0" {
		t.Fatal("launch path empty after revert")
	}
}

func TestRollBackSkipsVersionLeft(t *testing.T) {
	u, _, dir := setup(t, "1.5.1", nil, "")
	u.SkipFile = filepath.Join(dir, "skip")
	os.WriteFile(filepath.Join(dir, "TunnelControl.old.exe"), []byte("older 1.5.0"), 0o755)
	if !u.Status().CanRollBack {
		t.Fatal("rollback copy not seen")
	}
	if err := u.RollBack(); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "TunnelControl.exe")) != "older 1.5.0" || read(t, filepath.Join(dir, "TunnelControl.old.exe")) != "running 1.5.1" {
		t.Fatal("rollback did not swap")
	}
	// The rolled-back-to 1.5.0 app must not offer 1.5.1 again.
	v := &Updater{Current: "1.5.0", ExePath: u.ExePath, Host: u.Host, Run: u.Run, SkipFile: u.SkipFile}
	if st, _ := v.Check(context.Background()); st.Available || !st.Skipped {
		t.Fatalf("rolled-back version re-offered: %+v", st)
	}
}

func TestExchangeWhenExeMissing(t *testing.T) {
	dir := t.TempDir()
	exe, old := filepath.Join(dir, "a.exe"), filepath.Join(dir, "a.old.exe")
	os.WriteFile(old, []byte("old"), 0o755)
	if err := Exchange(exe, old); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "old" {
		t.Fatal("old not moved back")
	}
}

func TestNoExePathDisablesInstall(t *testing.T) {
	u, _, _ := setup(t, "1.5.0", []byte("x"), "")
	u.Check(context.Background())
	u.ExePath = ""
	if _, err := u.Prepare(context.Background()); err == nil {
		t.Fatal("install must be off without an exe path")
	}
	u.CleanStale() // must not touch the working folder
}

// A second check waits for one in flight instead of failing.
func TestConcurrentCheckWaits(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", []byte("x"), "")
	gate := make(chan struct{})
	inner := fd.run
	u.Run = func(ctx context.Context, out io.Writer, args ...string) error {
		<-gate
		return inner(ctx, out, args...)
	}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := u.Check(context.Background()); errs <- err }()
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func TestHashMismatchRefused(t *testing.T) {
	u, _, dir := setup(t, "1.5.0", []byte("tampered"), strings.Repeat("0", 64))
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, err := u.Prepare(context.Background())
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("want hash refusal, got %v", err)
	}
	if read(t, filepath.Join(dir, "TunnelControl.exe")) != "running 1.5.0" {
		t.Fatal("running exe must be untouched")
	}
	for _, name := range []string{"TunnelControl.new.exe", "TunnelControl.old.exe"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s should not exist", name)
		}
	}
	if st := u.Status(); st.Installing || !strings.Contains(st.Error, "does not match") {
		t.Fatalf("status %+v", st)
	}
}

func TestNotNewerIsNotOffered(t *testing.T) {
	u, _, _ := setup(t, "1.5.1", []byte("x"), "")
	st, err := u.Check(context.Background())
	if err != nil || st.Available {
		t.Fatalf("same version offered: %+v %v", st, err)
	}
	if _, err := u.Prepare(context.Background()); err == nil {
		t.Fatal("Prepare must refuse when nothing newer")
	}
}

func TestCheckFailureRecorded(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", []byte("x"), "")
	fd.fail = errors.New("exit status 255: ssh: connect to host my-server port 22: timed out")
	if _, err := u.Check(context.Background()); err == nil {
		t.Fatal("want error")
	}
	st := u.Status()
	if st.Available || st.Checking || !strings.Contains(st.Error, "timed out") {
		t.Fatalf("status %+v", st)
	}
}

func TestSwapReplacesOldRollbackCopy(t *testing.T) {
	dir := t.TempDir()
	exe, nw, old, prev := filepath.Join(dir, "a.exe"), filepath.Join(dir, "a.new.exe"), filepath.Join(dir, "a.old.exe"), filepath.Join(dir, "a.prev.exe")
	os.WriteFile(exe, []byte("cur"), 0o755)
	os.WriteFile(nw, []byte("next"), 0o755)
	os.WriteFile(old, []byte("ancient"), 0o755)
	if err := Swap(exe, nw, old, prev); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "next" || read(t, old) != "cur" || read(t, prev) != "ancient" {
		t.Fatal("wrong swap")
	}
	if err := Swap(exe, nw, old, prev); err == nil {
		t.Fatal("swap without a new exe must fail")
	}
	if read(t, exe) != "next" {
		t.Fatal("failed swap must leave the exe alone")
	}
}

func TestExchangeWithoutOld(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "a.exe")
	os.WriteFile(exe, []byte("cur"), 0o755)
	if err := Exchange(exe, filepath.Join(dir, "a.old.exe")); err == nil {
		t.Fatal("want error with no previous version")
	}
	if read(t, exe) != "cur" {
		t.Fatal("exe changed")
	}
}

func TestCleanStale(t *testing.T) {
	u, _, dir := setup(t, "1.5.0", nil, "")
	os.WriteFile(filepath.Join(dir, "TunnelControl.new.exe"), []byte("half"), 0o755)
	u.CleanStale()
	if _, err := os.Stat(filepath.Join(dir, "TunnelControl.new.exe")); !os.IsNotExist(err) {
		t.Fatal("stale download not removed")
	}
}

func TestWaitForExit(t *testing.T) {
	cmd := exec.Command("sleep", "0.3")
	if err := cmd.Start(); err != nil {
		t.Skip("no sleep command")
	}
	go cmd.Wait() // reap, so the pid really disappears
	start := time.Now()
	if !WaitForExit(cmd.Process.Pid, 5*time.Second) {
		t.Fatal("did not see the process exit")
	}
	if time.Since(start) < 200*time.Millisecond {
		t.Fatal("returned before the process exited")
	}
	long := exec.Command("sleep", "5")
	long.Start()
	defer long.Process.Kill()
	if WaitForExit(long.Process.Pid, 200*time.Millisecond) {
		t.Fatal("should time out while the process runs")
	}
	if !WaitForExit(0, time.Second) {
		t.Fatal("pid 0 means nothing to wait for")
	}
}
