package monitor

import (
	"strings"
	"testing"
)

const sampleDashboard = `<html><body><div class="stats"><span class="stat"><span class="stat-name">Server Version: </span><span class="stat-value">7.7.1</span></span><span class="stat"><span class="stat-name">Project: </span><span class="stat-value">MyGame</span></span><span class="stat"><span class="stat-name">Server Uptime: </span><span class="stat-value">8days 23h 55m 37s</span></span></div></body></html>`

func TestParseDashboardReadsProjectVersionUptime(t *testing.T) {
	info, err := ParseDashboard(sampleDashboard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Ok || info.Project != "MyGame" || info.Version != "7.7.1" {
		t.Fatalf("bad parse: %+v", info)
	}
	want := int64(8*86400 + 23*3600 + 55*60 + 37)
	if info.UptimeSec != want {
		t.Fatalf("uptime %d, want %d", info.UptimeSec, want)
	}
}

func TestParseDashboardRejectsNonRojoPages(t *testing.T) {
	if _, err := ParseDashboard("<html>hello</html>"); err == nil {
		t.Fatal("expected an error for a page that is not a Rojo dashboard")
	}
}

func TestParseUptimeFormats(t *testing.T) {
	cases := map[string]int64{
		"21m 21s":           21*60 + 21,
		"8days 23h 55m 37s": 8*86400 + 23*3600 + 55*60 + 37,
		"2h 5m":             2*3600 + 5*60,
		"1d 3h 2m 9s":       86400 + 3*3600 + 2*60 + 9,
		"45s":               45,
		"":                  0,
	}
	for in, want := range cases {
		if got := ParseUptime(in); got != want {
			t.Errorf("ParseUptime(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseNetstatCountsEstablishedOnLocalPortOnly(t *testing.T) {
	out := strings.Join([]string{
		"Active Connections",
		"  Proto  Local Address          Foreign Address        State           PID",
		"  TCP    127.0.0.1:34873        127.0.0.1:50123        ESTABLISHED     1234",
		"  TCP    127.0.0.1:34873        127.0.0.1:50124        ESTABLISHED     1234",
		"  TCP    127.0.0.1:34873        127.0.0.1:50125        TIME_WAIT       0",
		"  TCP    127.0.0.1:134873       127.0.0.1:50126        ESTABLISHED     1234",
		"  TCP    127.0.0.1:34875        127.0.0.1:50127        ESTABLISHED     1234",
	}, "\n")
	if got := parseNetstatEstablished(out, 34873); got != 2 {
		t.Fatalf("got %d, want 2", got)
	}
}

func TestParseSSCount(t *testing.T) {
	out := "ESTAB 0 0 127.0.0.1:34873 127.0.0.1:50000\nESTAB 0 0 127.0.0.1:34873 127.0.0.1:50001\n"
	if got := parseSSCount(out); got != 2 {
		t.Fatalf("got %d, want 2", got)
	}
	if got := parseSSCount(""); got != 0 {
		t.Fatalf("empty output gave %d", got)
	}
}
