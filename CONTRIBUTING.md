# Contributing

Thank you for helping. This is a small project, and small, well-tested changes are welcome most. You do not need
to ask before fixing a bug or improving the docs; for something larger, or anything that changes a file format, a
flag or a `brand.json` field, open an idea issue or a thread in [Discussions](https://github.com/neil-bh/tunnel-control-core/discussions) first, so nobody
builds something that cannot be merged. Please read the [Code of Conduct](CODE_OF_CONDUCT.md). Questions go to
[SUPPORT.md](SUPPORT.md).

## Where help is wanted

- **A version for macOS or Linux.** The app is Windows only today. The supervisor, relay and checks in `internal/`
  are platform-neutral Go; the window, tray and installer need a macOS or Linux home.
- **More checks** for forwards: a plain HTTP status check, or one you need, each with a test in `internal/monitor`.
- **Testing on other setups**: Windows 10 as well as 11, other SSH servers, unusual ssh configs. A report that says
  "it works" is useful too.
- **Docs**: clearer setup steps, or a fix for anything that confused you. The README stays short; detail goes in
  the pages under `docs/`.

## Before a pull request

```bash
tools/check      # notices, bash syntax, go vet for Windows, the tests with -race, the main package with purego
```

`tools/check` needs Node.js, Go on `PATH` (or `GO_BIN` set to the directory holding it) and a C compiler for
Go's race detector. It runs on Linux: the Windows-only code is vetted with `GOOS=windows`, and the window code is
tested with the `purego` tag so no GTK is needed.

## Pull requests

- One logical change per pull request, with a test for a change in behaviour. The pull request template has the
  checklist.
- Update the docs and add a line under "Unreleased" in `CHANGELOG.md` when behaviour, a flag or a setting
  changes.
- Behaviour that only Windows can show (the tray, self-install, updates) needs a note on how you checked it.
- Commit messages say what and why, in the present tense. LF line endings (`.editorconfig` sets these; Go files
  use `gofmt`).

## Licence of contributions

By contributing you agree that your contribution is licensed under the [MIT licence](LICENSE) of this
repository. You keep your copyright; the project's notice is "One Development and Tunnel Control contributors".

## Third-party notices

`THIRD_PARTY_NOTICES.md` is generated: after changing a dependency run `tools/notices` and commit the result.
`tools/check` fails while it is stale. A new Go module or a new Wails version stops the script until somebody has
read the licence and recorded it there. No GPL, AGPL or unlicensed code.

Dependabot's Go module pull requests fail the gate until someone runs `tools/notices` on the branch and commits the
result; a Wails bump also needs `REVIEWED_WAILS` in `tools/notices` set to the new version, after reading what Wails
now carries inside.

## Cutting a release

For the maintainer. Builds are **unsigned**.

1. Through a pull request: bump `VERSION`, add the matching newest entry to `CHANGELOG.json`, move "Unreleased"
   in `CHANGELOG.md` under the new version, and merge.
2. On an up-to-date, clean `main`: `tools/release`. It runs `tools/check`, builds the exe (`WAILS3` and `GO_BIN`
   name the tools if they are not on `PATH`), writes `releases/latest.json` and collects the release assets (exe,
   notices, licence) with release notes. `tools/release --dry-run` runs the checks and prints the commands without
   building or writing.
3. Run the commands it prints, in order: tag, GitHub release with the assets, then the pull request for
   `releases/latest.json`. The manifest goes last, because installed apps offer the update as soon as it is on
   `main`, and the download must exist by then.

To withdraw a release, put the previous manifest back. Apps do not downgrade, so publish the fix as a higher
version.

## Guidelines

- Keep anything personal or specific to one host or organisation out of the code. It belongs in your own
  `build/brand.json` or in your tunnels.
- A change in behaviour needs a test.
- Never commit keys, tokens or other secrets, and never a real host name or address in a test.
