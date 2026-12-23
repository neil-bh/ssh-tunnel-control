// Package report is an optional "this version is installed here" message, for whoever builds the app with a report
// URL (build/brand.json: reportURL and reportHeaders). The core build has none, and nothing is sent.
//
// The message is a POST of {"app": "tunnel", "version", "path", "installed": true} as JSON, with the build's
// headers. The app holds no secret of its own for it: put any header the receiver needs in brand.json.
package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// EnvOverride changes the report on this computer: "off" turns it off, and an https address replaces the build's
// report URL. It cannot turn a report on: a build without a reportURL never reports, whatever the environment says.
const EnvOverride = "TUNNELCONTROL_REPORT_URL"

// Resolve says where to report and with which headers, or "" when the report is off. With no override it is the
// build's URL and headers. An override that points at another host than the build's drops the build's headers, so
// they are only ever sent to the host they were made for.
func Resolve(built string, headers map[string]string) (string, map[string]string) {
	built = strings.TrimSpace(built)
	v := strings.TrimSpace(os.Getenv(EnvOverride))
	switch {
	case built == "", strings.EqualFold(v, "off"):
		return "", nil
	case v == "":
		return built, headers
	}
	if !sameHost(built, v) {
		return v, nil
	}
	return v, headers
}

// Target is Resolve without the headers.
func Target(built string) string {
	t, _ := Resolve(built, nil)
	return t
}

func sameHost(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && ua.Host != "" && strings.EqualFold(ua.Host, ub.Host)
}

var plainVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// checkTarget accepts a plain https address only (no user name or password in it).
func checkTarget(target string) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("the report URL is not a plain https address")
	}
	return nil
}

// Send posts one report. A development build (a version that is not x.y.z) is never reported.
func Send(ctx context.Context, client *http.Client, target string, headers map[string]string, version, path string) error {
	if err := checkTarget(target); err != nil {
		return err
	}
	if !plainVersion.MatchString(version) {
		return fmt.Errorf("version %q is not a release", version)
	}
	body, _ := json.Marshal(map[string]any{"app": "tunnel", "version": version, "path": path, "installed": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TunnelControl/"+version+" (Windows)")
	for n, v := range headers {
		req.Header.Set(n, v)
	}
	c := *client
	// A redirect is not followed: the report goes to the configured host only.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the report was answered %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// Loop reports `first` after start and then every `every`, calling done with each result. After a failure it tries
// again after 1, 2, 5 and then every 15 minutes until one gets through. It returns at once when target or path is
// empty (no report configured, or the app could not find itself).
func Loop(ctx context.Context, target string, headers map[string]string, version, path string, first, every time.Duration, done func(error)) {
	if target == "" || path == "" {
		return
	}
	client := &http.Client{Timeout: 20 * time.Second}
	retry := []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute}
	fails := 0
	t := time.NewTimer(first)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			err := Send(ctx, client, target, headers, version, path)
			done(err)
			if err == nil {
				fails = 0
				t.Reset(every)
				continue
			}
			// Not reachable yet (at logon the network may still be coming up): try again soon.
			t.Reset(retry[min(fails, len(retry)-1)])
			fails++
		}
	}
}
