package monitor

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// fakeSSH stands in for ssh.exe: `-G` prints no config, and a tunnel run listens on the
// internal port named in its -L argument and echoes whatever it receives.
const fakeSSH = `#!/bin/sh
if [ "$1" = "-G" ]; then exit 0; fi
if [ "$1" = "-V" ]; then echo fake; exit 0; fi
port=""
for a in "$@"; do
  case "$a" in
    127.0.0.1:*:127.0.0.1:*) port=$(echo "$a" | cut -d: -f2) ;;
  esac
done
[ -n "$port" ] || { echo "no -L given" >&2; exit 255; }
exec python3 -c "
import socket, threading
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(('127.0.0.1', $port))
s.listen(5)
def h(c):
    while True:
        d = c.recv(4096)
        if not d:
            break
        c.sendall(d)
    c.close()
while True:
    c, _ = s.accept()
    threading.Thread(target=h, args=(c,), daemon=True).start()
"
`

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestTunnelLifecycleWithFakeSSH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the ssh stand-in")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-ssh")
	if err := os.WriteFile(script, []byte(fakeSSH), 0o755); err != nil {
		t.Fatal(err)
	}
	opt := DefaultOptions()
	opt.StateDir = dir
	opt.SSHExe = script
	opt.Version = "test"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := NewMonitor(opt, cancel)
	m.Start(ctx)
	defer m.Shutdown()

	port := freeTestPort(t)
	cfg, err := m.SaveTunnel(TunnelConfig{Name: "fake", Group: "test", Host: "fake-host",
		Forwards: []Forward{{Name: "echo", Port: port, RemotePort: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.StartTunnel(cfg.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "tunnel up", func() bool {
		return tunnelState(m, cfg.ID) == "up"
	})

	conn, err := dialWithRetry(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("public port not answering: %v", err)
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := ioReadFull(conn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo through tunnel failed: %q %v", buf, err)
	}
	conn.Close()

	if err := m.StopTunnel(cfg.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "tunnel stopped", func() bool {
		return tunnelState(m, cfg.ID) == "stopped"
	})
	waitFor(t, "public port released", func() bool {
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err != nil {
			return true
		}
		c.Close()
		return false
	})
}

func tunnelState(m *Monitor, id string) string {
	for _, tv := range m.Snapshot().Tunnels {
		if tv.ID == id {
			return tv.State
		}
	}
	return ""
}

// A disabled forward must not bind its port, even if something else holds it.
func TestDisabledForwardIsNotBound(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the ssh stand-in")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-ssh")
	if err := os.WriteFile(script, []byte(fakeSSH), 0o755); err != nil {
		t.Fatal(err)
	}
	opt := DefaultOptions()
	opt.StateDir = dir
	opt.SSHExe = script
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := NewMonitor(opt, cancel)
	m.Start(ctx)
	defer m.Shutdown()

	// Something else holds the disabled forward's port.
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	held := blocker.Addr().(*net.TCPAddr).Port
	live := freeTestPort(t)

	cfg, err := m.SaveTunnel(TunnelConfig{Name: "mixed", Group: "test", Host: "fake-host",
		Forwards: []Forward{
			{Name: "old", Port: held, RemotePort: 1, Disabled: true},
			{Name: "live", Port: live, RemotePort: 2},
		}})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.StartTunnel(cfg.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "tunnel up", func() bool { return tunnelState(m, cfg.ID) == "up" })
	c, err := dialWithRetry(net.JoinHostPort("127.0.0.1", strconv.Itoa(live)))
	if err != nil {
		t.Fatalf("enabled forward not answering: %v", err)
	}
	c.Close()
	if tunnelState(m, cfg.ID) != "up" {
		t.Fatal("tunnel should stay up with one forward disabled")
	}
}
