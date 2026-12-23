package monitor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestMonitor(t *testing.T) *Monitor {
	t.Helper()
	opt := DefaultOptions()
	opt.StateDir = t.TempDir()
	opt.Version = "test"
	_, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return NewMonitor(opt, cancel)
}

func sampleTunnel(id string, ports ...int) TunnelConfig {
	c := TunnelConfig{ID: id, Name: "T " + id, Group: "G", Host: "my-server"}
	for i, p := range ports {
		c.Forwards = append(c.Forwards, Forward{Name: "f" + string(rune('a'+i)), Port: p, RemotePort: p})
	}
	return c
}

func TestBackoffGrowsAndCaps(t *testing.T) {
	tn := &tunnelRT{}
	expect := []time.Duration{10, 20, 40, 60, 60}
	for i, want := range expect {
		tn.failures = i + 1
		before := time.Now()
		setBackoffLocked(tn)
		got := tn.nextRetry.Sub(before).Round(time.Second)
		if got != want*time.Second {
			t.Errorf("failures=%d: delay %v, want %v", i+1, got, want*time.Second)
		}
	}
}

func TestEventLogIsBounded(t *testing.T) {
	m := newTestMonitor(t)
	for i := 0; i < eventMax+15; i++ {
		m.addEventLocked("info", "x")
	}
	if len(m.events) != eventMax {
		t.Fatalf("event count %d, want %d", len(m.events), eventMax)
	}
}

func TestUnknownCommandIsRejected(t *testing.T) {
	m := newTestMonitor(t)
	if _, err := m.Command("explode"); err == nil {
		t.Fatal("expected an error for an unknown command")
	}
}

func TestPauseAndResume(t *testing.T) {
	m := newTestMonitor(t)
	if _, err := m.Command("pause"); err != nil || !m.paused {
		t.Fatal("pause did not take effect")
	}
	if _, err := m.Command("resume"); err != nil || m.paused {
		t.Fatal("resume did not take effect")
	}
}

func TestSeedsOnFirstRun(t *testing.T) {
	old := seedTunnelsJSON
	t.Cleanup(func() { seedTunnelsJSON = old })
	seedTunnelsJSON = []byte(`[{"id":"rojo","name":"Rojo","host":"my-server","forwards":[{"port":34872,"remotePort":34872}]}]`)
	m := newTestMonitor(t)
	if len(m.tunnels) != 1 || m.tunnels[0].cfg.ID != "rojo" {
		t.Fatalf("expected the seed tunnel, got %+v", m.configsLocked())
	}
	if _, err := os.Stat(filepath.Join(m.opt.StateDir, "tunnels.json")); err != nil {
		t.Fatalf("tunnels.json not written: %v", err)
	}
}

func TestSaveTunnelRejectsPortClashes(t *testing.T) {
	m := newTestMonitor(t)
	if _, err := m.SaveTunnel(sampleTunnel("a", 9001)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveTunnel(sampleTunnel("b", 9001)); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("expected a port clash error, got %v", err)
	}
}

func TestSaveTunnelRoundTripsThroughFile(t *testing.T) {
	m := newTestMonitor(t)
	if _, err := m.SaveTunnel(sampleTunnel("x", 9100, 9101)); err != nil {
		t.Fatal(err)
	}
	list, err := loadTunnels(filepath.Join(m.opt.StateDir, "tunnels.json"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range list {
		if c.ID == "x" && len(c.Forwards) == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved tunnel not in file: %+v", list)
	}
}

func TestDeleteRequiresStopped(t *testing.T) {
	m := newTestMonitor(t)
	if _, err := m.SaveTunnel(sampleTunnel("d", 9200)); err != nil {
		t.Fatal(err)
	}
	if err := m.StartTunnel("d"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteTunnel("d"); err == nil {
		t.Fatal("deleting a wanted tunnel should be refused")
	}
	if err := m.StopTunnel("d"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteTunnel("d"); err != nil {
		t.Fatalf("delete after stop: %v", err)
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	bad := []TunnelConfig{
		{Name: "", Host: "h", Forwards: []Forward{{Port: 1, RemotePort: 1}}},
		{Name: "n", Host: "bad host;rm", Forwards: []Forward{{Port: 1, RemotePort: 1}}},
		{Name: "n", Host: "h"},
		{Name: "n", Host: "h", Forwards: []Forward{{Port: 0, RemotePort: 1}}},
		{Name: "n", Host: "h", Forwards: []Forward{{Port: 5, RemotePort: 1}, {Port: 5, RemotePort: 2}}},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("case %d should be rejected", i)
		}
	}
}

func TestSettingsValidation(t *testing.T) {
	if _, err := normaliseSettings(Settings{Theme: "neon", PollSeconds: 30}); err == nil {
		t.Error("unknown theme accepted")
	}
	if _, err := normaliseSettings(Settings{Theme: "dark", PollSeconds: 1}); err == nil {
		t.Error("poll interval below 5s accepted")
	}
	if _, err := normaliseSettings(Settings{Theme: "system", PollSeconds: 30}); err != nil {
		t.Errorf("valid settings rejected: %v", err)
	}
}

func TestWrongProjectRaisesOneAlertPerChange(t *testing.T) {
	m := newTestMonitor(t)
	f := &fwdRT{cfg: Forward{Name: "My game", Port: 34873, Expect: "MyGame"}, row: newRow()}
	info := RojoInfo{Ok: true, Project: "OtherGame", Version: "7.7.1", UptimeText: "1m 0s", UptimeSec: 60}
	res := probeResult{fwd: true, studio: 0, info: info}
	m.applyResultLocked(f, res)
	m.applyResultLocked(f, res)
	alerts := 0
	for _, e := range m.events {
		if e.Level == "alert" {
			alerts++
		}
	}
	if alerts != 1 {
		t.Fatalf("got %d wrong-project alerts, want 1", alerts)
	}
}

func TestSnapshotOrdersEventsNewestFirst(t *testing.T) {
	m := newTestMonitor(t)
	m.addEventLocked("info", "first")
	m.addEventLocked("info", "second")
	snap := m.Snapshot()
	if len(snap.Events) < 2 || snap.Events[0].Msg != "second" {
		t.Fatalf("events not newest first: %+v", snap.Events)
	}
}

func TestProxyCountsBytesBothWays(t *testing.T) {
	// upstream echoes everything back, standing in for the ssh forward.
	up, err := listenEcho(t)
	if err != nil {
		t.Fatal(err)
	}
	px, err := listenProxy(freeTestPort(t), up)
	if err != nil {
		t.Fatal(err)
	}
	defer px.close()
	addr := px.listeners[0].Addr().String()
	conn, err := dialWithRetry(addr)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("hello rojo")
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(payload))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := ioReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (px.in.Load() < int64(len(payload)) || px.out.Load() < int64(len(payload))) {
		time.Sleep(10 * time.Millisecond)
	}
	if px.in.Load() != int64(len(payload)) || px.out.Load() != int64(len(payload)) {
		t.Fatalf("counters in=%d out=%d, want %d each", px.in.Load(), px.out.Load(), len(payload))
	}
}
