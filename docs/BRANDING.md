# Shipping your own build

This page lists every build setting. To keep your settings in a private repository of your own and build them on
top of a pinned core version, follow [OVERLAY.md](OVERLAY.md).

## The settings in `build/brand.json`

Settings fixed at build time live in [`build/brand.json`](../build/brand.json). Every field may be left empty.

| Field | Use |
|---|---|
| `publisher` | Shown in Installed apps, the exe's details, the status bar and About |
| `startMenuFolder` | Start menu folder; empty puts the shortcut at the top level |
| `appID` | The Installed apps (uninstall) key; default `TunnelControl` |
| `instanceID` | The single-instance lock and the Windows manifest identity (letters, digits, `.`, `-`, `_`) |
| `updateManifestURL` | A `latest.json` for published builds; default: this repository's. Empty: no release page is asked |
| `updateAssetPrefix` | Every download URL in that manifest must start with this; set both or neither |
| `serverUpdates` | `true` also reads `release.json` and the exe over ssh from the default SSH host, in `~/.local/share/tunnel-control/release/` (copy `build/release/` there after a build); its release wins when it is newer |
| `defaultSSHHost` | Pre-filled host alias for new tunnels |
| `seedTunnels` | The tunnel list a first run starts with, in the `tunnels.json` format; default none |
| `reportURL` | If set (https), told which version is installed, shortly after start and every six hours |
| `reportHeaders` | Headers sent with that report |

## Updates and the install report

A build of your own would otherwise be offered this repository's releases as updates: set `updateManifestURL` and
`updateAssetPrefix` to your own, or make both empty (with `serverUpdates` false, the app then shows "Updates are
off in this build" and never checks). The report sends `{"app": "tunnel", "version", "path", "installed": true}` as
JSON. On one computer, the environment variable `TUNNELCONTROL_REPORT_URL=off` turns it off, and an https address
replaces the build's `reportURL` (without the headers, if it is another host); it cannot turn on a report the build
does not have. See [SECURITY.md](../SECURITY.md).

## Building with a changed `brand.json`

`scripts/build-windows.sh` runs the behaviour tests and then builds. Two things to know:

- **Remove or replace `releases/latest.json` first** if you changed `updateAssetPrefix` or `VERSION`. That file
  describes this repository's public release, and the test `TestCommittedManifest` compares it with the build's
  update prefix and `VERSION`, so the build stops while the two disagree. With the file gone the test is skipped.
  The build script in [OVERLAY.md](OVERLAY.md) does this for you.
- The tests that check the committed `brand.json` is the neutral core one run only in `tools/check` (which sets
  `TC_CORE_BRAND=1`), not in `scripts/build-windows.sh`. So `tools/check` is expected to fail on a branded copy;
  it is the gate for changes to the core.

## Pictures and version

The pictures are `internal/brand/` (the app icon), `frontend/emblem-*.png` (the publisher's mark in the status bar
and About) and `build/appicon.png`. The Windows icon, `build/windows/icon.ico`, is generated from `appicon.png`
only when it is missing. A build also needs the newest entry in `CHANGELOG.json` to match `VERSION`.
