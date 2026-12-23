package report

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	buildcfg "tunnelcontrol/build"
)

func TestOffByDefault(t *testing.T) {
	if os.Getenv("TC_CORE_BRAND") != "1" {
		t.Skip("checks the committed core brand.json; set TC_CORE_BRAND=1 (tools/check does)")
	}
	t.Setenv(EnvOverride, "")
	if got := Target(buildcfg.Current.ReportURL); got != "" {
		t.Fatalf("the core build reports to %q; it must report nowhere", got)
	}
	// Nor can the environment turn it on.
	t.Setenv(EnvOverride, "https://example.org/r")
	if got := Target(buildcfg.Current.ReportURL); got != "" {
		t.Fatalf("the environment turned the core build's report on: %q", got)
	}
}

func TestLoopWithNoTargetSendsNothing(t *testing.T) {
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		Loop(context.Background(), "", nil, "1.0.0", `C:\x\TunnelControl.exe`, 0, time.Hour, func(error) { calls.Add(1) })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Loop with no target did not return")
	}
	if calls.Load() != 0 {
		t.Fatal("Loop with no target reported")
	}
}

func TestResolve(t *testing.T) {
	h := map[string]string{"X-Example": "1"}
	cases := []struct {
		name, built, env, want string
		headers                bool
	}{
		{"no report, no override", "", "", "", false},
		{"no report: the environment cannot turn it on", "", "https://example.org/r", "", false},
		{"the build's own", " https://example.com/r ", "", "https://example.com/r", true},
		{"off", "https://example.com/r", "off", "", false},
		{"OFF", "https://example.com/r", "OFF", "", false},
		{"same host keeps the headers", "https://example.com/r", "https://EXAMPLE.com/other", "https://EXAMPLE.com/other", true},
		{"another host drops the headers", "https://example.com/r", "https://example.org/r", "https://example.org/r", false},
		{"another port is another host", "https://example.com/r", "https://example.com:8443/r", "https://example.com:8443/r", false},
	}
	for _, c := range cases {
		t.Setenv(EnvOverride, c.env)
		got, hdrs := Resolve(c.built, h)
		if got != c.want || (hdrs != nil) != c.headers {
			t.Errorf("%s: got %q, headers %v", c.name, got, hdrs)
		}
	}
}

func TestSend(t *testing.T) {
	var got map[string]any
	var hdr string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/report" {
			w.WriteHeader(404)
			return
		}
		hdr = r.Header.Get("X-Example")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	err := Send(context.Background(), srv.Client(), srv.URL+"/report", map[string]string{"X-Example": "1"}, "1.7.1", `C:\x\TunnelControl.exe`)
	if err != nil {
		t.Fatal(err)
	}
	if hdr != "1" || got["app"] != "tunnel" || got["version"] != "1.7.1" || got["path"] != `C:\x\TunnelControl.exe` {
		t.Fatalf("sent %v (header %q)", got, hdr)
	}
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer bad.Close()
	if err := Send(context.Background(), bad.Client(), bad.URL, nil, "1.0.0", "p"); err == nil {
		t.Fatal("403 must be an error")
	}
}

func TestSendRefuses(t *testing.T) {
	c := &http.Client{}
	for _, target := range []string{"http://example.com/r", "https://user:pw@example.com/r", "not a url", ""} {
		if err := Send(context.Background(), c, target, nil, "1.0.0", "p"); err == nil {
			t.Errorf("sent to %q", target)
		}
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("a dev build was reported") }))
	defer srv.Close()
	if err := Send(context.Background(), srv.Client(), srv.URL, nil, "dev", "p"); err == nil {
		t.Fatal("a dev build must not be reported")
	}
}

func TestSendDoesNotFollowRedirects(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Store(true) }))
	defer other.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if err := Send(context.Background(), srv.Client(), srv.URL, nil, "1.0.0", "p"); err == nil || reached.Load() {
		t.Fatalf("redirect followed (err %v)", err)
	}
}
