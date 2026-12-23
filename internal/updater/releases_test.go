package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// releaseServer serves latest.json at /latest.json and the asset at /download/<tag>/<asset> (via a redirect, as GitHub does).
func releaseServer(t *testing.T, latest func(base string) string, asset []byte) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/latest.json":
			if latest == nil {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, latest(srv.URL))
		case strings.HasPrefix(r.URL.Path, "/download/"):
			http.Redirect(w, r, srv.URL+"/storage/blob", http.StatusFound)
		case r.URL.Path == "/storage/blob":
			w.Write(asset)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func bigAsset() []byte { return bytes.Repeat([]byte("TunnelControl 1.8.0 "), 60000) } // > 1 MB

func latestJSON(app, ver string, asset []byte, sizeDelta int64) func(string) string {
	h := sha256.Sum256(asset)
	return func(base string) string {
		return fmt.Sprintf(`{"app":%q,"version":%q,"sha256":%q,"size":%d,"url":%q,"notes_title":"Big things"}`,
			app, ver, hex.EncodeToString(h[:]), int64(len(asset))+sizeDelta, base+"/download/tunnel-control-v"+ver+"/TunnelControl-"+ver+".exe")
	}
}

func withReleasePage(u *Updater, srv *httptest.Server) {
	u.LatestURL = srv.URL + "/latest.json"
	u.AssetPrefix = srv.URL + "/download/"
	c := NewHTTPClient()
	c.Transport = srv.Client().Transport
	u.HTTP = c
}

func TestReleasePageFirst(t *testing.T) {
	asset := bigAsset()
	u, fd, _ := setup(t, "1.7.1", []byte("server exe"), "")
	withReleasePage(u, releaseServer(t, latestJSON(AppID, "1.8.0", asset, 0), asset))
	st, err := u.Check(context.Background())
	if err != nil || !st.Available || st.Latest != "1.8.0" || st.Source != SourceReleases || st.Notes != "Big things" {
		t.Fatalf("check: %+v %v", st, err)
	}
	n := len(fd.calls)
	if _, err := u.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(u.ExePath); !bytes.Equal(b, asset) {
		t.Fatal("installed exe is not the released asset")
	}
	for _, c := range fd.calls[n:] {
		if strings.Contains(c, "TunnelControl.exe") {
			t.Fatal("downloaded from the server although the release page's release was chosen")
		}
	}
}

func TestNothingPublishedFallsBackToServer(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", []byte("server exe"), "")
	withReleasePage(u, releaseServer(t, nil, nil))
	st, err := u.Check(context.Background())
	if err != nil || st.Source != SourceServer || st.Latest != "1.5.1" || len(fd.calls) == 0 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestReleasePageUnreachableFallsBackToServer(t *testing.T) {
	u, _, _ := setup(t, "1.5.0", []byte("server exe"), "")
	u.LatestURL = "https://127.0.0.1:1/latest.json"
	u.HTTP = NewHTTPClient()
	if st, err := u.Check(context.Background()); err != nil || st.Source != SourceServer {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestBadLatestIsAnError(t *testing.T) {
	asset := bigAsset()
	for name, l := range map[string]func(string) string{
		"other app": latestJSON("other-app", "1.8.0", asset, 0),
		"bad url": func(string) string {
			return strings.Replace(latestJSON(AppID, "1.8.0", asset, 0)(""), `"url":"`, `"url":"https://evil.example/`, 1)
		},
		"tiny size": latestJSON(AppID, "1.8.0", asset, -int64(len(asset))+10),
	} {
		u, fd, _ := setup(t, "1.7.1", nil, "")
		withReleasePage(u, releaseServer(t, l, asset))
		if st, err := u.Check(context.Background()); err == nil || st.Available || len(fd.calls) != 0 {
			t.Errorf("%s: %+v %v (server calls %d)", name, st, err, len(fd.calls))
		}
	}
}

func TestWrongSizeOrHashRefused(t *testing.T) {
	asset := bigAsset()
	for name, delta := range map[string]int64{"short": 5, "long": -5} {
		u, _, _ := setup(t, "1.7.1", nil, "")
		withReleasePage(u, releaseServer(t, latestJSON(AppID, "1.8.0", asset, delta), asset))
		if _, err := u.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		if _, err := u.Prepare(context.Background()); err == nil {
			t.Errorf("%s: wrong-size download installed", name)
		}
		if b, _ := os.ReadFile(u.ExePath); string(b) != "running 1.7.1" {
			t.Errorf("%s: running exe touched", name)
		}
		if _, err := os.Stat(u.newPath()); err == nil {
			t.Errorf("%s: bad download left behind", name)
		}
	}
	// right size, wrong bytes
	u, _, _ := setup(t, "1.7.1", nil, "")
	other := bytes.Repeat([]byte("x"), len(asset))
	withReleasePage(u, releaseServer(t, latestJSON(AppID, "1.8.0", asset, 0), other))
	_, _ = u.Check(context.Background())
	if _, err := u.Prepare(context.Background()); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("hash mismatch not refused: %v", err)
	}
}

func TestRedirectToHTTPRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.invalid/x", http.StatusFound)
	}))
	defer srv.Close()
	c := NewHTTPClient()
	c.Transport = srv.Client().Transport
	u := &Updater{HTTP: c}
	if err := u.httpGet(context.Background(), srv.URL, latestTimeout, 10, &bytes.Buffer{}); err == nil {
		t.Fatal("followed a redirect to http")
	}
}

func TestNewerServerReleaseWins(t *testing.T) {
	asset := bigAsset()
	u, _, _ := setup(t, "1.0.0", []byte("server exe"), "") // the server has 1.5.1
	withReleasePage(u, releaseServer(t, latestJSON(AppID, "1.4.0", asset, 0), asset))
	if st, err := u.Check(context.Background()); err != nil || st.Latest != "1.5.1" || st.Source != SourceServer {
		t.Fatalf("%+v %v", st, err)
	}
	u2, _, _ := setup(t, "1.0.0", nil, "")
	withReleasePage(u2, releaseServer(t, latestJSON(AppID, "1.8.0", asset, 0), asset))
	if st, err := u2.Check(context.Background()); err != nil || st.Latest != "1.8.0" || st.Source != SourceReleases {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestNoServerNothingPublishedIsQuiet(t *testing.T) {
	u, _, _ := setup(t, "1.5.0", nil, "")
	u.Host = nil // the core build: no server updates
	withReleasePage(u, releaseServer(t, nil, nil))
	st, err := u.Check(context.Background())
	if err != nil || st.Available || st.Error != "" || st.Latest != "" {
		t.Fatalf("nothing published must read as up to date: %+v %v", st, err)
	}
}

func TestNoServerReleasePageOnly(t *testing.T) {
	asset := bigAsset()
	u, fd, _ := setup(t, "1.7.1", nil, "")
	u.Host = nil
	withReleasePage(u, releaseServer(t, latestJSON(AppID, "1.8.0", asset, 0), asset))
	st, err := u.Check(context.Background())
	if err != nil || !st.Available || st.Source != SourceReleases || len(fd.calls) != 0 {
		t.Fatalf("%+v %v (ssh calls %d)", st, err, len(fd.calls))
	}
	if _, err := u.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fd.calls) != 0 {
		t.Fatal("ssh was run although the build has no server updates")
	}
}

func TestNoServerUnreachableIsAnError(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", nil, "")
	u.Host = nil
	u.LatestURL, u.AssetPrefix = "https://127.0.0.1:1/latest.json", "https://127.0.0.1:1/download/"
	u.HTTP = NewHTTPClient()
	if st, err := u.Check(context.Background()); err == nil || st.Available || len(fd.calls) != 0 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestNoSourceAtAll(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", nil, "")
	u.Host = nil
	u.LatestURL = ""
	st, err := u.Check(context.Background())
	if err != nil || !st.Off || st.Error != "" || st.Available || len(fd.calls) != 0 {
		t.Fatalf("a build with no update source is a state, not an error: %+v %v (ssh calls %d)", st, err, len(fd.calls))
	}
	if !u.Status().Off || u.Enabled() {
		t.Fatal("Status must report updates off")
	}
	if _, err := u.Prepare(context.Background()); err == nil || err.Error() != OffMessage {
		t.Fatalf("Prepare with no source: %v", err)
	}
}

func TestServerWithoutHostIsAnError(t *testing.T) {
	u, fd, _ := setup(t, "1.5.0", nil, "")
	u.Host = func() string { return "" }
	if _, err := u.Check(context.Background()); err == nil || len(fd.calls) != 0 {
		t.Fatalf("no host: %v (ssh calls %d)", err, len(fd.calls))
	}
}

func TestLatestNeedsAPrefix(t *testing.T) {
	asset := bigAsset()
	b := []byte(latestJSON(AppID, "1.8.0", asset, 0)("https://example.com"))
	if _, err := ParseLatest(b, ""); err == nil {
		t.Fatal("a latest.json was accepted with no download prefix set")
	}
	if _, err := ParseLatest(b, "https://example.com/other/"); err == nil {
		t.Fatal("a url outside the prefix was accepted")
	}
	if _, err := ParseLatest(b, "https://example.com/download/"); err != nil {
		t.Fatal(err)
	}
}
