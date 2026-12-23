// Package monitor runs the SSH tunnels and checks each forward (Rojo servers get an HTTP check).
package monitor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	unknown    = -1
	no         = 0
	yes        = 1
	historyLen = 24
	eventMax   = 40
)

type Event struct {
	Stamp string `json:"time"`
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

// row is the Rojo health of one forward.
type row struct {
	forward, rojo    bool
	project, version string
	uptimeText       string
	uptimeSec        int64
	errText          string
	expectOK         int
	studio           int
	studioLikely     bool
	zeroStreak       int
	history          []byte
	checked          time.Time
	prevRojo         int
	prevExpect       int
	latency          time.Duration // round trip of the last Rojo check; 0 = not measured
}

func newRow() row {
	return row{expectOK: unknown, prevRojo: unknown, prevExpect: unknown, studio: unknown}
}

// fwdRT is the runtime state of one forward while its tunnel is started.
type fwdRT struct {
	cfg      Forward
	px       *proxy
	internal int
	row      row
	rateIn   int64 // bytes per second, last second
	rateOut  int64
	prevIn   int64
	prevOut  int64
}

type exitInfo struct {
	code int
}

// tunnelRT is one saved tunnel plus its runtime state.
type tunnelRT struct {
	cfg        TunnelConfig
	wanted     bool
	state      string // stopped | stopping | starting | up | down
	cmd        *exec.Cmd
	done       chan exitInfo
	startedAt  time.Time
	nextRetry  time.Time
	failures   int
	starts     int
	expectExit bool
	lastExit   string
	lastErr    string
	stderrPath string
	fwds       []*fwdRT
	lastTest   *TestResult
}

func (t *tunnelRT) running() bool { return t.cmd != nil }

func (t *tunnelRT) hasFwd(f *fwdRT) bool {
	for _, x := range t.fwds {
		if x == f {
			return true
		}
	}
	return false
}

type Monitor struct {
	opt          Options
	logger       *Logger
	cancel       context.CancelFunc
	started      time.Time
	tunnelsPath  string
	settingsPath string

	mu       sync.Mutex
	settings Settings
	tunnels  []*tunnelRT
	paused   bool
	polling  bool
	nextPoll time.Time
	events   []Event
}

func NewMonitor(opt Options, cancel context.CancelFunc) *Monitor {
	m := &Monitor{
		opt:          opt,
		logger:       NewLogger(filepath.Join(opt.StateDir, "tunnel-go.log")),
		cancel:       cancel,
		started:      time.Now(),
		tunnelsPath:  filepath.Join(opt.StateDir, "tunnels.json"),
		settingsPath: filepath.Join(opt.StateDir, "settings.json"),
		nextPoll:     time.Now(),
		settings:     defaultSettings(),
	}
	if s, err := loadSettings(m.settingsPath); err != nil {
		m.addEventLocked("alert", "settings not loaded, using defaults: "+err.Error())
	} else {
		m.settings = s
	}
	list, err := loadTunnels(m.tunnelsPath)
	if err != nil {
		// Keep the damaged file for inspection and start from the seed list.
		_ = os.Rename(m.tunnelsPath, m.tunnelsPath+".broken")
		m.addEventLocked("alert", "tunnels file was damaged and was kept as tunnels.json.broken: "+err.Error())
		list = seedTunnels()
		_ = saveTunnels(m.tunnelsPath, list)
	}
	for _, c := range list {
		m.tunnels = append(m.tunnels, m.newTunnelLocked(c))
	}
	return m
}

func (m *Monitor) newTunnelLocked(c TunnelConfig) *tunnelRT {
	return &tunnelRT{
		cfg:        c,
		state:      "stopped",
		nextRetry:  time.Now(),
		stderrPath: filepath.Join(m.opt.StateDir, "ssh-"+c.ID+".log"),
	}
}

// Note adds a line to the recent events and the log file (used by the updater).
func (m *Monitor) Note(level, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addEventLocked(level, msg)
}

func (m *Monitor) addEventLocked(level, msg string) {
	now := time.Now()
	m.events = append(m.events, Event{Stamp: now.Format("15:04:05"), Level: level, Msg: msg})
	if len(m.events) > eventMax {
		m.events = m.events[len(m.events)-eventMax:]
	}
	m.logger.Log(level, msg)
}

// Start begins the supervisor loop and starts every tunnel marked auto-start.
func (m *Monitor) Start(ctx context.Context) {
	m.mu.Lock()
	m.addEventLocked("info", fmt.Sprintf("monitor started (pid %d, %s)", os.Getpid(), m.opt.Version))
	for _, t := range m.tunnels {
		if t.cfg.AutoStart {
			t.wanted = true
			m.addEventLocked("info", t.cfg.Name+": starting automatically")
		}
	}
	m.mu.Unlock()
	go m.loop(ctx)
}

func (m *Monitor) loop(ctx context.Context) {
	m.maybePoll()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.tick()
			m.maybePoll()
		}
	}
}

// tick advances every tunnel: detect exits, mark tunnels up, restart when due, update rates.
func (m *Monitor) tick() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for _, t := range m.tunnels {
		if t.cmd != nil {
			select {
			case ex := <-t.done:
				m.onExitLocked(t, ex)
			default:
				if t.state == "starting" && now.Sub(t.startedAt) >= 3*time.Second {
					t.state = "up"
					m.addEventLocked("good", t.cfg.Name+": tunnel up")
				}
			}
		}
		if t.wanted && t.cmd == nil && !now.Before(t.nextRetry) {
			m.startLocked(t)
		}
		rateLocked(t)
	}
}

func rateLocked(t *tunnelRT) {
	for _, f := range t.fwds {
		if f == nil {
			continue
		}
		if f.px == nil {
			f.rateIn, f.rateOut, f.prevIn, f.prevOut = 0, 0, 0, 0
			continue
		}
		in, out := f.px.in.Load(), f.px.out.Load()
		f.rateIn, f.rateOut = in-f.prevIn, out-f.prevOut
		f.prevIn, f.prevOut = in, out
	}
}

// startLocked brings up one tunnel: binds its public ports, then starts ssh with one -L per forward.
func (m *Monitor) startLocked(t *tunnelRT) {
	t.starts++
	t.fwds = make([]*fwdRT, len(t.cfg.Forwards))

	if conflict := m.configConflictLocked(t); conflict != "" {
		m.failStartLocked(t, conflict)
		return
	}
	enabled := 0
	for i, f := range t.cfg.Forwards {
		if f.Disabled {
			continue
		}
		enabled++
		internal, err := freePort()
		if err != nil {
			m.closeProxiesLocked(t)
			m.failStartLocked(t, "no free local port for ssh: "+err.Error())
			return
		}
		px, err := listenProxy(f.Port, internal)
		if err != nil {
			m.closeProxiesLocked(t)
			m.failStartLocked(t, fmt.Sprintf("port %d (%s) is already in use on this PC; another ssh or the old watchdog may hold it", f.Port, f.Name))
			return
		}
		t.fwds[i] = &fwdRT{cfg: f, px: px, internal: internal, row: newRow()}
	}

	if enabled == 0 {
		m.failStartLocked(t, "every forward is disabled; enable at least one in Edit")
		return
	}
	args := []string{"-N", "-T", "-o", "BatchMode=yes", "-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3"}
	for _, f := range t.fwds {
		if f == nil {
			continue
		}
		args = append(args, "-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", f.internal, f.cfg.RemotePort))
	}
	args = append(args, t.cfg.Host)

	errf, err := os.Create(t.stderrPath)
	if err != nil {
		m.closeProxiesLocked(t)
		m.failStartLocked(t, "cannot open ssh stderr log: "+err.Error())
		return
	}
	cmd := exec.Command(m.opt.SSHExe, args...)
	hideWindow(cmd)
	cmd.Stderr = errf
	if err := cmd.Start(); err != nil {
		errf.Close()
		m.closeProxiesLocked(t)
		m.failStartLocked(t, "could not start ssh: "+err.Error())
		return
	}
	done := make(chan exitInfo, 1)
	go func() {
		_ = cmd.Wait()
		errf.Close()
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		done <- exitInfo{code: code}
	}()
	t.cmd = cmd
	t.done = done
	t.startedAt = time.Now()
	t.state = "starting"
	m.addEventLocked("info", fmt.Sprintf("%s: connecting to %s (%d forward(s), attempt %d)", t.cfg.Name, t.cfg.Host, enabled, t.starts))
}

func (m *Monitor) failStartLocked(t *tunnelRT, msg string) {
	t.failures++
	t.lastErr = msg
	t.state = "down"
	m.addEventLocked("alert", t.cfg.Name+": "+msg)
	setBackoffLocked(t)
}

// configConflictLocked reports a LocalForward in the ssh config that would take one of our ports.
// ssh applies config forwards to every connection, so they would make ExitOnForwardFailure kill us.
func (m *Monitor) configConflictLocked(t *tunnelRT) string {
	ports := configLocalForwards(m.opt.SSHExe, t.cfg.Host)
	for _, f := range t.cfg.Forwards {
		if f.Disabled {
			continue
		}
		for _, p := range ports {
			if p == f.Port {
				return fmt.Sprintf("~/.ssh/config already has LocalForward %d for %s. Remove that line (the app now owns this forward), then start again", p, t.cfg.Host)
			}
		}
	}
	return ""
}

func (m *Monitor) onExitLocked(t *tunnelRT, ex exitInfo) {
	upFor := time.Since(t.startedAt)
	t.lastExit = fmt.Sprint(ex.code)
	t.cmd = nil
	t.done = nil
	m.closeProxiesLocked(t)
	tail := readTail(t.stderrPath, 2)
	t.lastErr = tail
	expected := t.expectExit
	t.expectExit = false
	name := t.cfg.Name
	switch {
	case expected && t.wanted:
		m.addEventLocked("info", name+": restarting")
		t.nextRetry = time.Now()
	case expected:
		m.addEventLocked("info", name+": stopped")
		t.nextRetry = time.Now()
	case upFor >= 30*time.Second:
		t.failures = 0
		m.addEventLocked("warn", fmt.Sprintf("%s: dropped after %s (exit %d), reconnecting", name, fmtSpan(upFor), ex.code))
		setBackoffLocked(t)
	default:
		t.failures++
		detail := ""
		if tail != "" {
			detail = " - " + tail
		}
		m.addEventLocked("alert", fmt.Sprintf("%s: exited after %ds (exit %d)%s", name, int(upFor.Seconds()), ex.code, detail))
		setBackoffLocked(t)
	}
	if t.wanted {
		t.state = "down"
	} else {
		t.state = "stopped"
	}
}

func setBackoffLocked(t *tunnelRT) {
	delay := 5 * time.Second
	if t.failures > 0 {
		p := t.failures
		if p > 4 {
			p = 4
		}
		secs := 5 * (1 << p)
		if secs > 60 {
			secs = 60
		}
		delay = time.Duration(secs) * time.Second
	}
	t.nextRetry = time.Now().Add(delay)
}

func (m *Monitor) closeProxiesLocked(t *tunnelRT) {
	for _, f := range t.fwds {
		if f == nil || f.px == nil {
			continue
		}
		f.px.close()
		f.px = nil
		f.row.forward = false
	}
}

// killLocked ends the ssh child of a tunnel. The exit is handled by tick().
func killLocked(t *tunnelRT, expected bool) {
	if t.cmd == nil {
		return
	}
	t.expectExit = expected
	_ = t.cmd.Process.Kill()
}

// StartTunnel asks a tunnel to run; the supervisor connects it and keeps it connected.
func (m *Monitor) StartTunnel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.findLocked(id)
	if t == nil {
		return errors.New("no such tunnel")
	}
	if t.wanted {
		return nil
	}
	t.wanted = true
	t.failures = 0
	t.nextRetry = time.Now()
	m.addEventLocked("info", t.cfg.Name+": start requested")
	return nil
}

// StopTunnel ends a tunnel and stops it reconnecting. Monitoring of the other tunnels continues.
func (m *Monitor) StopTunnel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.findLocked(id)
	if t == nil {
		return errors.New("no such tunnel")
	}
	t.wanted = false
	if t.cmd != nil {
		t.state = "stopping"
		killLocked(t, true)
	} else {
		m.closeProxiesLocked(t)
		t.state = "stopped"
	}
	m.addEventLocked("warn", t.cfg.Name+": stop requested")
	return nil
}

func (m *Monitor) findLocked(id string) *tunnelRT {
	for _, t := range m.tunnels {
		if t.cfg.ID == id {
			return t
		}
	}
	return nil
}

// SaveTunnel adds or replaces a tunnel and writes tunnels.json. A running tunnel is restarted
// so the new forwards take effect.
func (m *Monitor) SaveTunnel(c TunnelConfig) (TunnelConfig, error) {
	if err := c.Validate(); err != nil {
		return c, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if c.ID == "" {
		c.ID = newID()
	}
	for _, other := range m.tunnels {
		if other.cfg.ID == c.ID {
			continue
		}
		for _, f := range c.Forwards {
			if f.Disabled {
				continue
			}
			for _, of := range other.cfg.Forwards {
				if of.Disabled {
					continue
				}
				if f.Port == of.Port {
					return c, fmt.Errorf("local port %d is already used by %s", f.Port, other.cfg.Name)
				}
			}
		}
	}
	t := m.findLocked(c.ID)
	if t == nil {
		t = m.newTunnelLocked(c)
		m.tunnels = append(m.tunnels, t)
		m.addEventLocked("info", c.Name+": tunnel added")
	} else {
		t.cfg = c
		m.addEventLocked("info", c.Name+": tunnel changed")
		if t.cmd != nil {
			killLocked(t, true)
		}
	}
	if err := saveTunnels(m.tunnelsPath, m.configsLocked()); err != nil {
		m.addEventLocked("alert", "could not save tunnels: "+err.Error())
		return c, err
	}
	return c, nil
}

// DeleteTunnel removes a stopped tunnel.
func (m *Monitor) DeleteTunnel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.tunnels {
		if t.cfg.ID != id {
			continue
		}
		if t.cmd != nil || t.wanted {
			return errors.New("stop the tunnel before deleting it")
		}
		m.tunnels = append(m.tunnels[:i], m.tunnels[i+1:]...)
		m.addEventLocked("warn", t.cfg.Name+": tunnel deleted")
		return saveTunnels(m.tunnelsPath, m.configsLocked())
	}
	return errors.New("no such tunnel")
}

func (m *Monitor) configsLocked() []TunnelConfig {
	list := make([]TunnelConfig, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		list = append(list, t.cfg)
	}
	return list
}

// GetSettings returns the current preferences.
func (m *Monitor) GetSettings() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings
}

// SaveSettings validates and stores the preferences.
func (m *Monitor) SaveSettings(s Settings) (Settings, error) {
	s, err := normaliseSettings(s)
	if err != nil {
		return s, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	m.nextPoll = time.Now()
	m.addEventLocked("info", "settings saved")
	if err := saveSettings(m.settingsPath, s); err != nil {
		m.addEventLocked("alert", "could not save settings: "+err.Error())
		return s, err
	}
	return s, nil
}

func (m *Monitor) maybePoll() {
	m.mu.Lock()
	due := !m.paused && !m.polling && !time.Now().Before(m.nextPoll)
	if due {
		m.polling = true
		m.nextPoll = time.Now().Add(time.Duration(m.settings.PollSeconds) * time.Second)
	}
	m.mu.Unlock()
	if due {
		go m.pollOnce()
	}
}

// Command applies a short command from the tray or the page. Unknown commands are errors.
func (m *Monitor) Command(cmd string) (string, error) {
	switch cmd {
	case "start-all":
		for _, id := range m.tunnelIDs() {
			_ = m.StartTunnel(id)
		}
		return "starting all tunnels", nil
	case "stop-all":
		for _, id := range m.tunnelIDs() {
			_ = m.StopTunnel(id)
		}
		return "stopping all tunnels", nil
	case "pause":
		m.mu.Lock()
		m.paused = true
		m.addEventLocked("info", "checks paused")
		m.mu.Unlock()
		return "paused", nil
	case "resume":
		m.mu.Lock()
		m.paused = false
		m.nextPoll = time.Now()
		m.addEventLocked("info", "checks resumed")
		m.mu.Unlock()
		return "resumed", nil
	case "clear":
		m.mu.Lock()
		m.events = nil
		m.mu.Unlock()
		return "events cleared", nil
	case "stop":
		m.mu.Lock()
		m.addEventLocked("warn", "stop requested")
		m.mu.Unlock()
		m.cancel()
		return "stopping", nil
	}
	return "", fmt.Errorf("unknown command %q", cmd)
}

func (m *Monitor) tunnelIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		ids = append(ids, t.cfg.ID)
	}
	return ids
}

// Shutdown stops every ssh child and waits briefly for them to go.
func (m *Monitor) Shutdown() {
	m.mu.Lock()
	for _, t := range m.tunnels {
		t.wanted = false
		killLocked(t, true)
	}
	m.mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		gone := true
		for _, t := range m.tunnels {
			if t.cmd != nil {
				gone = false
			}
		}
		m.mu.Unlock()
		if gone {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	m.mu.Lock()
	for _, t := range m.tunnels {
		m.closeProxiesLocked(t)
		t.state = "stopped"
	}
	m.addEventLocked("info", "monitor stopped")
	m.mu.Unlock()
	m.writeStatus()
}

// LogTail returns the last n lines of the log file, oldest first.
func (m *Monitor) LogTail(n int) []string {
	return tailLines(m.logger.path, n)
}

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "t" + hex.EncodeToString(b)
}

func readTail(path string, n int) string {
	lines := tailLines(path, n)
	return strings.Join(lines, " | ")
}

func fmtSpan(d time.Duration) string {
	if d.Hours() >= 1 {
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	if d.Minutes() >= 1 {
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

// SetAutoStart changes whether a tunnel starts when the app opens, and saves the change.
func (m *Monitor) SetAutoStart(id string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.findLocked(id)
	if t == nil {
		return errors.New("no such tunnel")
	}
	if t.cfg.AutoStart == on {
		return nil
	}
	t.cfg.AutoStart = on
	m.addEventLocked("info", fmt.Sprintf("%s: auto-start %s", t.cfg.Name, map[bool]string{true: "on", false: "off"}[on]))
	return saveTunnels(m.tunnelsPath, m.configsLocked())
}

// LogPath is the event log file, for opening from the tray.
func (m *Monitor) LogPath() string {
	return m.logger.path
}
