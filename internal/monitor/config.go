package monitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	buildcfg "tunnelcontrol/build"
)

// Forward is one port the app publishes on this PC. Clients connect to Port on 127.0.0.1;
// the app carries the bytes through an SSH tunnel to RemotePort on the SSH host.
// Expect, when set, is the Rojo project name that must answer on Port (Rojo health check).
type Forward struct {
	Name       string `json:"name"`
	Port       int    `json:"port"`
	RemotePort int    `json:"remotePort"`
	Expect     string `json:"expect"`
	Disabled   bool   `json:"disabled,omitempty"` // kept in the list but not forwarded
}

// TunnelConfig is one saved tunnel: a single SSH connection carrying one or more forwards.
type TunnelConfig struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Group     string    `json:"group"`
	Host      string    `json:"host"`
	AutoStart bool      `json:"autoStart"`
	Forwards  []Forward `json:"forwards"`
}

// Settings are the app-wide preferences.
type Settings struct {
	Theme       string `json:"theme"`       // system | light | dark
	PollSeconds int    `json:"pollSeconds"` // how often Rojo servers are checked
	DefaultHost string `json:"defaultHost"` // pre-filled when adding a tunnel
	StartInTray bool   `json:"startInTray"` // open hidden in the tray instead of showing the window
	// CloseToTray: closing the window (the X button, Alt+F4) keeps the app in the tray. When off, closing exits the app.
	// Exit in the File menu and Quit in the tray always exit, whatever this is.
	CloseToTray bool `json:"closeToTray"`
	// MinimiseToTray: minimising hides the window to the tray. When off, minimising goes to the taskbar as usual.
	MinimiseToTray bool `json:"minimiseToTray"`
}

// Options are the start-up settings from the command line.
type Options struct {
	SSHExe   string
	StateDir string
	Version  string
}

// seedTunnelsJSON is the first-run list: build/brand.json's seedTunnels (none in the core build). A build changes the
// JSON, not the Go. TestSeedTunnels keeps it valid.
var seedTunnelsJSON = []byte(buildcfg.Current.SeedTunnels)

// seedTunnels is written on first run. A tunnel that would not pass Validate is left out.
func seedTunnels() []TunnelConfig {
	var list []TunnelConfig
	if err := json.Unmarshal(seedTunnelsJSON, &list); err != nil {
		return nil
	}
	out := []TunnelConfig{}
	seen := map[string]bool{}
	for _, t := range list {
		if t.ID == "" {
			t.ID = newID()
		}
		if t.Validate() == nil && !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out
}

// defaultHost is pre-filled when adding a tunnel: build/brand.json's defaultSSHHost, when it is a valid alias.
func defaultHost() string {
	if h := strings.TrimSpace(buildcfg.Current.DefaultSSHHost); hostRe.MatchString(h) {
		return h
	}
	return ""
}

func defaultSettings() Settings {
	return Settings{Theme: "system", PollSeconds: 30, DefaultHost: defaultHost(), StartInTray: false, CloseToTray: true, MinimiseToTray: false}
}

// DefaultOptions returns the start-up options for this platform.
func DefaultOptions() Options {
	opt := Options{SSHExe: "ssh", StateDir: defaultStateDir()}
	if runtime.GOOS == "windows" {
		opt.SSHExe = filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
	}
	return opt
}

// defaultStateDir is this platform's state folder: %LOCALAPPDATA%\TunnelControl on Windows.
func defaultStateDir() string {
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "TunnelControl")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "state", "tunnel-control")
}

// A host is a plain alias. It must not start with '-' or '.', because ssh would read it as an option (for example
// -oProxyCommand=...) and run it.
// idRe is a tunnel id. It names the tunnel's ssh log file (ssh-<id>.log), so it is never a path.
var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var hostRe = regexp.MustCompile(`^[A-Za-z0-9_@][A-Za-z0-9._@-]*$`)

// Validate checks a tunnel before it is saved. It does not check other tunnels.
func (t *TunnelConfig) Validate() error {
	t.Name = strings.TrimSpace(t.Name)
	t.Group = strings.TrimSpace(t.Group)
	t.Host = strings.TrimSpace(t.Host)
	// An empty id is a new tunnel: it gets one when it is saved (or loaded).
	if t.ID != "" && !idRe.MatchString(t.ID) {
		return fmt.Errorf("tunnel id %q may only use letters, digits, - and _", t.ID)
	}
	if t.Name == "" {
		return errors.New("the tunnel needs a name")
	}
	if t.Group == "" {
		t.Group = "Ungrouped"
	}
	if !hostRe.MatchString(t.Host) {
		return fmt.Errorf("SSH host %q must be a host alias from your ssh config", t.Host)
	}
	if len(t.Forwards) == 0 {
		return errors.New("add at least one forward")
	}
	seen := map[int]bool{}
	for i := range t.Forwards {
		f := &t.Forwards[i]
		f.Name = strings.TrimSpace(f.Name)
		f.Expect = strings.TrimSpace(f.Expect)
		if f.Name == "" {
			f.Name = fmt.Sprintf("Forward %d", i+1)
		}
		if f.Port < 1 || f.Port > 65535 {
			return fmt.Errorf("%s: local port %d is not a valid port", f.Name, f.Port)
		}
		if f.RemotePort < 1 || f.RemotePort > 65535 {
			return fmt.Errorf("%s: remote port %d is not a valid port", f.Name, f.RemotePort)
		}
		if seen[f.Port] {
			return fmt.Errorf("local port %d is listed twice in %s", f.Port, t.Name)
		}
		seen[f.Port] = true
	}
	return nil
}

// loadTunnels reads tunnels.json, seeding it on first run.
func loadTunnels(path string) ([]TunnelConfig, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		seeded := seedTunnels()
		return seeded, saveTunnels(path, seeded)
	}
	if err != nil {
		return nil, err
	}
	var list []TunnelConfig
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	// A hand-edited or damaged file gets the same checks as a tunnel saved from the window. The app refuses to start
	// with an invalid tunnel, so the problem is named rather than run.
	seen := map[string]bool{}
	for i := range list {
		if list[i].ID == "" {
			list[i].ID = newID()
		}
		if err := list[i].Validate(); err != nil {
			return nil, fmt.Errorf("%s: tunnel %d (%q) is not valid: %w", path, i+1, list[i].Name, err)
		}
		if seen[list[i].ID] {
			return nil, fmt.Errorf("%s: tunnel %d (%q) has the same id as an earlier one (%q)", path, i+1, list[i].Name, list[i].ID)
		}
		seen[list[i].ID] = true
	}
	return list, nil
}

func saveTunnels(path string, list []TunnelConfig) error {
	if list == nil {
		list = []TunnelConfig{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

func loadSettings(path string) (Settings, error) {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings(), fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return normaliseSettings(s)
}

func normaliseSettings(s Settings) (Settings, error) {
	switch s.Theme {
	case "system", "light", "dark":
	default:
		return s, fmt.Errorf("theme %q must be system, light or dark", s.Theme)
	}
	if s.PollSeconds < 5 || s.PollSeconds > 600 {
		return s, errors.New("poll interval must be between 5 and 600 seconds")
	}
	s.DefaultHost = strings.TrimSpace(s.DefaultHost)
	if s.DefaultHost != "" && !hostRe.MatchString(s.DefaultHost) {
		return s, fmt.Errorf("default SSH host %q is not a valid alias", s.DefaultHost)
	}
	return s, nil
}

func saveSettings(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// DefaultSettings returns the settings a new install starts with.
func DefaultSettings() Settings { return defaultSettings() }
