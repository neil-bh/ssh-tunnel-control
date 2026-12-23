// Package updater lets Tunnel Control update itself, from up to two sources, both fixed when the app is built
// (build/brand.json):
//
//   - the release page: a latest.json (updateManifestURL, 3 s timeout; written by tools/release). The app downloads
//     exactly the url it names, which must start with updateAssetPrefix, and checks size and SHA-256 before installing.
//     A missing latest.json (404) means nothing is published yet, which is not an error.
//   - the server (serverUpdates): release.json and TunnelControl.exe in ReleaseDir on the default SSH host, read over
//     the app's own ssh. It is asked when the release page cannot be reached or has nothing published, and its
//     release wins when it is newer.
//
// Install order (Windows lets a running exe be renamed, not overwritten):
//
//	download to TunnelControl.new.exe → check SHA-256 → running exe → TunnelControl.old.exe →
//	.new.exe → TunnelControl.exe → start it with -after-update <pid> → this app quits.
//
// The new app waits for the old pid to exit before it takes the single-instance lock. TunnelControl.old.exe is
// kept as the one-step rollback until the next update replaces it.
package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ReleaseDir is where a release is kept on the server, relative to the remote home folder (ssh runs commands from the
// home folder, so no ~ is needed): release.json ({"version", "sha256", "notes"}) and TunnelControl.exe.
const ReleaseDir = ".local/share/tunnel-control/release"

// Release is release.json (the server) or latest.json (the release page).
type Release struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes"`
	URL     string `json:"url,omitempty"`  // release page only: the asset to download
	Size    int64  `json:"size,omitempty"` // release page only: its exact size
	Source  string `json:"-"`              // SourceReleases or SourceServer
}

// The release page's latest.json (see tools/release).
const (
	AppID           = "tunnel-control" // latest.json's "app"
	maxAssetSize    = 200 << 20
	latestTimeout   = 3 * time.Second
	downloadTimeout = 10 * time.Minute
)

// SourceReleases and SourceServer name where a release came from.
const (
	SourceReleases = "the release page"
	SourceServer   = "the server"
)

// errNotPublished is the release page answering 404: nothing published there yet, so the server (if any) is asked.
var errNotPublished = errors.New("nothing published yet")

// errNoSource is a build with neither source.
var errNoSource = errors.New("this build has no update source")

// Status is what the window and the tray show.
type Status struct {
	Current     string    `json:"current"`
	Latest      string    `json:"latest"`
	Notes       string    `json:"notes"`
	Available   bool      `json:"available"`
	Checking    bool      `json:"checking"`
	Installing  bool      `json:"installing"`
	LastCheck   time.Time `json:"lastCheck"`
	Error       string    `json:"error"`
	Skipped     bool      `json:"skipped"` // the latest release is the version rolled back from
	Source      string    `json:"source"`  // where the latest release was found: the release page or the server
	CanRollBack bool      `json:"canRollBack"`
	Off         bool      `json:"off"` // the build has no update source: a state, not an error
}

// OffMessage is what the app shows for a build with no update source.
const OffMessage = "Updates are off in this build"

// Enabled says whether the build has any update source (a release page or the server).
func (u *Updater) Enabled() bool {
	return (u.LatestURL != "" && u.HTTP != nil) || u.Host != nil
}

// Runner runs ssh with the given arguments, writing its stdout to out.
type Runner func(ctx context.Context, out io.Writer, args ...string) error

// Updater checks for, downloads and installs releases.
type Updater struct {
	Current  string        // this build's version
	ExePath  string        // the running exe, resolved at start (before any rename)
	Host     func() string // ssh host alias of the server; nil = the server is never asked
	Run      Runner
	SkipFile string // remembers a version not to offer again; "" keeps nothing
	// LatestURL is the release page's latest.json ("" skips it). Every download URL it names must start with
	// AssetPrefix (a latest.json is refused when AssetPrefix is empty). HTTP fetches both.
	LatestURL   string
	AssetPrefix string
	HTTP        *http.Client

	checkMu sync.Mutex // one check at a time; a second waits for the first
	mu      sync.Mutex
	st      Status
	release Release
}

// New makes an Updater that runs sshExe.
func New(current, exePath, sshExe string, host func() string, hide func(*exec.Cmd)) *Updater {
	run := func(ctx context.Context, out io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, sshExe, args...)
		cmd.Stdout = out
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if hide != nil {
			hide(cmd)
		}
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				return err
			}
			return fmt.Errorf("%v: %s", err, lastLine(msg))
		}
		return nil
	}
	u := &Updater{Current: current, ExePath: exePath, Host: host, Run: run, HTTP: NewHTTPClient()}
	u.st.Current = current
	return u
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Paths beside the running exe.
func (u *Updater) newPath() string  { return siblingPath(u.ExePath, ".new.exe") }
func (u *Updater) oldPath() string  { return siblingPath(u.ExePath, ".old.exe") }
func (u *Updater) prevPath() string { return siblingPath(u.ExePath, ".prev.exe") }

func siblingPath(exe, suffix string) string {
	return strings.TrimSuffix(exe, filepath.Ext(exe)) + suffix
}

// Status returns the current state, with CanRollBack read fresh from the disk.
func (u *Updater) Status() Status {
	u.mu.Lock()
	st := u.st
	u.mu.Unlock()
	st.Off = !u.Enabled()
	if u.ExePath != "" {
		_, err := os.Stat(u.oldPath())
		st.CanRollBack = err == nil
	}
	return st
}

func (u *Updater) sshArgs(remoteCmd string) []string {
	// ClearAllForwardings: the host alias may carry LocalForward lines that the tunnels already hold.
	return []string{"-o", "BatchMode=yes", "-o", "ClearAllForwardings=yes", "-o", "ConnectTimeout=15", u.Host(), remoteCmd}
}

// Check reads the latest release and records whether it is newer than this build. A check already running is waited
// for rather than refused, so a click never fails just because the background check is in flight.
func (u *Updater) Check(ctx context.Context) (Status, error) {
	if !u.Enabled() {
		return u.Status(), nil // nothing to ask: Status().Off says so
	}
	u.checkMu.Lock()
	defer u.checkMu.Unlock()
	u.mu.Lock()
	if u.st.Installing {
		u.mu.Unlock()
		return u.Status(), errors.New("an update is being installed")
	}
	u.st.Checking = true
	u.mu.Unlock()

	rel, err := u.fetchLatest(ctx)
	if errors.Is(err, errNotPublished) {
		rel, err = Release{}, nil // nothing published anywhere yet: up to date, not a failure
	}
	skipped := u.skipped()

	u.mu.Lock()
	u.st.Checking = false
	u.st.LastCheck = time.Now()
	if err != nil {
		err = errors.New("update check failed: " + err.Error())
		u.st.Error = err.Error()
	} else {
		u.st.Error = ""
		u.release = rel
		u.st.Latest = rel.Version
		u.st.Notes = rel.Notes
		u.st.Source = rel.Source
		u.st.Skipped = rel.Version != "" && rel.Version == skipped
		u.st.Available = CompareVersions(rel.Version, u.Current) > 0 && !u.st.Skipped
	}
	u.mu.Unlock()
	return u.Status(), err
}

// begin claims the install slot (Installing), refusing while another check or install runs.
func (u *Updater) begin() error {
	if !u.Enabled() {
		return errors.New(OffMessage)
	}
	if u.ExePath == "" {
		return errors.New("updates are off: the app could not find its own exe")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.st.Installing || u.st.Checking {
		return errors.New("an update check or install is already running")
	}
	u.st.Installing = true
	return nil
}

// Prepare downloads the release found by the last Check, checks its SHA-256 and swaps it into place. After it
// returns nil, TunnelControl.exe is the new version and TunnelControl.old.exe is the running one (the earlier
// rollback copy waits as .prev.exe until the new version has started); the caller starts the new exe and quits,
// or calls Revert.
func (u *Updater) Prepare(ctx context.Context) (Release, error) {
	if !u.Enabled() {
		return Release{}, errors.New(OffMessage)
	}
	u.mu.Lock()
	rel, avail := u.release, u.st.Available
	u.mu.Unlock()
	if !avail {
		return rel, errors.New("no newer version to install; check for updates first")
	}
	if err := u.begin(); err != nil {
		return rel, err
	}
	err := u.download(ctx, rel)
	if err == nil {
		err = Swap(u.ExePath, u.newPath(), u.oldPath(), u.prevPath())
	}
	if err != nil {
		u.Failed(err)
	}
	return rel, err
}

// Failed records an install that did not finish.
func (u *Updater) Failed(err error) {
	u.mu.Lock()
	u.st.Installing = false
	u.st.Error = "update failed: " + err.Error()
	u.mu.Unlock()
}

func (u *Updater) download(ctx context.Context, rel Release) error {
	dst := u.newPath()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	var runErr error
	if rel.Source == SourceReleases {
		runErr = u.httpGet(ctx, rel.URL, downloadTimeout, rel.Size, io.MultiWriter(f, h))
		if errors.Is(runErr, errNotPublished) {
			runErr = errors.New("the release file named by latest.json was not found")
		}
	} else if u.Host == nil {
		runErr = errors.New("this build does not update from a server")
	} else {
		runErr = u.Run(ctx, io.MultiWriter(f, h), u.sshArgs("cat "+ReleaseDir+"/TunnelControl.exe")...)
	}
	closeErr := f.Close()
	if runErr == nil {
		runErr = closeErr
	}
	if runErr == nil && rel.Size > 0 {
		if st, err := os.Stat(dst); err != nil || st.Size() != rel.Size {
			runErr = fmt.Errorf("download from %s is the wrong size (expected %d bytes)", rel.Source, rel.Size)
		}
	}
	if runErr == nil {
		if got := hex.EncodeToString(h.Sum(nil)); got != rel.SHA256 {
			runErr = fmt.Errorf("download from %s does not match its SHA-256 (got %s…, expected %s…)", rel.Source, got[:12], rel.SHA256[:12])
		}
	}
	if runErr != nil {
		os.Remove(dst)
		return runErr
	}
	return nil
}

// fetchLatest asks the release page first and the server when the page cannot be reached or has nothing published.
// A release page answer that is there but wrong is an error, never "up to date". errNotPublished means no source
// has anything yet.
func (u *Updater) fetchLatest(ctx context.Context) (Release, error) {
	pageOn, serverOn := u.LatestURL != "" && u.HTTP != nil, u.Host != nil
	if !pageOn && !serverOn {
		return Release{}, errNoSource
	}
	var pageErr error
	if pageOn {
		var buf bytes.Buffer
		pageErr = u.httpGet(ctx, u.LatestURL, latestTimeout, 64<<10, &buf)
		if pageErr == nil {
			rel, err := ParseLatest(buf.Bytes(), u.AssetPrefix)
			if err != nil {
				return Release{}, err
			}
			// A release kept only on the server may be newer: offer the newer one.
			if serverOn {
				if srv, err := u.fetchServer(ctx); err == nil && CompareVersions(srv.Version, rel.Version) > 0 {
					return srv, nil
				}
			}
			return rel, nil
		}
		var bad *badLatest
		if errors.As(pageErr, &bad) {
			return Release{}, pageErr
		}
		if !serverOn {
			return Release{}, pageErr // unreachable, timed out, a server error, or errNotPublished
		}
		// unreachable, timed out, 404 or a server error: ask the server
	}
	rel, err := u.fetchServer(ctx)
	if err != nil && pageErr != nil && !errors.Is(pageErr, errNotPublished) {
		err = fmt.Errorf("%w (release page: %v)", err, pageErr)
	}
	return rel, err
}

func (u *Updater) fetchServer(ctx context.Context) (Release, error) {
	if strings.TrimSpace(u.Host()) == "" {
		return Release{}, errors.New("no default SSH host is set (Tools › Options), so the server cannot be asked")
	}
	var out bytes.Buffer
	if err := u.Run(ctx, &out, u.sshArgs("cat "+ReleaseDir+"/release.json")...); err != nil {
		return Release{}, err
	}
	rel, err := ParseRelease(out.Bytes())
	rel.Source = SourceServer
	return rel, err
}

type redirectRefused struct{ msg string }

func (r *redirectRefused) Error() string { return r.msg }

type badLatest struct{ msg string }

func (b *badLatest) Error() string { return b.msg }

// httpGet fetches url into w, at most limit bytes (more is an error), within timeout.
func (u *Updater) httpGet(ctx context.Context, url string, timeout time.Duration, limit int64, w io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "TunnelControl/"+u.Current)
	resp, err := u.HTTP.Do(req)
	if err != nil {
		var re *redirectRefused
		if errors.As(err, &re) {
			return &badLatest{req.URL.Host + ": " + re.Error()}
		}
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errNotPublished
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answered %d", req.URL.Host, resp.StatusCode)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return &badLatest{fmt.Sprintf("%s sent more than %d bytes", req.URL.Host, limit)}
	}
	return nil
}

// NewHTTPClient follows redirects only to https (GitHub, for one, sends a release asset from its storage host).
func NewHTTPClient() *http.Client {
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return &redirectRefused{"refusing a redirect away from https"}
		}
		if len(via) >= 10 {
			return &redirectRefused{"too many redirects"}
		}
		return nil
	}}
}

// ParseLatest reads and checks the release page's latest.json: the app, version, sha256, size and url must all be
// right, and the url must start with prefix, or it is a failed check.
func ParseLatest(b []byte, prefix string) (Release, error) {
	var l struct {
		App        string `json:"app"`
		Version    string `json:"version"`
		SHA256     string `json:"sha256"`
		Size       int64  `json:"size"`
		URL        string `json:"url"`
		NotesTitle string `json:"notes_title"`
	}
	bad := func(m string) (Release, error) { return Release{}, &badLatest{"latest.json: " + m} }
	if err := json.Unmarshal(b, &l); err != nil {
		return bad("not valid JSON")
	}
	r := Release{Version: strings.TrimSpace(l.Version), SHA256: strings.ToLower(strings.TrimSpace(l.SHA256)),
		Notes: strings.TrimSpace(l.NotesTitle), URL: strings.TrimSpace(l.URL), Size: l.Size, Source: SourceReleases}
	switch {
	case l.App != AppID:
		return bad(fmt.Sprintf("app is %q, not %q", l.App, AppID))
	case !versionRe.MatchString(r.Version):
		return bad(fmt.Sprintf("version %q is not x.y.z", r.Version))
	case !shaRe.MatchString(r.SHA256):
		return bad("sha256 is not 64 hex characters")
	case r.Size < 1<<20 || r.Size > maxAssetSize:
		return bad(fmt.Sprintf("size %d is not believable", r.Size))
	case prefix == "" || !strings.HasPrefix(prefix, "https://"):
		return bad("this build names no https download address for releases")
	case !strings.HasPrefix(r.URL, prefix) || strings.ContainsAny(r.URL[len(prefix):], "?#\\") ||
		strings.Contains(r.URL, ".."):
		return bad("url is not a release download of this app's own releases")
	}
	return r, nil
}

// Swap puts newPath in place of exe and keeps the old exe as oldPath. An existing oldPath (the earlier rollback
// copy) is moved to prevPath, not deleted, so a failed install can give it back. Any failure undoes what was done.
func Swap(exe, newPath, oldPath, prevPath string) error {
	if _, err := os.Stat(newPath); err != nil {
		return fmt.Errorf("new exe missing: %w", err)
	}
	os.Remove(prevPath)
	hadOld := false
	if _, err := os.Stat(oldPath); err == nil {
		if err := os.Rename(oldPath, prevPath); err != nil {
			return fmt.Errorf("cannot move the previous rollback copy aside: %w", err)
		}
		hadOld = true
	}
	restorePrev := func() {
		if hadOld {
			os.Rename(prevPath, oldPath)
		}
	}
	if err := os.Rename(exe, oldPath); err != nil {
		restorePrev()
		return fmt.Errorf("cannot move the running exe aside: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		if back := os.Rename(oldPath, exe); back != nil {
			return fmt.Errorf("cannot move the new exe into place (%v) and cannot restore the old one (%v)", err, back)
		}
		restorePrev()
		return fmt.Errorf("cannot move the new exe into place: %w", err)
	}
	return nil
}

// Exchange swaps exe and oldPath (rollback). If exe has gone (say an antivirus removed it), oldPath is simply
// moved back to exe, so the launch path never ends up empty.
func Exchange(exe, oldPath string) error {
	if _, err := os.Stat(oldPath); err != nil {
		return errors.New("there is no previous version to go back to")
	}
	if _, err := os.Stat(exe); errors.Is(err, os.ErrNotExist) {
		return os.Rename(oldPath, exe)
	}
	tmp := siblingPath(exe, ".swap.exe")
	os.Remove(tmp)
	if err := os.Rename(oldPath, tmp); err != nil {
		return err
	}
	if err := os.Rename(exe, oldPath); err != nil {
		os.Rename(tmp, oldPath)
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(oldPath, exe)
		os.Rename(tmp, oldPath)
		return err
	}
	return nil
}

// Revert undoes a Prepare whose new exe would not start: the new build is deleted, the running version goes back
// to exe, and the earlier rollback copy goes back to .old.exe. The new version is then skipped.
func (u *Updater) Revert(bad string) error {
	err := Restore(u.ExePath, u.oldPath(), u.prevPath())
	if err == nil && bad != "" {
		u.Skip(bad)
	}
	return err
}

// Restore puts oldPath back at exe, dropping whatever is at exe, then prevPath back at oldPath.
func Restore(exe, oldPath, prevPath string) error {
	if _, err := os.Stat(oldPath); err != nil {
		return errors.New("there is no previous version to go back to")
	}
	bad := siblingPath(exe, ".failed.exe")
	os.Remove(bad)
	if _, err := os.Stat(exe); err == nil {
		if err := os.Rename(exe, bad); err != nil {
			return err
		}
	}
	if err := os.Rename(oldPath, exe); err != nil {
		os.Rename(bad, exe)
		return err
	}
	os.Remove(bad) // fails while that exe is still running; CleanStale gets it next time
	if _, err := os.Stat(prevPath); err == nil {
		os.Rename(prevPath, oldPath)
	}
	return nil
}

// RollBack swaps the running exe with the kept previous one and skips the version being left. The caller restarts,
// or calls RollBackFailed if that fails.
func (u *Updater) RollBack() error {
	if err := u.begin(); err != nil {
		return err
	}
	if err := Exchange(u.ExePath, u.oldPath()); err != nil {
		u.Failed(err)
		return err
	}
	u.Skip(u.Current)
	return nil
}

// RollBackFailed swaps back after a rollback whose restart failed.
func (u *Updater) RollBackFailed(err error) {
	Exchange(u.ExePath, u.oldPath())
	u.Skip("")
	u.Failed(err)
}

// Skip records a version not to offer again (rolled back from, or failed to start); "" clears it. A newer
// release is offered as usual.
func (u *Updater) Skip(version string) {
	if u.SkipFile == "" {
		return
	}
	if version == "" {
		os.Remove(u.SkipFile)
		return
	}
	os.WriteFile(u.SkipFile, []byte(version+"\n"), 0o600)
}

func (u *Updater) skipped() string {
	if u.SkipFile == "" {
		return ""
	}
	b, _ := os.ReadFile(u.SkipFile)
	return strings.TrimSpace(string(b))
}

// CleanStale removes leftovers from an earlier run: a half-finished download, swap or failed copy.
func (u *Updater) CleanStale() {
	if u.ExePath == "" {
		return
	}
	for _, s := range []string{".new.exe", ".swap.exe", ".failed.exe"} {
		os.Remove(siblingPath(u.ExePath, s))
	}
}

// Settled drops the earlier rollback copy kept during the last install, once this version has run for a while.
func (u *Updater) Settled() {
	if u.ExePath != "" {
		os.Remove(u.prevPath())
	}
}

var (
	versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ParseRelease reads and checks release.json.
func ParseRelease(b []byte) (Release, error) {
	var r Release
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("release.json is not valid JSON: %w", err)
	}
	r.Version = strings.TrimSpace(r.Version)
	r.SHA256 = strings.ToLower(strings.TrimSpace(r.SHA256))
	r.Notes = strings.TrimSpace(r.Notes)
	if !versionRe.MatchString(r.Version) {
		return r, fmt.Errorf("release.json version %q is not x.y.z", r.Version)
	}
	if !shaRe.MatchString(r.SHA256) {
		return r, errors.New("release.json sha256 is not 64 hex characters")
	}
	return r, nil
}

// CompareVersions compares x.y.z versions: -1, 0 or 1. A version that does not parse (such as "dev") is older than
// any that does.
func CompareVersions(a, b string) int {
	pa, okA := parse(a)
	pb, okB := parse(b)
	switch {
	case !okA && !okB:
		return 0
	case !okA:
		return -1
	case !okB:
		return 1
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if !versionRe.MatchString(v) {
		return out, false
	}
	for i, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
