package buildcfg

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestCommittedBrandIsNeutral checks the committed core brand.json. A branded build changes that file, so it runs only
// where TC_CORE_BRAND=1 (tools/check and CI set it; scripts/build-windows.sh does not).
func TestCommittedBrandIsNeutral(t *testing.T) {
	if os.Getenv("TC_CORE_BRAND") != "1" {
		t.Skip("checks the committed core brand.json; set TC_CORE_BRAND=1 (tools/check does)")
	}
	c := Current
	if c.Publisher != "Tunnel Control contributors" || c.StartMenuFolder != "" || c.AppID != "TunnelControl" {
		t.Fatalf("identity: %+v", c)
	}
	if c.InstanceID != DefaultInstanceID {
		t.Fatalf("instanceID %q", c.InstanceID)
	}
	if c.ReportURL != "" || len(c.ReportHeaders) != 0 {
		t.Fatal("the core build must not report anywhere")
	}
	if c.DefaultSSHHost != "" || c.ServerUpdates {
		t.Fatal("the core build has no default host and no server updates")
	}
	var seed []json.RawMessage
	if err := json.Unmarshal(c.SeedTunnels, &seed); err != nil || len(seed) != 0 {
		t.Fatalf("the core build seeds no tunnels: %s %v", c.SeedTunnels, err)
	}
	if !strings.HasPrefix(c.UpdateManifestURL, "https://raw.githubusercontent.com/") ||
		!strings.HasPrefix(c.UpdateAssetPrefix, "https://github.com/") || !strings.HasSuffix(c.UpdateAssetPrefix, "/releases/download/") {
		t.Fatalf("updates should come from the repository's own releases: %q %q", c.UpdateManifestURL, c.UpdateAssetPrefix)
	}
}

func TestParseDefaults(t *testing.T) {
	c, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.AppID != DefaultAppID || c.InstanceID != DefaultInstanceID || string(c.SeedTunnels) != "[]" {
		t.Fatalf("defaults: %+v", c)
	}
	if c.ReportURL != "" || c.UpdateManifestURL != "" || c.Publisher != "" {
		t.Fatalf("empty fields stay empty: %+v", c)
	}
}

func TestParseKeepsAFullBrand(t *testing.T) {
	c, err := Parse([]byte(`{"publisher":" Example Ltd ","startMenuFolder":"Example","appID":"Example.Tunnels",
		"instanceID":"com.example.tunnels","updateManifestURL":"https://example.com/latest.json",
		"updateAssetPrefix":"https://example.com/dl/","serverUpdates":true,"defaultSSHHost":"my-server",
		"seedTunnels":[{"id":"a","name":"A","host":"my-server","forwards":[{"port":1,"remotePort":1}]}],
		"reportURL":"https://example.com/report","reportHeaders":{"X-Example":"1"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Publisher != "Example Ltd" || c.StartMenuFolder != "Example" || c.AppID != "Example.Tunnels" ||
		c.InstanceID != "com.example.tunnels" || !c.ServerUpdates || c.DefaultSSHHost != "my-server" ||
		c.ReportHeaders["X-Example"] != "1" || !strings.Contains(string(c.SeedTunnels), `"my-server"`) {
		t.Fatalf("%+v", c)
	}
}

func TestParseRefusesBadFields(t *testing.T) {
	for _, bad := range []string{
		`not json`,
		`{"appID":"a b"}`,
		`{"instanceID":"x/y"}`,
		`{"startMenuFolder":"..\\up"}`,
		`{"startMenuFolder":"a:b"}`,
		`{"updateManifestURL":"https://x/latest.json"}`,
		`{"updateManifestURL":"http://x/latest.json","updateAssetPrefix":"https://x/"}`,
		`{"updateManifestURL":"https://x/latest.json","updateAssetPrefix":"https://x/dl"}`,
		`{"reportURL":"http://x/report"}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
