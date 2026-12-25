package gpumem

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a console window from flashing up on every reading.
func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
