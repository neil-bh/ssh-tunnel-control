# Using Tunnel Control

The screenshots on this page show the app's own page with demo tunnels (see
[how they were made](#about-the-screenshots)).

## Your first tunnel

1. Make sure `ssh my-server true` works from a terminal without a password prompt, and install the app:
   [INSTALL.md](INSTALL.md).
2. **File › Add tunnel…**: give it a name, the host alias (`my-server`) and a forward, say local port `8080` to
   remote port `8080`. Tick *Start when the app opens* if you want it always on.

   <img src="images/screenshots/add-tunnel.png" alt="The Add tunnel dialog: fields for name, group and SSH host, a Start when the app opens tick box, and a forwards table with name, local port, remote port, optional Rojo project and an on switch" width="720">

3. **Start** the tunnel and open `http://127.0.0.1:8080` as if the service were on your PC. The card shows the
   traffic and the check result.

If your ssh config already has a `LocalForward` for the same port, the app refuses to start the tunnel and names
the line to remove: ssh would otherwise take the port first.

## The Tunnels page

One section per group, a card per tunnel with its forwards, state, latency, traffic, connections and check
history. Add, edit, delete, start, stop and test.

<img src="images/screenshots/tunnels-all-states.png" alt="The Tunnels page with four demo tunnels in two groups: two connected with live traffic and green check marks, one whose server cannot be reached, shown in red with the ssh error and a retry countdown, and one stopped" width="880">

A tunnel that drops is shown in red with ssh's own message and the time until the next try. A stopped tunnel is
grey and has a Start button.

## The Logs page

The app's log, filterable by text and level, with recent events.

<img src="images/screenshots/logs.png" alt="The Logs page: a filter box, a level list and the app's log, with connection attempts in white, tunnel up lines in green and ssh failures in red" width="880">

## Options and start-up

**Tools › Options:** theme (system, light or dark), check interval (5 to 600 seconds), the default SSH host for
new tunnels, and what closing and minimising do. **Tools › Start with Windows** starts it in the tray at log-on.

<img src="images/screenshots/options.png" alt="The Options dialog: appearance (system, light or dark), check interval in seconds, default SSH host, and tick boxes for closing to the tray, minimising to the tray and starting in the tray" width="720">

## The tray

Left click shows or hides the window; the menu starts and stops everything and quits. The tray icon carries a
status dot: green when every forward is healthy, amber, red or grey otherwise.

## Where things are kept

| Where | What |
|---|---|
| `%LOCALAPPDATA%\TunnelControl\tunnels.json` | Your tunnels (edit them in the app) |
| `%LOCALAPPDATA%\TunnelControl\settings.json` | Preferences |
| `%LOCALAPPDATA%\TunnelControl\tunnel-go.log` | The app's log; `ssh-<tunnel>.log` holds each tunnel's ssh messages |

## Command-line flags

`TunnelControl.exe [-hidden] [-ssh-exe <path>] [-state-dir <path>] [-portable] [-force]
[-uninstall [-quiet] [-purge]]`.

## A tunnel will not start

First check that `ssh <host alias> true` works from a terminal without a password prompt, then look at the Logs
page and `%LOCALAPPDATA%\TunnelControl\ssh-<tunnel>.log`. More help: [SUPPORT.md](../SUPPORT.md). What the app
cannot do today: [LIMITS.md](LIMITS.md).

## About the screenshots

They are real captures of the app's page (`frontend/index.html`) in its dark theme, driven by the app's own
tunnel monitor on Linux with made-up tunnels. A small script stood in for ssh and echoed test traffic, so the
states, counters and log lines are what the app really produced. The Windows window frame, the menu bar
(File, View, Tools, Help) and the tray icon are native Windows parts and are not in these pictures.
