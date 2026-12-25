//go:build !windows

package tray

import _ "embed"

// icon.png is the SIMG logo on a transparent square, 128 px. A PNG works
// for both the Linux tray (GdkPixbuf) and macOS (NSImage); Windows needs an
// .ico (icon_windows.go).
//
//go:embed icon.png
var iconData []byte
