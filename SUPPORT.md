# Getting help

- **A question or an idea:** start a thread in this repository's [Discussions](https://github.com/neil-bh/tunnel-control-core/discussions).
- **Installing or using it:** the [README](README.md) has the quick start; [docs/INSTALL.md](docs/INSTALL.md) and
  [docs/USAGE.md](docs/USAGE.md) have the full steps and where everything is kept.
- **A tunnel will not start:** first check that `ssh <host alias> true` works from a terminal without a
  password prompt, then look at the Logs page and `%LOCALAPPDATA%\TunnelControl\ssh-<tunnel>.log`. A
  `LocalForward` for the same port in your ssh config is the most common cause, and the app names it.
- **Something does not work:** open a [bug report](https://github.com/neil-bh/tunnel-control-core/issues/new/choose).
- **A security problem:** do not open a public issue; follow [SECURITY.md](SECURITY.md).

Please leave out private hostnames, IP addresses, user names, keys and tokens.

This is a small project looked after in spare time. Answers may take a few days; a clear report with the version
(Help › About) and the exact steps gets the quickest one.
