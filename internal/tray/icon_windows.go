//go:build windows

package tray

import _ "embed"

// icon.ico is the SIMG logo in seven sizes, 16 to 256 px. systray writes
// it to a temporary file and loads it with the Win32 icon functions, which
// need a real .ico; the .exe carries the same file as its own icon.
//
//go:embed icon.ico
var iconData []byte
