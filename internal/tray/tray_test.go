package tray

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"tunnelcontrol/internal/monitor"
)

func boolp(b bool) *bool { return &b }

func fwd(port int, listening bool, expect string, rojo bool, expectOK *bool) monitor.ForwardView {
	return monitor.ForwardView{Port: port, Name: "f", Listening: listening, Expect: expect, Rojo: rojo, ExpectOK: expectOK}
}

func tunnel(name, state string, wanted bool, fwds ...monitor.ForwardView) monitor.TunnelView {
	return monitor.TunnelView{Name: name, State: state, Wanted: wanted, Forwards: fwds}
}

func snapWith(tunnels ...monitor.TunnelView) monitor.Snapshot {
	return monitor.Snapshot{Tunnels: tunnels}
}

func TestStatusColours(t *testing.T) {
	healthy := fwd(34873, true, "MyGame", true, boolp(true))
	plain := fwd(8080, true, "", false, nil)
	dead := fwd(34875, false, "ThirdGame", false, nil)
	wrong := fwd(34872, true, "MyGame", true, boolp(false))

	cases := []struct {
		name string
		snap monitor.Snapshot
		want string
	}{
		{"all forwards healthy", snapWith(tunnel("a", "up", true, healthy, plain)), "green"},
		{"one forward not listening", snapWith(tunnel("a", "up", true, healthy, dead)), "amber"},
		{"tunnel down", snapWith(tunnel("a", "down", true, healthy)), "red"},
		{"tunnel starting", snapWith(tunnel("a", "starting", true, dead)), "amber"},
		{"nothing wanted", snapWith(tunnel("a", "stopped", false, healthy)), "grey"},
		{"wrong project beats green", snapWith(tunnel("a", "up", true, healthy, wrong)), "red"},
	}
	for _, c := range cases {
		col, _ := Status(c.snap)
		if got := colourName(col); got != c.want {
			t.Errorf("%s: colour %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWrongProjectTooltipNamesThePort(t *testing.T) {
	wrong := fwd(34872, true, "MyGame", true, boolp(false))
	wrong.Project = "OtherGame"
	_, tip := Status(snapWith(tunnel("a", "up", true, wrong)))
	if !strings.Contains(tip, "34872") || !strings.Contains(tip, "WRONG PROJECT") {
		t.Fatalf("tooltip does not name the wrong port: %q", tip)
	}
}

func TestIconIsValidICOWithPNGPayload(t *testing.T) {
	data, err := Icon(Green)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data[:6], []byte{0, 0, 1, 0, 1, 0}) {
		t.Fatalf("bad ICO header: % x", data[:6])
	}
	if !bytes.Equal(data[22:30], []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("payload is not PNG at the declared offset")
	}
}

func colourName(c color.RGBA) string {
	switch c {
	case Green:
		return "green"
	case Amber:
		return "amber"
	case Red:
		return "red"
	}
	return "grey"
}
