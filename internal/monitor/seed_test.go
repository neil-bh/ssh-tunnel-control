package monitor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// coreBrand skips a test that checks the committed core build/brand.json. A branded build changes that file, so
// these run only where TC_CORE_BRAND=1 (tools/check and CI set it; scripts/build-windows.sh does not).
func coreBrand(t *testing.T) {
	t.Helper()
	if os.Getenv("TC_CORE_BRAND") != "1" {
		t.Skip("checks the committed core brand.json; set TC_CORE_BRAND=1 (tools/check does)")
	}
}

func TestCoreBuildSeedsNothing(t *testing.T) {
	coreBrand(t)
	if list := seedTunnels(); len(list) != 0 {
		t.Fatalf("the core build must seed no tunnels, got %+v", list)
	}
}

// TestSeedTunnels: a build's seed list is used as written, an invalid tunnel in it is left out rather than stopping
// the app, and a tunnel without an id gets one.
func TestSeedTunnels(t *testing.T) {
	old := seedTunnelsJSON
	t.Cleanup(func() { seedTunnelsJSON = old })
	seedTunnelsJSON = []byte(`[
		{"id":"rojo","name":"Rojo","host":"my-server","autoStart":true,
		 "forwards":[{"name":"Game","port":34872,"remotePort":34872,"expect":"MyGame"}]},
		{"id":"bad","name":"Bad","host":"-oProxyCommand=calc","forwards":[{"port":1,"remotePort":1}]},
		{"id":"../evil","name":"Path","host":"my-server","forwards":[{"port":2,"remotePort":2}]},
		{"id":"rojo","name":"Twin","host":"my-server","forwards":[{"port":3,"remotePort":3}]},
		{"name":"No id","host":"my-server","forwards":[{"port":4,"remotePort":4}]}
	]`)
	list := seedTunnels()
	if len(list) != 2 || list[0].ID != "rojo" || list[0].Forwards[0].Expect != "MyGame" || list[0].Group != "Ungrouped" {
		t.Fatalf("seed: %+v", list)
	}
	if list[1].Name != "No id" || !idRe.MatchString(list[1].ID) {
		t.Fatalf("a seed tunnel without an id must get one: %+v", list[1])
	}
	seedTunnelsJSON = []byte(`not json`)
	if list := seedTunnels(); len(list) != 0 {
		t.Fatalf("broken seed: %+v", list)
	}
}

func TestFirstRunWritesTheSeed(t *testing.T) {
	old := seedTunnelsJSON
	t.Cleanup(func() { seedTunnelsJSON = old })
	seedTunnelsJSON = []byte(`[]`)
	path := filepath.Join(t.TempDir(), "tunnels.json")
	list, err := loadTunnels(path)
	if err != nil || len(list) != 0 {
		t.Fatalf("%+v %v", list, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "[]" {
		t.Fatalf("tunnels.json: %q %v", b, err)
	}
}

func TestNoDefaultHostInTheCoreBuild(t *testing.T) {
	coreBrand(t)
	if h := DefaultSettings().DefaultHost; h != "" {
		t.Fatalf("default host %q", h)
	}
}

func TestTunnelIDs(t *testing.T) {
	ok := func(id string) TunnelConfig {
		return TunnelConfig{ID: id, Name: "T", Host: "my-server", Forwards: []Forward{{Port: 1, RemotePort: 1}}}
	}
	for _, id := range []string{"", "t0a1b2c3", "web-app", "My_Tunnel_2"} {
		c := ok(id)
		if err := c.Validate(); err != nil {
			t.Errorf("id %q refused: %v", id, err)
		}
	}
	for _, id := range []string{"../x", "a/b", `a\b`, "a b", "a.b", "-oX=1;", "é"} {
		c := ok(id)
		if err := c.Validate(); err == nil {
			t.Errorf("id %q accepted", id)
		}
	}
}

func TestLoadTunnelsIDs(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "tunnels.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	list, err := loadTunnels(write(`[{"name":"A","host":"my-server","forwards":[{"port":1,"remotePort":1}]}]`))
	if err != nil || len(list) != 1 || !idRe.MatchString(list[0].ID) {
		t.Fatalf("an empty id must get one: %+v %v", list, err)
	}
	if _, err := loadTunnels(write(`[{"id":"../../x","name":"A","host":"my-server","forwards":[{"port":1,"remotePort":1}]}]`)); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("a path-like id must be refused: %v", err)
	}
	if _, err := loadTunnels(write(`[{"id":"a","name":"A","host":"my-server","forwards":[{"port":1,"remotePort":1}]},
		{"id":"a","name":"B","host":"my-server","forwards":[{"port":2,"remotePort":2}]}]`)); err == nil {
		t.Fatal("two tunnels with one id must be refused")
	}
}
