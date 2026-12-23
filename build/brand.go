// Package buildcfg holds the settings fixed when the app is built (brand.json beside this file). A fork or a private
// build changes that one file (and the pictures) instead of the code.
package buildcfg

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed brand.json
var raw []byte

// Config is brand.json. Every field may be empty: that switches the thing off or leaves the plain default.
type Config struct {
	Publisher       string `json:"publisher"`       // shown in Add/Remove Programs, the exe's details and About
	StartMenuFolder string `json:"startMenuFolder"` // "" = the shortcut sits at the top of the Start menu
	AppID           string `json:"appID"`           // the Add/Remove Programs key
	InstanceID      string `json:"instanceID"`      // the single-instance lock's name and the Windows manifest identity
	// Updates from published releases: a latest.json, and the prefix every download URL in it must start with.
	// Both empty = no release page is asked.
	UpdateManifestURL string `json:"updateManifestURL"`
	UpdateAssetPrefix string `json:"updateAssetPrefix"`
	// ServerUpdates also reads release.json over ssh from the default SSH host (see internal/updater).
	ServerUpdates  bool            `json:"serverUpdates"`
	DefaultSSHHost string          `json:"defaultSSHHost"` // pre-filled when adding a tunnel
	SeedTunnels    json.RawMessage `json:"seedTunnels"`    // the tunnel list a first run starts with ([] = none)
	// ReportURL, when set (https only), is told "this version is installed here"; ReportHeaders go with it.
	ReportURL     string            `json:"reportURL"`
	ReportHeaders map[string]string `json:"reportHeaders"`
}

// Default values for the fields that must not be empty.
const (
	DefaultAppID      = "TunnelControl"
	DefaultInstanceID = "io.github.neil-bh.tunnel-control"
)

// Current is the embedded brand.json.
var Current = mustParse(raw)

func mustParse(b []byte) Config {
	c, err := Parse(b)
	if err != nil {
		panic("build/brand.json: " + err.Error())
	}
	return c
}

var (
	idRe     = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	folderRe = regexp.MustCompile(`^[^<>:"/\\|?*\x00-\x1f]*$`)
)

// Parse reads brand.json, fills the defaults and checks the fields a build cannot run with wrong.
func Parse(b []byte) (Config, error) {
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	for _, s := range []*string{&c.Publisher, &c.StartMenuFolder, &c.AppID, &c.InstanceID, &c.UpdateManifestURL,
		&c.UpdateAssetPrefix, &c.DefaultSSHHost, &c.ReportURL} {
		*s = strings.TrimSpace(*s)
	}
	if c.AppID == "" {
		c.AppID = DefaultAppID
	}
	if c.InstanceID == "" {
		c.InstanceID = DefaultInstanceID
	}
	switch {
	case !idRe.MatchString(c.AppID):
		return c, fmt.Errorf("appID %q may hold only letters, digits, dots, hyphens and underscores", c.AppID)
	case !idRe.MatchString(c.InstanceID):
		return c, fmt.Errorf("instanceID %q may hold only letters, digits, dots, hyphens and underscores", c.InstanceID)
	case !folderRe.MatchString(c.StartMenuFolder) || strings.Contains(c.StartMenuFolder, ".."):
		return c, fmt.Errorf("startMenuFolder %q is not a plain folder name", c.StartMenuFolder)
	case (c.UpdateManifestURL == "") != (c.UpdateAssetPrefix == ""):
		return c, fmt.Errorf("updateManifestURL and updateAssetPrefix go together: set both or neither")
	case c.UpdateManifestURL != "" && !strings.HasPrefix(c.UpdateManifestURL, "https://"):
		return c, fmt.Errorf("updateManifestURL must be https")
	case c.UpdateAssetPrefix != "" && (!strings.HasPrefix(c.UpdateAssetPrefix, "https://") || !strings.HasSuffix(c.UpdateAssetPrefix, "/")):
		return c, fmt.Errorf("updateAssetPrefix must be https and end in /")
	case c.ReportURL != "" && !strings.HasPrefix(c.ReportURL, "https://"):
		return c, fmt.Errorf("reportURL must be https")
	}
	if len(c.SeedTunnels) == 0 || string(c.SeedTunnels) == "null" {
		c.SeedTunnels = json.RawMessage("[]")
	}
	return c, nil
}
