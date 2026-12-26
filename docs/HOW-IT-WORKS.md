# How Tunnel Control works

## The problem it solves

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

## The parts

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/how-it-works-dark.svg">
  <img src="images/how-it-works-light.svg" alt="Three steps: your tools on this PC connect to a local port on 127.0.0.1; Tunnel Control owns those ports, relays and counts the traffic, checks each forward and reconnects; your server is reached over SSH, one ssh -L connection per tunnel, with your own key and ssh config" width="880">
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

## The same picture, with the ports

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

## Where the code is

The tunnel supervisor, relay, checks and updater are plain Go in `internal/`. The window is one page,
`frontend/index.html`, shown in a WebView2 window by Wails 3; the tray and installer are Windows code. What the
app cannot do yet is in [LIMITS.md](LIMITS.md).

## Credit

The feature set (groups, per-tunnel start and stop, latency, traffic, test connection, themes) was inspired by
[loris-tunnel-app](https://github.com/RangerWolf/loris-tunnel-app); no code was taken from it.
