# Installing Tunnel Control

The app is **Windows only** (Windows 10 or 11, with the Microsoft Edge WebView2 runtime, which Windows 11 has).

## Before you install: SSH must work from a terminal

On Windows the OpenSSH client is built in (Settings › System › Optional features › OpenSSH Client). Put the server
in `%USERPROFILE%\.ssh\config` and use a key:

```
Host my-server
    HostName server.example.com
    User you
    IdentityFile ~/.ssh/id_ed25519
```

`ssh my-server true` must succeed without asking for a password (the app runs ssh with `BatchMode=yes`).

## Install

Download `TunnelControl-<version>.exe` from the
[Releases page](https://github.com/neil-bh/tunnel-control-core/releases) and run it. If no release is listed yet,
build it from source (below).

The exe is its own installer. It copies itself to `%LOCALAPPDATA%\Programs\Tunnel Control\`, adds a Start menu
entry and an entry in Settings › Apps › Installed apps, and starts from there. It installs per user, so it needs no
administrator. `-portable` runs a copy from where it is without installing. An older copy never replaces a newer
installed one (by the Installed apps entry or the installed exe's own version): it says so and starts the installed
version; `-force` replaces it anyway.

## Check the download

Builds are **unsigned**: SmartScreen may say "Windows protected your PC" (*More info*, then *Run anyway*), and
antivirus software may prompt. Before running a download, check that it is the file that was published:

```powershell
Get-FileHash .\TunnelControl-<version>.exe -Algorithm SHA256
```

The result must match the SHA-256 in the release notes. That shows the download is intact and the one listed; it
is not a signature. Third-party licences are in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md), also attached
to each release.

## Uninstall

Uninstall from Installed apps (it has an Uninstall button), or run `TunnelControl.exe -uninstall` (add `-purge` to
remove your tunnels and settings too).

## Updates

Shortly after start and every six hours, the app reads this repository's `releases/latest.json` (see
[releases/](../releases/README.md)). When a newer version is there it shows a banner; nothing installs until you
click *Update*. It downloads only from this repository's releases, checks the size and SHA-256, keeps the previous
version, and restarts into the new one. If the new version will not start, it goes back by itself; *Help › Roll
back* does it by hand.

## Or build it from source

On Linux or anywhere else with Go (version in `go.mod`), Node.js and the Wails 3 command line:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
bash scripts/build-windows.sh      # runs the tests, then writes build/TunnelControl.exe
```

To put your own name, update address or first-run tunnels on a build, see [BRANDING.md](BRANDING.md) and
[OVERLAY.md](OVERLAY.md).

Next: [add your first tunnel](USAGE.md).
