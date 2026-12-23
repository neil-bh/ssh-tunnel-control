package main

import (
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tunnelcontrol/internal/monitor"
	"tunnelcontrol/internal/tray"
)

// trayMenu is the tray icon's menu. Its structure (one submenu per tunnel) is rebuilt only when
// tunnels are added, removed or renamed; labels, enabled state and checkmarks update in place.
type trayMenu struct {
	svc     *TunnelService
	st      *application.SystemTray
	app     *application.App
	sig     string
	summary *application.MenuItem
	traffic *application.MenuItem
	pause   *application.MenuItem
	upd     *application.MenuItem
	tunnels []*tunnelItems
}

type tunnelItems struct {
	id       string
	sub      *application.Menu
	status   *application.MenuItem
	lastTest *application.MenuItem
	fwds     []*application.MenuItem
	startSt  *application.MenuItem
	test     *application.MenuItem
	autoItem *application.MenuItem
}

// setupTray builds the tray icon and its menu. A left click toggles the window.
func setupTray(app *application.App, svc *TunnelService) *trayMenu {
	st := app.SystemTray.New()
	st.SetTooltip(appName + " " + version)
	if icon, err := tray.Icon(tray.Grey); err == nil {
		st.SetIcon(icon)
	}
	tm := &trayMenu{svc: svc, st: st, app: app}
	st.OnClick(func() {
		if svc.win.IsVisible() {
			svc.win.Hide()
		} else {
			showWindow(svc.win)
		}
	})
	tm.rebuild(svc.mon.Snapshot())
	return tm
}

// signature changes only when the menu's shape must change.
func signature(snap monitor.Snapshot) string {
	var b strings.Builder
	for _, t := range snap.Tunnels {
		fmt.Fprintf(&b, "%s|%s|%d;", t.ID, t.Name, len(t.Forwards))
		for _, f := range t.Forwards {
			b.WriteString(f.Name + ";")
		}
	}
	return b.String()
}

func (tm *trayMenu) rebuild(snap monitor.Snapshot) {
	menu := tm.app.NewMenu()
	tm.summary = menu.Add("").SetEnabled(false)
	tm.traffic = menu.Add("").SetEnabled(false)
	menu.AddSeparator()

	tm.tunnels = nil
	for _, t := range snap.Tunnels {
		ti := &tunnelItems{id: t.ID}
		ti.sub = menu.AddSubmenu(t.Name)
		ti.status = ti.sub.Add("").SetEnabled(false)
		ti.lastTest = ti.sub.Add("").SetEnabled(false)
		for range t.Forwards {
			ti.fwds = append(ti.fwds, ti.sub.Add("").SetEnabled(false))
		}
		ti.sub.AddSeparator()
		id := t.ID
		ti.startSt = ti.sub.Add("").OnClick(func(*application.Context) {
			if cur, ok := tm.tunnelNow(id); ok && cur.Wanted {
				tm.run(func() error { return tm.svc.mon.StopTunnel(id) })
			} else {
				tm.run(func() error { return tm.svc.mon.StartTunnel(id) })
			}
		})
		ti.test = ti.sub.Add("Test connection").OnClick(func(*application.Context) {
			go func() {
				if _, err := tm.svc.mon.TestTunnel(id); err != nil {
					log.Printf("tray test %s: %v", id, err)
				}
			}()
		})
		ti.autoItem = ti.sub.AddCheckbox("Start when the app opens", false)
		ti.autoItem.OnClick(func(*application.Context) {
			if cur, ok := tm.tunnelNow(id); ok {
				tm.run(func() error { return tm.svc.mon.SetAutoStart(id, !cur.AutoStart) })
			}
		})
		tm.tunnels = append(tm.tunnels, ti)
	}
	if len(snap.Tunnels) > 0 {
		menu.AddSeparator()
	}

	menu.Add("Start all tunnels").OnClick(func(*application.Context) { send(tm.svc, "start-all") })
	menu.Add("Stop all tunnels").OnClick(func(*application.Context) { send(tm.svc, "stop-all") })
	tm.pause = menu.AddCheckbox("Pause checks", false).OnClick(func(*application.Context) {
		if s := tm.svc.mon.Snapshot(); s.Paused {
			send(tm.svc, "resume")
		} else {
			send(tm.svc, "pause")
		}
	})
	menu.AddSeparator()
	menu.Add("Show window").OnClick(func(*application.Context) { showWindow(tm.svc.win) })
	menu.Add("Hide to tray").OnClick(func(*application.Context) { tm.svc.win.Hide() })
	menu.Add("Open log file").OnClick(func(*application.Context) {
		openPath(tm.svc.mon.LogPath())
	})
	menu.Add("Open state folder").OnClick(func(*application.Context) {
		openPath(filepath.Dir(tm.svc.mon.LogPath()))
	})
	menu.AddSeparator()
	tm.upd = menu.Add("Check for updates").OnClick(func(*application.Context) {
		go func() {
			st := tm.svc.upd.Status()
			var err error
			if st.Available {
				err = tm.svc.InstallUpdate() // the click is the consent; on success the app restarts
			} else {
				st, err = tm.svc.CheckForUpdates()
				tm.app.Event.Emit("update-msg", checkResult(st, err))
			}
			if err != nil {
				log.Printf("tray update: %v", err)
				tm.svc.mon.Note("warn", err.Error())
				tm.app.Event.Emit("update-msg", err.Error())
			}
		}()
	})
	menu.Add("Quit").OnClick(func(*application.Context) { tm.svc.Quit() })

	tm.sig = signature(snap)
	tm.st.SetMenu(menu)
}

// update refreshes every label from the latest snapshot.
func (tm *trayMenu) update(snap monitor.Snapshot) {
	if signature(snap) != tm.sig {
		tm.rebuild(snap)
	}
	var rateIn, rateOut int64
	for _, t := range snap.Tunnels {
		for _, f := range t.Forwards {
			rateIn += f.RateIn
			rateOut += f.RateOut
		}
	}
	colour, tip := tray.Status(snap)
	if icon, err := tray.Icon(colour); err == nil {
		tm.st.SetIcon(icon)
	}
	tm.st.SetTooltip(tip)
	tm.summary.SetLabel(tip)
	tm.traffic.SetLabel(fmt.Sprintf("Traffic  sent %s/s  received %s/s", humanBytes(rateIn), humanBytes(rateOut)))
	tm.pause.SetChecked(snap.Paused)
	us := tm.svc.upd.Status()
	tm.upd.SetLabel(updateWord(us)).SetEnabled(!us.Installing && !us.Checking && !us.Off)

	for i, t := range snap.Tunnels {
		if i >= len(tm.tunnels) {
			break
		}
		ti := tm.tunnels[i]
		for j, f := range t.Forwards {
			if j < len(ti.fwds) {
				ti.fwds[j].SetLabel(forwardLine(f))
			}
		}
		ti.sub.SetLabel(fmt.Sprintf("%s  %s", t.Name, stateWord(t)))
		ti.status.SetLabel(fmt.Sprintf("%s · %s · %s", t.State, t.Host, lastLine(t)))
		ti.lastTest.SetLabel(testLine(t))
		switch {
		case t.State == "stopping":
			ti.startSt.SetLabel("Stopping…").SetEnabled(false)
		case t.Wanted:
			ti.startSt.SetLabel("Stop tunnel").SetEnabled(true)
		default:
			ti.startSt.SetLabel("Start tunnel").SetEnabled(true)
		}
		ti.autoItem.SetChecked(t.AutoStart)
	}
}

// tunnelNow returns the tunnel's current state from a fresh snapshot, for click handlers.
func (tm *trayMenu) tunnelNow(id string) (monitor.TunnelView, bool) {
	for _, t := range tm.svc.mon.Snapshot().Tunnels {
		if t.ID == id {
			return t, true
		}
	}
	return monitor.TunnelView{}, false
}

// run performs a tunnel action and logs any failure.
func (tm *trayMenu) run(f func() error) {
	if err := f(); err != nil {
		log.Printf("tray action: %v", err)
	}
}

func stateWord(t monitor.TunnelView) string {
	switch t.State {
	case "up":
		return "Up"
	case "starting":
		return "Starting"
	case "stopping":
		return "Stopping"
	case "down":
		return "Retrying"
	}
	return "Stopped"
}

// testLine is the most recent Test connection result, shown in the tunnel's submenu.
func testLine(t monitor.TunnelView) string {
	if t.LastTest == nil {
		return "Last test: none yet"
	}
	res := t.LastTest
	ssh := "SSH failed"
	if res.SSHOk {
		ssh = fmt.Sprintf("SSH ok %.1fs", float64(res.SSHMs)/1000)
	}
	ok := 0
	for _, f := range res.Forwards {
		if f.Status == "rojo-ok" || f.Status == "open" {
			ok++
		}
	}
	return fmt.Sprintf("Last test %s: %s, %d of %d forwards ok", res.At, ssh, ok, len(res.Forwards))
}

func lastLine(t monitor.TunnelView) string {
	healthy, enabled := 0, 0
	for _, f := range t.Forwards {
		if f.Disabled {
			continue
		}
		enabled++
		if f.Listening && (f.Expect == "" || f.Rojo) {
			healthy++
		}
	}
	return fmt.Sprintf("%d of %d forwards healthy", healthy, enabled)
}

// forwardLine is one forward as a menu row: name, port, status, latency and traffic.
func forwardLine(f monitor.ForwardView) string {
	status := "listening"
	switch {
	case f.Disabled:
		status = "disabled"
	case !f.Listening:
		status = "not listening"
	case f.Expect != "" && f.Rojo && f.ExpectOK != nil && *f.ExpectOK:
		status = "Rojo OK"
	case f.Expect != "" && f.ExpectOK != nil && !*f.ExpectOK:
		status = "WRONG PROJECT"
	case f.Expect != "":
		status = "Rojo unreachable"
	}
	lat := ""
	if f.LatencyMs >= 0 {
		lat = fmt.Sprintf("  %d ms", f.LatencyMs)
	}
	return fmt.Sprintf("%s :%d  %s%s  ↓%s/s ↑%s/s", f.Name, f.Port, status, lat,
		humanBytes(f.RateOut), humanBytes(f.RateIn))
}

func humanBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	units := []string{"B", "KB", "MB", "GB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// openPath opens a file or folder with the default application.
func openPath(path string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	} else {
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("open %s: %v", path, err)
	}
}

func send(svc *TunnelService, cmd string) {
	if _, err := svc.mon.Command(cmd); err != nil {
		log.Printf("tray command %s: %v", cmd, err)
	}
}
