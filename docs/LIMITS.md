# Limits, status and roadmap

**An honest note.** Tunnel Control is at version 0.1.0. It is Windows only today, its builds are unsigned, and it
needs SSH key (or agent) authentication.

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

## Status and roadmap

Version 0.1.0. The file formats, flags and `brand.json` fields may still change before 1.0. Changes are listed in
[CHANGELOG.md](../CHANGELOG.md).

Possible later work, not promised, and all of it open to contributors:

- signed builds;
- macOS and Linux versions;
- remote and dynamic forwards;
- more health checks (a plain HTTP status check, for one).

To help with any of these, start with [CONTRIBUTING.md](../CONTRIBUTING.md).
