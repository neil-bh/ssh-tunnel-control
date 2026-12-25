# Security

## What Tunnel Control does on your computer

- It runs the Windows OpenSSH client (`ssh.exe`) with your own `~/.ssh/config` and keys. It never reads, stores or
  sends a key or a password; ssh runs with `BatchMode=yes`, so it never prompts either.
- It listens on each forward's local port on **127.0.0.1 and ::1 only**, and on one internal loopback port per
  forward that ssh's `-L` binds. Nothing listens on a network interface.
- A host alias is checked before it is used: it cannot start with `-` or `.`, so it can never be read by ssh as
  an option (such as `-oProxyCommand=…`). A hand-edited `tunnels.json` gets the same check, and the app refuses
  to start with an invalid tunnel.
- It keeps your tunnels, settings and logs in `%LOCALAPPDATA%\TunnelControl\`. Logs hold host aliases, port
  numbers and ssh's own messages; look before you share one.

## Updates of the app

The app reads this repository's `releases/latest.json` (a request to `raw.githubusercontent.com` shortly after
start and every six hours). When you press *Update*, it downloads the build named there, **only** from this
repository's release downloads (the prefix is fixed when the app is built), over https, and checks its exact size
and SHA-256 before anything is swapped in. Builds are unsigned: the check is only as trustworthy as the repository.
To switch it off, build with `updateManifestURL` and `updateAssetPrefix` empty in `build/brand.json` (and
`serverUpdates` false): the app then makes no update requests at all and says "Updates are off in this build".

A build made with `serverUpdates` also reads `release.json` and the exe from the default SSH host over ssh, and
checks the SHA-256 the same way. Anyone who can write to that folder on the server can offer you a build.

## The optional report

The core build sends nothing anywhere except the update check. A build made with a `reportURL` tells that https
address which version is installed and where (`{"app": "tunnel", "version", "path", "installed": true}`), with the
headers in `reportHeaders`. It is sent only by the installed copy, over https, without following redirects, and
never for a development build.

The environment variable `TUNNELCONTROL_REPORT_URL` can only narrow this, on one computer:

- `off` turns the report off.
- An https address replaces the build's `reportURL`, **only when the build has one**. In a build without a
  `reportURL`, the core build included, the variable is ignored and nothing is sent.
- When that address is on another host than the build's `reportURL` (host and port compared), the `reportHeaders`
  are left out, so they only ever go to the host they were made for.

## Limits to know about

- Any program on your PC can connect to a forward's local port, as it could to a `LocalForward` of your own:
  loopback is not a per-program boundary.
- The internal ports ssh binds are loopback ports too; a local program that finds one bypasses the app's
  counting, not any security check.
- Self-install and uninstall run hidden PowerShell and `taskkill` to make shortcuts and stop earlier copies, and
  write only under `HKCU` and your own folders. No step needs an administrator.

## Reporting a vulnerability

Please report privately, through a
[GitHub security advisory](https://github.com/neil-bh/tunnel-control-core/security/advisories/new) on this repository (Security tab, "Report a
vulnerability"). Do not open a public issue for it. Say which version (Help › About) and how to reproduce it.

Only the newest release is supported with fixes while the project is below 1.0. This is a small project looked
after in spare time: expect a first answer within about a week. Anything that lets another machine use a tunnel,
runs a command through a host alias or a tunnel file, or installs a build that did not come from this repository's
releases is treated as the most serious kind.

For everything that is not a vulnerability, see [SUPPORT.md](SUPPORT.md).
