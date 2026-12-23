// Package brand holds the app's own icon (see assets/logo.svg). The publisher's emblem, if a build has one, is
// frontend/emblem-*.png, shown in the status bar and the About dialog; the core build uses the app icon there too.
package brand

import _ "embed"

// Icon64 is the 64x64 app icon used as the base of the tray icon.
//
//go:embed brand-64.png
var Icon64 []byte

// Icon256 is the 256x256 app icon used as the window and application icon.
//
//go:embed brand-256.png
var Icon256 []byte
