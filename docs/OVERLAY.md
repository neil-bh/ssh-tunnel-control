# Customising Tunnel Control with an overlay

Tunnel Control is published as a **core**: this repository. It is the whole product, and it holds nothing that
belongs to one person or one machine. Everything that is yours (your name on the build, your update address, the
tunnels a new install starts with) can live in a second, private repository that sits on top of the core: an
**overlay**. You never have to fork the core or edit its files to make it yours.

You do not need one to use Tunnel Control: download the release, add your tunnels in the app, and you are done. An
overlay pays off when you want a build of your own (for yourself, a team or an organisation) that is in version
control, repeatable, and made from a core version you chose.

## How the core works

A Windows tray app runs one `ssh -N` per tunnel, owns each forward's local port, relays and counts the traffic,
and checks every forward. The [README](../README.md#how-it-works) has the full picture. What matters here is where
the core reads something from outside its own code:

| The core reads | From | When | Default when absent |
|---|---|---|---|
| build settings: publisher, Start menu folder, install and instance ids, update source, default SSH host, first-run tunnels, install report | [`build/brand.json`](../build/brand.json) | build | the neutral Tunnel Control build; every field may be empty |
| the publisher's mark (status bar and About) | `frontend/emblem-64.png`, `frontend/emblem-256.png` | build | the neutral mark |
| the app icon | `internal/brand/brand-64.png` and `brand-256.png`, `build/appicon.png`; `build/windows/icon.ico` is made from `appicon.png` only when it is missing | build | the Tunnel Control icon |
| version and "what is new" | `VERSION` and `CHANGELOG.json`, whose newest entry must match | build | the core's own |
| your tunnels and preferences | `tunnels.json` and `settings.json` in `%LOCALAPPDATA%\TunnelControl\`, or the folder given with `-state-dir` | run | no tunnels, or the build's `seedTunnels` on a first run |
| hosts, users and keys | your own `%USERPROFILE%\.ssh\config` | run | a tunnel cannot connect |
| the install report address, on one computer | the environment variable `TUNNELCONTROL_REPORT_URL` | run | the build's `reportURL` |

These are the core's **extension points**. The README's
[Shipping your own build](../README.md#shipping-your-own-build) explains each `brand.json` field. The
[CHANGELOG](../CHANGELOG.md) says when an extension point changes; before version 1.0 the file formats, flags and
`brand.json` fields may still change.

Two things the core does **not** have today: a plug-in folder (a new kind of check is a change to the core), and a
state folder that follows `appID` (a build of your own shares `%LOCALAPPDATA%\TunnelControl\` with the public build
on the same Windows account).

## What an overlay is

A small private git repository of your own, holding only your differences from the core:

- **a pin**: the exact core commit your build is made from;
- **your values** for the build settings (`brand.json`);
- **your brand**: the pictures, and a version number and "what is new" list of your own if you publish updates;
- **one build script** that puts the pinned core and your differences together.

An overlay holds no copy of the core's code. If you need the core itself to behave differently, that is a change to
the core: open an issue or a pull request ([CONTRIBUTING.md](../CONTRIBUTING.md)), and everyone gets it.

If you work with a coding agent such as Claude Code, the overlay is also the place to run it: a session opened in
your overlay repository can change your settings, move the pin and build, and the core stays as published. Its
instructions and notes about your systems stay in the private repository too.

## How an overlay is applied over the core

Tunnel Control is one executable, so an overlay is applied when the app is **built**, not when it is installed:

1. **Pin and export.** The overlay names a core commit. Its build script exports exactly that commit to a temporary
   folder (`git archive`), so uncommitted edits, or a core checkout that somebody updated, never reach your build.
2. **Overwrite, only where the core says you may.** In that copy, the overlay's `brand.json` replaces
   `build/brand.json` and its pictures replace the neutral ones. If you keep version numbers of your own, your
   `VERSION` and `CHANGELOG.json` replace the core's. The copy's `releases/latest.json` is removed: it describes
   the public release, not your build, and one of the core's tests compares it with the build's update settings
   and `VERSION`.
3. **Build with the core's own script.** `scripts/build-windows.sh` runs the core's tests on the copy, then writes
   `build/TunnelControl.exe`. A `brand.json` the core cannot run with (a bad id, an update address that is not
   https) stops the build with a message.
4. **Install as usual.** The exe is its own installer. If your `brand.json` has `seedTunnels`, a first run starts
   with them; after that the tunnels belong to the person using the app.

**What an overlay must not overwrite:** anything else. Go code, the window (`frontend/index.html`), the scripts and
the tests are the core. If you replace one of them in your copy, your build is a fork that no pin can describe,
and the next core version will not fit it.

## Example: the maintainer's own overlay

The maintainer runs Tunnel Control through a private overlay. It is not published, but this is what it holds, as a
model for yours:

| In the overlay | What it does |
|---|---|
| `overlay/CORE` | Says where the core checkout is and pins the core commit. |
| `overlay/brand.json` | The build settings: a publisher name and Start menu folder, install and instance ids kept from an earlier build so that it updates in place, an update address of its own (a release page first, then a server reached over SSH), a default SSH host, the tunnels a first run starts with, and an address that is told which version is installed. |
| `overlay/brand/` | The publisher's mark in two sizes. The app icon is the core's. |
| `VERSION`, `overlay/CHANGELOG.json` | Version numbers and a "what is new" history of its own, separate from the core's. |
| `overlay/lib.sh` | Reads the pin and unpacks that commit to a folder of its own. The core checkout is not touched. |
| `overlay/build-app.sh` | The build script: steps 1 to 3 above, then it puts the exe where the installed apps look for updates. It refuses a version that is not higher than the last one shipped, and `--dry-run` does everything except the Windows build and the delivery. |
| `overlay/check` | The overlay's gate: the files parse, the pin resolves, and the core's tests pass on the branded copy. |
| `docs/`, `tools/` | Private notes (decisions, plans, state) and the build tools' environment. |

Keys are not in it: SSH keys stay in the user's own ssh setup, which the app never reads.

## Start your own overlay

You need what a [build from source](../README.md#or-build-it-from-source) needs: Go (the version in `go.mod`),
Node.js and the Wails 3 command line, on Linux or anywhere else with bash.

```bash
git clone https://github.com/neil-bh/tunnel-control-core.git
mkdir my-tunnel-control-overlay && cd my-tunnel-control-overlay && git init
mkdir overlay
printf 'CORE_DIR=../tunnel-control-core\nCORE_REF=%s\n' \
  "$(git -C ../tunnel-control-core rev-parse HEAD)" > overlay/CORE
cp ../tunnel-control-core/build/brand.json overlay/brand.json
printf 'dist/\n' > .gitignore
```

The layout you are building:

```
my-tunnel-control-overlay/
  overlay/CORE            where the core is, and the pinned commit
  overlay/brand.json      your build settings
  overlay/brand/          optional: emblem-64.png and emblem-256.png
  overlay/VERSION         optional: your own version, with
  overlay/CHANGELOG.json    a matching newest entry
  overlay/build.sh        the build script below
  dist/                   the result (not committed)
```

Save this as `overlay/build.sh` and make it executable (`chmod +x overlay/build.sh`):

```bash
#!/usr/bin/env bash
# Builds your Tunnel Control: a temporary copy of the pinned core with this folder's files laid over it.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
key() { sed -n "s/^$1=//p" "$here/CORE" | head -1; }
core="$(key CORE_DIR)"; ref="$(key CORE_REF)"
[[ "$core" = /* ]] || core="$here/../$core"
sha="$(git -C "$core" rev-parse --verify --quiet "$ref^{commit}")" \
  || { echo "overlay/CORE: '$ref' is not a commit in $core" >&2; exit 1; }

work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
git -C "$core" archive "$sha" | tar -x -C "$work"          # exactly the pinned commit

# The core's releases/latest.json describes the public release, not your build, and one of the core's tests
# compares it with the build's update settings and VERSION: leave it out of the copy.
rm -f "$work/releases/latest.json"

cp "$here/brand.json" "$work/build/brand.json"              # your build settings
for f in emblem-64.png emblem-256.png; do                   # your mark, if you have one
  if [[ -f "$here/brand/$f" ]]; then cp "$here/brand/$f" "$work/frontend/$f"; fi
done
if [[ -f "$here/VERSION" ]]; then                           # your own version numbers, if you keep them
  cp "$here/VERSION" "$work/VERSION"
  cp "$here/CHANGELOG.json" "$work/CHANGELOG.json"
fi

(cd "$work" && bash scripts/build-windows.sh)               # the core's own tests and build
mkdir -p "$here/../dist"
cp "$work/build/TunnelControl.exe" "$here/../dist/TunnelControl.exe"
echo "built dist/TunnelControl.exe from core $sha"
```

Then:

1. Edit `overlay/brand.json`. The fields are explained in
   [Shipping your own build](../README.md#shipping-your-own-build). Decide these three before a first build:
   - **Updates.** As copied, your build would be offered this repository's releases, and an update would replace
     it with the public build. Set `updateManifestURL` and `updateAssetPrefix` to your own, or make both empty.
   - **Ids.** Give `appID` and `instanceID` values of your own if your build should be a separate entry in
     Installed apps with its own single-instance lock. It still installs to the same folder and reads the same
     state folder as the public build, so keep one of the two on a Windows account.
   - **First-run tunnels.** `seedTunnels` takes the `tunnels.json` format, and `defaultSSHHost` a host alias. The
     alias is only a name: the address, user and key stay in each person's own ssh config.
2. Build:

   ```bash
   overlay/build.sh
   ```

   `GO_BIN` (the directory holding `go`) and `WAILS3` (the path to `wails3`) name the tools if they are not on
   `PATH`. The result is `dist/TunnelControl.exe`.
3. Copy the exe to a Windows PC and run it. It installs itself, as the [README](../README.md#install) describes.
   Like every build of this project it is unsigned.

Keep the overlay **private** if it holds host names, addresses or anything else about your systems. Remember that
`brand.json` is compiled into the exe: whoever has your build can read your `seedTunnels`, `reportURL` and
`reportHeaders`. Do not put a secret in it unless everyone who gets the exe may have it.

## Updating to a new core version

1. `git -C ../tunnel-control-core pull`, and read the core's [CHANGELOG](../CHANGELOG.md) for changes to the
   extension points, above all `brand.json` fields.
2. Move the pin: put the new commit in `CORE_REF` in `overlay/CORE`.
3. If you keep version numbers of your own, raise `overlay/VERSION` and add the matching newest entry to
   `overlay/CHANGELOG.json`: an installed app only takes a higher version.
4. Run `overlay/build.sh`. The core's tests run on your branded copy before anything is built.
5. To go back, restore the previous pin and build again. An installed app does not downgrade, so ship the older
   core under a higher version number of your own, or use *Help › Roll back* on that PC.

Commit the pin with the build it produced, so the overlay's history says which core each of your versions was made
from.

## Contributing to the core while keeping your overlay private

Running your own overlay does not take you out of the project. The two repositories have different jobs:

| It goes to the **core**, by pull request | It stays in your **overlay** |
|---|---|
| a bug fix, a new check, another kind of forward, a macOS or Linux version | your publisher name, ids and pictures |
| a new `brand.json` field or other extension point | your values for those fields |
| clearer docs, more tests | your host aliases, first-run tunnels and update address |

**How to tell which is which.** Ask two questions. *Would anyone else want it?* If yes, it is a core change.
*Does it name your machine, your network, your organisation or you?* If yes, it is overlay. Many ideas are both: a
general mechanism and one personal value. Split them: the mechanism goes to the core with a neutral default, and
your value goes in your overlay.

**Sending a general improvement to the core.**

1. Fork this repository on GitHub, clone your fork, and make a branch.
2. Make the change with a test, following [CONTRIBUTING.md](../CONTRIBUTING.md).
3. Test it against a **plain core with no overlay**: run `tools/check` in the core checkout. The gate includes a
   test that the committed `build/brand.json` is the neutral one, so a branded file cannot slip into a pull
   request.
4. Push the branch to your fork and open a pull request against `main`.

**Trying the change in your own build before it is merged.** Point your overlay at your work instead of at an
upstream commit. In `overlay/CORE`:

```
CORE_DIR=../tunnel-control-core      # your clone of the core, or of your fork
CORE_REF=my-new-check                # your branch, or one of its commits
```

Commit on the branch first: the build script exports the commit that `CORE_REF` names, so edits you have not
committed are not in the build. Run `overlay/build.sh` and use the result. This is a temporary pin: do not publish
that build to other people as an update, because nobody else can rebuild a commit that exists only on your
machine.

**After the merge, move the pin back.** Pull upstream `main` into your core checkout, put the merged upstream
commit in `CORE_REF`, and build again. If the pull request was squashed, your branch's commits are not in upstream
history, so always pin the upstream commit, not your own. Your overlay is then on a published core again, with
your improvement in it for everyone.

**Your overlay is never part of the pull request.** It is a separate repository and stays private. Nothing from it
belongs in a core change: not your `brand.json`, not a host name in a test, not a screenshot that shows your
tunnels. The pull request template asks you to confirm that.

**When the core lacks a hook your overlay needs,** do not patch the core inside your build copy, and do not carry
a private fork to get round it. Propose the extension point upstream: open an idea issue or a thread in
[Discussions](https://github.com/neil-bh/tunnel-control-core/discussions) that says what you need to change from
outside and why, then send the pull request that adds it (a new `brand.json` field, a flag, a setting) with a
neutral default and a test. [CONTRIBUTING.md](../CONTRIBUTING.md) asks for that conversation first for anything
that changes a file format, a flag or a `brand.json` field. Once it is merged, your overlay sets the value and
moves its pin, and you have nothing to re-apply at the next core version.
