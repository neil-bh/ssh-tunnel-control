package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	buildcfg "tunnelcontrol/build"
	"tunnelcontrol/internal/monitor"
	"tunnelcontrol/internal/updater"
)

// TunnelService is the Go side of the window. Its exported methods are callable from the page as
// main.TunnelService.<Method>.
type TunnelService struct {
	mon      *monitor.Monitor
	app      *application.App
	win      *application.WebviewWindow
	upd      *updater.Updater
	passArgs []string // command-line flags to hand on when restarting into a new version
	quitting atomic.Bool
}

// Brand is what the page shows of build/brand.json.
type Brand struct {
	Publisher string `json:"publisher"` // "" = no publisher line or status-bar mark
}

// GetBrand returns the build's publisher for the status bar and the About dialog.
func (s *TunnelService) GetBrand() Brand {
	return Brand{Publisher: buildcfg.Current.Publisher}
}

// GetSnapshot returns the full state the page renders.
func (s *TunnelService) GetSnapshot() monitor.Snapshot {
	return s.mon.Snapshot()
}

// Command runs a UI action. Window actions are handled here, everything else goes to the monitor.
func (s *TunnelService) Command(cmd string) (string, error) {
	switch cmd {
	case "quit":
		s.Quit()
		return "quitting", nil
	case "hide":
		s.win.Hide()
		return "hidden to tray", nil
	case "show":
		showWindow(s.win)
		return "shown", nil
	case "minimise":
		s.win.Minimise()
		return "minimised", nil
	}
	return s.mon.Command(cmd)
}

// StartTunnel asks one tunnel to run.
func (s *TunnelService) StartTunnel(id string) error {
	return s.mon.StartTunnel(id)
}

// StopTunnel stops one tunnel and stops it reconnecting.
func (s *TunnelService) StopTunnel(id string) error {
	return s.mon.StopTunnel(id)
}

// TestTunnel runs the ssh and forward checks for one tunnel.
func (s *TunnelService) TestTunnel(id string) (monitor.TestResult, error) {
	return s.mon.TestTunnel(id)
}

// SaveTunnel adds or updates a tunnel.
func (s *TunnelService) SaveTunnel(t monitor.TunnelConfig) (monitor.TunnelConfig, error) {
	return s.mon.SaveTunnel(t)
}

// DeleteTunnel removes a stopped tunnel.
func (s *TunnelService) DeleteTunnel(id string) error {
	return s.mon.DeleteTunnel(id)
}

// GetSettings returns the preferences.
func (s *TunnelService) GetSettings() monitor.Settings {
	return s.mon.GetSettings()
}

// SaveSettings validates and stores the preferences.
func (s *TunnelService) SaveSettings(st monitor.Settings) (monitor.Settings, error) {
	return s.mon.SaveSettings(st)
}

// TailLog returns the last n lines of the log file, oldest first.
func (s *TunnelService) TailLog(n int) []string {
	if n <= 0 || n > 2000 {
		n = 300
	}
	return s.mon.LogTail(n)
}

// Quit closes the window for real. Without the flag, the close hook would only hide it to the tray.
func (s *TunnelService) Quit() {
	s.quitting.Store(true)
	s.app.Quit()
}

func (s *TunnelService) isQuitting() bool {
	return s.quitting.Load()
}

func showWindow(win *application.WebviewWindow) {
	win.Show()
	win.Restore()
	win.Focus()
}
