//go:build !windows

package gpumem

import "os/exec"

func hideWindow(*exec.Cmd) {}
