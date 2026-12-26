<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
  <img src="docs/images/banner-light.svg" alt="Tunnel Control: a green tunnel arch with a blue dot inside, and the words Keep your SSH tunnels up, checked and in view" width="880">
</picture>

**A Windows tray app that keeps your SSH port forwards running, checks that each one really works, and shows you
their traffic at a glance.**

**[Get started in five minutes](#quick-start)**

[How it works](#how-it-works) &nbsp;|&nbsp;
[Install](#install) &nbsp;|&nbsp;
[Make it yours](#make-it-yours) &nbsp;|&nbsp;
[Limits](#honest-limits) &nbsp;|&nbsp;
[Contribute](#contributing-and-community) &nbsp;|&nbsp;
[Sponsor](https://github.com/sponsors/neil-bh)

</div>

## What it is, and why it exists

You reach something on a server through an SSH port forward: a dev server, a database, a dashboard, a game
engine's live-sync server. The forward lives in a terminal window or a `LocalForward` line, and when the Wi-Fi
blinks or the laptop sleeps, **it dies quietly**. You find out when your tool stops working, then hunt for which
window held which port.

Tunnel Control makes those forwards something you can see and trust:

| | |
|---|---|
| **Tunnels you can see** | Each tunnel is one SSH connection carrying one or more forwards, shown as a card with its state, traffic, connections and checks. Group them as you like. |
| **Back by itself** | Tunnels can start when the app opens, and reconnect with a back-off when the link drops. |
| **Checked, not assumed** | Every forward is checked through the tunnel. A Rojo dev server gets an HTTP check that also says when the *wrong* project answers; other forwards get a connection check. |
| **Real traffic** | The app owns the local ports and relays each connection, so it counts bytes and connections per forward. Every animation is drawn from that data. |
| **Out of the way** | It lives in the system tray, with a status dot: green when every forward is healthy, amber, red or grey otherwise. |
| **A normal Windows app** | It installs itself per user (no administrator), appears in Installed apps with an Uninstall button, and updates itself when you click *Update*. |

**An honest note.** Tunnel Control is at version 0.1.0. It is Windows only today, its builds are unsigned, and it
needs SSH key (or agent) authentication. See [Honest limits](#honest-limits).

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/how-it-works-dark.svg">
  <img src="docs/images/how-it-works-light.svg" alt="Three steps: your tools on this PC connect to a local port on 127.0.0.1; Tunnel Control owns those ports, relays and counts the traffic, checks each forward and reconnects; your server is reached over SSH, one ssh -L connection per tunnel, with your own key and ssh config" width="880">
</picture>

- A **forward** is a local port on 127.0.0.1 plus the port it reaches on the server.
- A **tunnel** runs `ssh -N` to a host alias from your own `~/.ssh/config`, with one `-L` per forward. ssh is the
  OpenSSH client that ships with Windows; Tunnel Control never sees your keys.
- The app listens on each forward's local port and relays every connection to ssh through an internal port. That
  is how it counts traffic and connections, and how it can tell a dead forward from an idle one.
- **Checks:** a forward with an expected Rojo project name gets an HTTP check of Rojo's own page, which must name
  that project; a plain forward is checked by connecting through the tunnel. *Test connection* also times the SSH
  login itself.
- Everything is local: no account, no cloud service, no listener beyond 127.0.0.1.

<details>
<summary>The same picture, with the ports</summary>

```
 This PC (Windows)                                             Server
 +------------------------------------------------+           +---------------------------+
 | browser / Studio / db client                   |           |                           |
 |        |  127.0.0.1:8080                       |           |                           |
 |        v                                       |   ssh -L  |                           |
 | Tunnel Control: listens on 8080, counts bytes, | --------> | sshd --> 127.0.0.1:8080   |
 |   relays to ssh on an internal port, checks    | (port 22) |          (your service)   |
 +------------------------------------------------+           +---------------------------+
```

</details>

## Make it yours

This repository is the **core**: the whole product, with nothing in it that belongs to one person or one machine.
Your name on the build, your update address and the tunnels a new install starts with can live in a small private
repository on top of it, an **overlay**, which pins a core version and builds the two together. You never need to
fork the core just to customise it, and you can still send improvements back: general changes come here as pull
requests while your overlay stays private. [docs/OVERLAY.md](docs/OVERLAY.md) explains how that works, shows what
the maintainer's own overlay contains, and starts yours with a short build script.

## Quick start

1. **SSH works from a terminal.** On Windows the OpenSSH client is built in (Settings › System › Optional
   features › OpenSSH Client). Put the server in `%USERPROFILE%\.ssh\config` and use a key:

   ```
   Host my-server
       HostName server.example.com
       User you
       IdentityFile ~/.ssh/id_ed25519
   ```

   `ssh my-server true` must succeed without asking for a password (the app runs ssh with `BatchMode=yes`).
2. **Install the app** (below) and start it.
3. **File › Add tunnel…**: give it a name, the host alias (`my-server`) and a forward, say local port `8080` to
   remote port `8080`. Tick *Start when the app opens* if you want it always on.
4. **Start** the tunnel and open `http://127.0.0.1:8080` as if the service were on your PC. The card shows the
   traffic and the check result.

If your ssh config already has a `LocalForward` for the same port, the app refuses to start the tunnel and names
the line to remove: ssh would otherwise take the port first.

## Install

The app is **Windows only** (Windows 10 or 11, with the Microsoft Edge WebView2 runtime, which Windows 11 has).
Download `TunnelControl-<version>.exe` from the
[Releases page](https://github.com/neil-bh/tunnel-control-core/releases) and run it. If no release is listed yet,
build it from source (below).

The exe is its own installer. It copies itself to `%LOCALAPPDATA%\Programs\Tunnel Control\`, adds a Start menu
entry and an entry in Settings › Apps › Installed apps, and starts from there. Uninstall from Installed apps, or
run `TunnelControl.exe -uninstall` (add `-purge` to remove your tunnels and settings too). `-portable` runs a copy
from where it is without installing. An older copy never replaces a newer installed one (by the Installed apps entry
or the installed exe's own version): it says so and starts the installed version; `-force` replaces it anyway.

Builds are **unsigned**: SmartScreen may say "Windows protected your PC" (*More info*, then *Run anyway*), and
antivirus software may prompt. Before running a download, check that it is the file that was published:

```powershell
Get-FileHash .\TunnelControl-<version>.exe -Algorithm SHA256
```

The result must match the SHA-256 in the release notes. That shows the download is intact and the one listed; it
is not a signature. Third-party licences are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md), also attached
to each release.

### Updates

Shortly after start and every six hours, the app reads this repository's `releases/latest.json` (see
[releases/](releases/README.md)). When a newer version is there it shows a banner; nothing installs until you click
*Update*. It downloads only from this repository's releases, checks the size and SHA-256, keeps the previous
version, and restarts into the new one. If the new version will not start, it goes back by itself; *Help › Roll
back* does it by hand.

### Or build it from source

On Linux or anywhere else with Go (version in `go.mod`), Node.js and the Wails 3 command line:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
bash scripts/build-windows.sh      # runs the tests, then writes build/TunnelControl.exe
```

## Using it

- **Tunnels page:** one section per group, a card per tunnel with its forwards, state, latency, traffic,
  connections and check history. Add, edit, delete, start, stop and test.
- **Logs page:** the app's log, filterable by text and level, with recent events.
- **Tools › Options:** theme (system, light or dark), check interval (5 to 600 seconds), the default SSH host for
  new tunnels, and what closing and minimising do. **Tools › Start with Windows** starts it in the tray at log-on.
- **Tray:** left click shows or hides the window; the menu starts and stops everything and quits.

| Where | What |
|---|---|
| `%LOCALAPPDATA%\TunnelControl\tunnels.json` | Your tunnels (edit them in the app) |
| `%LOCALAPPDATA%\TunnelControl\settings.json` | Preferences |
| `%LOCALAPPDATA%\TunnelControl\tunnel-go.log` | The app's log; `ssh-<tunnel>.log` holds each tunnel's ssh messages |

Command-line flags: `TunnelControl.exe [-hidden] [-ssh-exe <path>] [-state-dir <path>] [-portable] [-force]
[-uninstall [-quiet] [-purge]]`.

## Honest limits

- **Windows only** today. The tunnel supervisor, relay, checks and updater are plain Go in `internal/`; the window
  and tray are what would need a second home.
- **Local forwards only** (`ssh -L`). No remote (`-R`) or dynamic (`-D`, SOCKS) forwards yet.
- **Key or agent authentication only.** ssh runs with `BatchMode=yes`, so a password or a host-key question makes
  the tunnel fail instead of waiting for you. Connect once from a terminal first.
- **Unsigned builds.** The update check is only as trustworthy as this repository and its releases.
- **The HTTP check knows Rojo.** Other services get a connection check, which proves the tunnel carries a
  connection, not that the service behind it is well.
- **Loopback only.** Every forward listens on 127.0.0.1 (and ::1). That is deliberate: other machines on your
  network cannot use your tunnels.

## Shipping your own build

Settings fixed at build time live in [`build/brand.json`](build/brand.json). Every field may be left empty.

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

A build of your own would otherwise be offered this repository's releases as updates: set `updateManifestURL` and
`updateAssetPrefix` to your own, or make both empty (with `serverUpdates` false, the app then shows "Updates are
off in this build" and never checks). The report sends `{"app": "tunnel", "version", "path", "installed": true}` as
JSON. On one computer, the environment variable `TUNNELCONTROL_REPORT_URL=off` turns it off, and an https address
replaces the build's `reportURL` (without the headers, if it is another host); it cannot turn on a report the build
does not have. See [SECURITY.md](SECURITY.md).

A branded `brand.json` builds as it is: `scripts/build-windows.sh` runs the behaviour tests, and only `tools/check`
(with `TC_CORE_BRAND=1`) also checks that the committed file is the neutral core one.

The pictures are `internal/brand/` (the app icon), `frontend/emblem-*.png` (the publisher's mark in the status bar
and About) and `build/appicon.png`. The Windows icon, `build/windows/icon.ico`, is generated from `appicon.png`
only when it is missing. A build also needs the newest entry in `CHANGELOG.json` to match `VERSION`.

## Status and roadmap

Version 0.1.0. The file formats, flags and `brand.json` fields may still change before 1.0. Changes are listed in
[CHANGELOG.md](CHANGELOG.md).

Possible later work, not promised, and all of it open to contributors:

- signed builds;
- macOS and Linux versions;
- remote and dynamic forwards;
- more health checks (a plain HTTP status check, for one).

## Contributing and community

Help is welcome, whatever its size. You do not need to ask before fixing something small.

| Area | What would help |
|---|---|
| **Another desktop** | The supervisor, relay and checks are platform-neutral Go; the window, tray and installer need a macOS or Linux home. |
| **More checks** | A plain HTTP status check, or one you need, each with a test in `internal/monitor`. |
| **Docs** | Clearer setup steps, or a fix for anything that confused you. |
| **Testing** | Windows 10 as well as 11, other SSH servers, unusual ssh configs. A report that says "it works" is useful too. |

```bash
tools/check      # the gate: notices, go vet for Windows, the tests with -race
```

Start with [CONTRIBUTING.md](CONTRIBUTING.md); please follow the [Code of Conduct](CODE_OF_CONDUCT.md). Questions
go to [SUPPORT.md](SUPPORT.md) and Discussions, security reports to [SECURITY.md](SECURITY.md).

The feature set (groups, per-tunnel start and stop, latency, traffic, test connection, themes) was inspired by
[loris-tunnel-app](https://github.com/RangerWolf/loris-tunnel-app); no code was taken from it.

## Support the project

Tunnel Control is free and open source. If it saves you time, you can
[sponsor the project](https://github.com/sponsors/neil-bh) with the **Sponsor** button at the top of the page.
Sponsoring is optional and changes nothing about what you can use. A star, a bug report or a kind word in
Discussions helps as well.

## Licence

MIT: see [LICENSE](LICENSE). Third-party licences are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
&copy; Tunnel Control contributors. Maintained by One Development.
Tunnel Control is not affiliated with, endorsed by or sponsored by Microsoft, Roblox, the Rojo project or the
OpenSSH project; those names are used only to describe what it works with, and belong to their owners.
