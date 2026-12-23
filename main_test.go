package main

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	buildcfg "tunnelcontrol/build"
	"tunnelcontrol/internal/updater"
)

// The committed Windows manifest carries the default identity; scripts/manifest.js swaps in brand.json's at build time.
func TestWindowsManifestIdentity(t *testing.T) {
	b, err := os.ReadFile("build/windows/wails.exe.manifest")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<assemblyIdentity\b[^>]*?\sname="([^"]*)"`).FindSubmatch(b)
	if m == nil || string(m[1]) != buildcfg.DefaultInstanceID {
		t.Fatalf("manifest identity %q, want %q", m, buildcfg.DefaultInstanceID)
	}
}

// releases/latest.json, once tools/release has written one, must pass the app's own checks against this build's
// download prefix: installed apps act on it.
func TestCommittedManifest(t *testing.T) {
	b, err := os.ReadFile("releases/latest.json")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("no release published yet")
	}
	if err != nil {
		t.Fatal(err)
	}
	rel, err := updater.ParseLatest(b, buildcfg.Current.UpdateAssetPrefix)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := os.ReadFile("VERSION")
	if rel.Version != strings.TrimSpace(string(v)) {
		t.Fatalf("latest.json is %s, VERSION is %s", rel.Version, v)
	}
}

func TestCheckResultWording(t *testing.T) {
	if got := checkResult(updater.Status{Current: "0.1.0"}, nil); got != "Tunnel Control is up to date (version 0.1.0)" {
		t.Fatal(got)
	}
	got := checkResult(updater.Status{Current: "0.1.0", Latest: "0.2.0", Available: true, Source: updater.SourceReleases}, nil)
	if !strings.Contains(got, "0.2.0") || !strings.Contains(got, "the release page") {
		t.Fatal(got)
	}
	off := updater.Status{Current: "0.1.0", Off: true}
	if got := checkResult(off, nil); got != "Updates are off in this build" {
		t.Fatal(got)
	}
	if got := updateWord(off); got != "Updates are off in this build" {
		t.Fatal(got)
	}
}
