# Release manifest

`latest.json` here is what installed copies of Tunnel Control read to learn about a new version (the address is
`updateManifestURL` in `build/brand.json`). `tools/release` writes it; it is committed last, after the GitHub
release it points at exists. Until the first release there is no `latest.json`, and the app reports "up to date".
