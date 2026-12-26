<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
  <img src="docs/images/banner-light.svg" alt="Tunnel Control: a green tunnel arch with a blue dot inside, and the words Keep your SSH tunnels up, checked and in view" width="880">
</picture>

**A Windows tray app that keeps your SSH port forwards running, checks that each one really works, and shows you
their traffic at a glance.**

**[Get started in five minutes](#quick-start)**

[Docs](#documentation) &nbsp;|&nbsp;
[Install](docs/INSTALL.md) &nbsp;|&nbsp;
[Make it yours](#make-it-yours) &nbsp;|&nbsp;
[Limits](docs/LIMITS.md) &nbsp;|&nbsp;
[Contribute](#contributing) &nbsp;|&nbsp;
[Sponsor](https://github.com/sponsors/neil-bh)

</div>

You reach a dev server, a database or a dashboard on a server through an SSH port forward, and it dies quietly
when the Wi-Fi blinks or the laptop sleeps. Tunnel Control is for anyone on Windows who wants those forwards kept
up, checked and in view.

<img src="docs/images/screenshots/tunnels.png" alt="The Tunnels page in the dark theme with demo tunnels: totals for tunnels connected, forwards healthy and traffic now, then a card per tunnel. Two tunnels are connected with live traffic, sent and received counts and green check marks; a third cannot reach its server and shows the ssh error and a retry countdown" width="880">

*The app's own page with demo tunnels. More pictures, and how they were made: [docs/USAGE.md](docs/USAGE.md).*

## What it does

- **Shows every tunnel.** One card per SSH connection, with its forwards, state, traffic and connections.
- **Brings tunnels back.** They can start with the app, and reconnect by themselves when the link drops.
- **Checks each forward** through the tunnel, so "up" means it really carries a connection.
- **Counts real traffic.** The app relays each connection, so the numbers and animations are measured.
- **Stays out of the way.** It lives in the system tray with one status dot for everything.
- **Installs like a normal Windows app.** Per user, no administrator, and it updates when you click *Update*.

It is version 0.1.0: Windows only, unsigned builds, and SSH key or agent sign-in only. See
[docs/LIMITS.md](docs/LIMITS.md).

## Quick start

1. Put your server in `%USERPROFILE%\.ssh\config` with a key, and check it from a terminal:

   ```
   ssh my-server true
   ```

   It must succeed without asking for a password.
2. Download `TunnelControl-<version>.exe` from the
   [Releases page](https://github.com/neil-bh/tunnel-control-core/releases) and run it. It installs itself.
3. **File › Add tunnel…**: a name, the host alias (`my-server`) and a forward, say local port `8080` to remote
   port `8080`.
4. **Start** the tunnel and open `http://127.0.0.1:8080` as if the service were on your PC.

The full steps, the download check for unsigned builds, updates and building from source are in
[docs/INSTALL.md](docs/INSTALL.md).

## Make it yours

This repository is the **core**: the whole product, with nothing in it that belongs to one person or one machine.
Your name on the build, your update address and the tunnels a new install starts with can live in a small private
repository on top of it, an **overlay**, which pins a core version and builds the two together. You never need to
fork the core just to customise it, and you can still send improvements back: general changes come here as pull
requests while your overlay stays private. [docs/OVERLAY.md](docs/OVERLAY.md) explains how that works, shows what
the maintainer's own overlay contains, and starts yours with a short build script.

## Documentation

| Page | What it answers |
|---|---|
| [docs/INSTALL.md](docs/INSTALL.md) | How do I set up SSH, install, check the download, update, uninstall or build from source? |
| [docs/USAGE.md](docs/USAGE.md) | How do I add a tunnel, read the pages, change options, and where are my files and the flags? |
| [docs/HOW-IT-WORKS.md](docs/HOW-IT-WORKS.md) | What problem does it solve, and how do the relay, the checks and ssh fit together? |
| [docs/LIMITS.md](docs/LIMITS.md) | What can it not do today, and what may come later? |
| [docs/BRANDING.md](docs/BRANDING.md) | What does each `build/brand.json` field do, and how do I build with my own? |
| [docs/OVERLAY.md](docs/OVERLAY.md) | How do I keep my own settings in a private overlay and still contribute to the core? |
| [CHANGELOG.md](CHANGELOG.md) | What changed in each version? |

## Contributing

Help is welcome, whatever its size. You do not need to ask before fixing something small. The gate is one command:

```bash
tools/check      # notices, go vet for Windows, the tests with -race
```

Start with [CONTRIBUTING.md](CONTRIBUTING.md), which lists where help is wanted; please follow the
[Code of Conduct](CODE_OF_CONDUCT.md). Questions go to [SUPPORT.md](SUPPORT.md) and Discussions, security reports
to [SECURITY.md](SECURITY.md).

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
