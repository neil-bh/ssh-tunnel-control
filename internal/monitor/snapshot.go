package monitor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// ForwardView is one forward as the page shows it.
type ForwardView struct {
	Name         string `json:"name"`
	Port         int    `json:"port"`
	RemotePort   int    `json:"remotePort"`
	Expect       string `json:"expect"`
	Disabled     bool   `json:"disabled"`
	Listening    bool   `json:"listening"`
	Rojo         bool   `json:"rojo"`
	Project      string `json:"project"`
	Version      string `json:"version"`
	UptimeText   string `json:"uptimeText"`
	UptimeSec    int64  `json:"uptimeSec"`
	ExpectOK     *bool  `json:"expectOk"`
	LatencyMs    int64  `json:"latencyMs"` // -1 = not measured
	Studio       int    `json:"studioConnections"`
	StudioLikely bool   `json:"studioLikely"`
	Connections  int32  `json:"connections"`
	BytesIn      int64  `json:"bytesIn"`
	BytesOut     int64  `json:"bytesOut"`
	RateIn       int64  `json:"rateIn"`
	RateOut      int64  `json:"rateOut"`
	Error        string `json:"error"`
	History      string `json:"history"`
	Checked      string `json:"checked"`
}

// TunnelView is one saved tunnel with its runtime state.
type TunnelView struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Group       string        `json:"group"`
	Host        string        `json:"host"`
	AutoStart   bool          `json:"autoStart"`
	State       string        `json:"state"`
	Wanted      bool          `json:"wanted"`
	SSHPid      int           `json:"sshPid"`
	UpSec       int64         `json:"upSec"`
	Failures    int           `json:"failures"`
	Starts      int           `json:"starts"`
	LastExit    string        `json:"lastExit"`
	LastError   string        `json:"lastError"`
	NextRetryIn int64         `json:"nextRetryIn"`
	Forwards    []ForwardView `json:"forwards"`
	LastTest    *TestResult   `json:"lastTest"`
}

type Snapshot struct {
	GeneratedAt string       `json:"generatedAt"`
	StartedAt   string       `json:"startedAt"`
	PID         int          `json:"pid"`
	Version     string       `json:"version"`
	Paused      bool         `json:"paused"`
	NextPollIn  int64        `json:"nextPollIn"`
	Settings    Settings     `json:"settings"`
	LogFile     string       `json:"logFile"`
	Tunnels     []TunnelView `json:"tunnels"`
	Events      []Event      `json:"events"`
}

func boolPtr(v int) *bool {
	if v == unknown {
		return nil
	}
	b := v == yes
	return &b
}

// Snapshot is the whole state the page renders. It is also written to status.json.
func (m *Monitor) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()

	tunnels := make([]TunnelView, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		tv := TunnelView{
			ID: t.cfg.ID, Name: t.cfg.Name, Group: t.cfg.Group, Host: t.cfg.Host,
			AutoStart: t.cfg.AutoStart, State: t.state, Wanted: t.wanted,
			Failures: t.failures, Starts: t.starts, LastExit: t.lastExit, LastError: t.lastErr,
			LastTest: t.lastTest, Forwards: []ForwardView{},
		}
		if t.cmd != nil && t.cmd.Process != nil {
			tv.SSHPid = t.cmd.Process.Pid
			tv.UpSec = int64(now.Sub(t.startedAt).Seconds())
		}
		if !t.nextRetry.Before(now) && t.wanted && t.cmd == nil {
			tv.NextRetryIn = int64(t.nextRetry.Sub(now).Seconds())
		}
		for i, f := range t.cfg.Forwards {
			fv := ForwardView{
				Name: f.Name, Port: f.Port, RemotePort: f.RemotePort, Expect: f.Expect,
				Disabled: f.Disabled, LatencyMs: -1, ExpectOK: nil,
			}
			if i < len(t.fwds) && t.fwds[i] != nil {
				fr := t.fwds[i]
				r := fr.row
				fv.Listening = fr.px != nil
				fv.Rojo = r.rojo
				fv.Project = r.project
				fv.Version = r.version
				fv.UptimeText = r.uptimeText
				fv.UptimeSec = r.uptimeSec
				fv.ExpectOK = boolPtr(r.expectOK)
				if r.latency > 0 {
					fv.LatencyMs = r.latency.Milliseconds()
				}
				fv.Studio = r.studio
				fv.StudioLikely = r.studioLikely
				fv.Error = r.errText
				fv.History = string(r.history)
				if !r.checked.IsZero() {
					fv.Checked = r.checked.Format("15:04:05")
				}
				if fr.px != nil {
					fv.Connections = fr.px.conns.Load()
					fv.BytesIn = fr.px.in.Load()
					fv.BytesOut = fr.px.out.Load()
					fv.RateIn = fr.rateIn
					fv.RateOut = fr.rateOut
				}
			}
			tv.Forwards = append(tv.Forwards, fv)
		}
		tunnels = append(tunnels, tv)
	}

	events := make([]Event, 0, len(m.events))
	for i := len(m.events) - 1; i >= 0; i-- {
		events = append(events, m.events[i])
	}

	nextIn := int64(m.nextPoll.Sub(now).Seconds())
	if nextIn < 0 {
		nextIn = 0
	}
	return Snapshot{
		GeneratedAt: now.Format(time.RFC3339),
		StartedAt:   m.started.Format(time.RFC3339),
		PID:         os.Getpid(),
		Version:     m.opt.Version,
		Paused:      m.paused,
		NextPollIn:  nextIn,
		Settings:    m.settings,
		LogFile:     m.logger.path,
		Tunnels:     tunnels,
		Events:      events,
	}
}

// writeStatus keeps status.json current for other tools, as the PowerShell monitor does.
func (m *Monitor) writeStatus() {
	data, err := json.MarshalIndent(m.Snapshot(), "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(m.opt.StateDir, "status.json"), data, 0o644)
}
