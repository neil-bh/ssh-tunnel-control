package monitor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostCannotBeAnSSHOption(t *testing.T) {
	for _, bad := range []string{"-oProxyCommand=calc", "--help", ".hidden", "bad host", "a;b"} {
		if hostRe.MatchString(bad) {
			t.Errorf("host %q accepted", bad)
		}
	}
	for _, good := range []string{"my-server", "user@host", "192.0.2.5", "_svc"} {
		if !hostRe.MatchString(good) {
			t.Errorf("host %q refused", good)
		}
	}
}

func TestLoadTunnelsRefusesAnInvalidTunnel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tunnels.json")
	os.WriteFile(path, []byte(`[{"name":"x","host":"-oProxyCommand=calc","forwards":[{"name":"f","port":34873,"remotePort":34873}]}]`), 0o644)
	if _, err := loadTunnels(path); err == nil {
		t.Fatal("a tunnel whose host is an ssh option was loaded")
	}
}
