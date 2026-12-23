package monitor

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"
)

// probeJob is one forward to check on this poll.
type probeJob struct {
	t      *tunnelRT
	f      *fwdRT
	port   int
	expect string
}

type probeResult struct {
	fwd     bool
	studio  int
	info    RojoInfo
	latency time.Duration
}

// pollOnce checks every running forward. Network work happens outside the lock.
func (m *Monitor) pollOnce() {
	m.mu.Lock()
	var jobs []probeJob
	for _, t := range m.tunnels {
		for _, f := range t.fwds {
			if f != nil && f.px != nil {
				jobs = append(jobs, probeJob{t: t, f: f, port: f.cfg.Port, expect: f.cfg.Expect})
			}
		}
	}
	m.mu.Unlock()

	results := make([]probeResult, len(jobs))
	for i, j := range jobs {
		studio := studioCount(j.port) // before our own probes add connections to the port
		res := probeResult{studio: studio, info: RojoInfo{Err: "forward closed"}}
		res.fwd = dialForward(j.port)
		if res.fwd && j.expect != "" {
			start := time.Now()
			res.info = fetchRojo(j.port)
			res.latency = time.Since(start)
		}
		results[i] = res
	}

	m.mu.Lock()
	for i, j := range jobs {
		if j.t.hasFwd(j.f) {
			m.applyResultLocked(j.f, results[i])
		}
	}
	m.polling = false
	m.mu.Unlock()
	m.writeStatus()
}

func (m *Monitor) applyResultLocked(f *fwdRT, res probeResult) {
	r := &f.row
	name := f.cfg.Name
	expect := f.cfg.Expect
	r.forward = res.fwd
	r.studio = res.studio
	r.checked = time.Now()
	r.rojo = res.info.Ok
	r.errText = res.info.Err
	r.latency = 0
	if expect == "" {
		// Plain TCP forward: nothing to check beyond the port answering.
		r.expectOK = unknown
		r.rojo = false
		r.errText = ""
		if !res.fwd {
			r.errText = "forward closed"
		}
	} else if res.info.Ok {
		r.latency = res.latency
		prevUp := r.uptimeSec
		hadUp := r.uptimeText != ""
		r.project = res.info.Project
		r.version = res.info.Version
		r.uptimeText = res.info.UptimeText
		r.uptimeSec = res.info.UptimeSec
		if hadUp && res.info.UptimeSec < prevUp {
			m.addEventLocked("warn", name+": server restarted (uptime reset)")
		}
		if res.info.Project == expect {
			r.expectOK = yes
		} else {
			r.expectOK = no
		}
	} else {
		r.expectOK = unknown
	}

	if expect != "" {
		if r.prevRojo != boolInt(r.rojo) {
			if r.rojo {
				m.addEventLocked("good", fmt.Sprintf("%s: Rojo reachable (%s, %s)", name, r.project, r.version))
			} else if r.prevRojo != unknown {
				m.addEventLocked("warn", fmt.Sprintf("%s: Rojo unreachable (%s)", name, r.errText))
			}
		}
		r.prevRojo = boolInt(r.rojo)
		if r.rojo && r.expectOK == no && r.prevExpect != no {
			m.addEventLocked("alert", fmt.Sprintf("%s: WRONG PROJECT '%s' (expected '%s'). Do not sync here.", name, r.project, expect))
		}
		if r.rojo && r.expectOK == yes && r.prevExpect == no {
			m.addEventLocked("good", name+": project name correct again")
		}
		r.prevExpect = r.expectOK
	}

	switch {
	case res.studio >= 1:
		r.zeroStreak = 0
		if !r.studioLikely {
			r.studioLikely = true
			m.addEventLocked("good", name+": Studio client connected")
		}
	case res.studio == 0:
		r.zeroStreak++
		if r.studioLikely && r.zeroStreak >= 2 {
			r.studioLikely = false
			m.addEventLocked("info", name+": Studio client gone")
		}
	}

	mark := byte('.')
	if r.forward && (r.rojo || expect == "") {
		mark = '#'
	}
	r.history = append(r.history, mark)
	if len(r.history) > historyLen {
		r.history = r.history[len(r.history)-historyLen:]
	}
}

func boolInt(b bool) int {
	if b {
		return yes
	}
	return no
}

// TestResult is the outcome of a "Test connection" run.
type TestResult struct {
	At       string    `json:"at"`
	SSHOk    bool      `json:"sshOk"`
	SSHMs    int64     `json:"sshMs"`
	SSHErr   string    `json:"sshErr"`
	Forwards []FwdTest `json:"forwards"`
}

// FwdTest is the outcome for one forward.
type FwdTest struct {
	Name   string `json:"name"`
	Port   int    `json:"port"`
	Status string `json:"status"` // rojo-ok | wrong-project | rojo-down | open | closed | no-answer | stopped
	Ms     int64  `json:"ms"`
	Detail string `json:"detail"`
}

// TestTunnel checks that ssh can connect to the host, then checks each forward of the tunnel.
// It is slow (seconds), so the page calls it on demand only.
func (m *Monitor) TestTunnel(id string) (TestResult, error) {
	m.mu.Lock()
	t := m.findLocked(id)
	if t == nil {
		m.mu.Unlock()
		return TestResult{}, fmt.Errorf("no such tunnel")
	}
	host := t.cfg.Host
	running := t.cmd != nil && t.state == "up"
	forwards := make([]Forward, len(t.cfg.Forwards))
	copy(forwards, t.cfg.Forwards)
	sshExe := m.opt.SSHExe
	m.mu.Unlock()

	res := TestResult{At: time.Now().Format("15:04:05")}

	// ClearAllForwardings keeps config LocalForward lines from binding ports during the test.
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	start := time.Now()
	out, err := exec.CommandContext(ctx, sshExe, "-o", "BatchMode=yes", "-o", "ConnectTimeout=8",
		"-o", "ClearAllForwardings=yes", host, "true").CombinedOutput()
	res.SSHMs = time.Since(start).Milliseconds()
	if err != nil {
		res.SSHErr = lastLine(string(out))
		if res.SSHErr == "" {
			res.SSHErr = err.Error()
		}
	} else {
		res.SSHOk = true
	}

	for _, f := range forwards {
		ft := FwdTest{Name: f.Name, Port: f.Port}
		switch {
		case !running:
			ft.Status = "stopped"
			ft.Detail = "start the tunnel to test its forwards"
		case f.Disabled:
			ft.Status = "disabled"
			ft.Detail = "turned off in the tunnel's settings"
		default:
			testForward(f, &ft)
		}
		res.Forwards = append(res.Forwards, ft)
	}

	m.mu.Lock()
	t.lastTest = &res
	level, summary := summariseTest(res)
	m.addEventLocked(level, t.cfg.Name+": "+summary)
	m.mu.Unlock()
	return res, nil
}

// testForward dials a running forward. A Rojo forward gets an HTTP check; a plain forward is
// judged by whether the far side closes the connection straight away (refused) or keeps it open.
func testForward(f Forward, ft *FwdTest) {
	if f.Expect != "" {
		start := time.Now()
		info := fetchRojo(f.Port)
		ft.Ms = time.Since(start).Milliseconds()
		switch {
		case !info.Ok:
			ft.Status = "rojo-down"
			ft.Detail = info.Err
		case info.Project != f.Expect:
			ft.Status = "wrong-project"
			ft.Detail = fmt.Sprintf("answered as %q, expected %q", info.Project, f.Expect)
		default:
			ft.Status = "rojo-ok"
			ft.Detail = fmt.Sprintf("%s %s, uptime %s", info.Project, info.Version, info.UptimeText)
		}
		return
	}
	start := time.Now()
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", f.Port), 2*time.Second)
	if err != nil {
		ft.Status = "no-answer"
		ft.Detail = "nothing accepted on the local port"
		return
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	buf := make([]byte, 1)
	_, rerr := c.Read(buf)
	ft.Ms = time.Since(start).Milliseconds()
	if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
		ft.Status = "open"
		ft.Detail = "accepted and held open"
		return
	}
	ft.Status = "closed"
	ft.Detail = "the far side closed the connection at once (port may be closed on the host)"
}

func lastLine(s string) string {
	lines := splitLines(s)
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// summariseTest turns a test result into one event line.
func summariseTest(res TestResult) (string, string) {
	level := "good"
	parts := []string{}
	if res.SSHOk {
		parts = append(parts, fmt.Sprintf("SSH ok in %.2fs", float64(res.SSHMs)/1000))
	} else {
		level = "alert"
		parts = append(parts, "SSH failed: "+res.SSHErr)
	}
	for _, f := range res.Forwards {
		switch f.Status {
		case "rojo-ok", "open":
		case "stopped":
			level = "info"
		default:
			if level == "good" {
				level = "warn"
			}
		}
		parts = append(parts, fmt.Sprintf("%s %s", f.Name, f.Status))
	}
	return level, "test: " + strings.Join(parts, "; ")
}
