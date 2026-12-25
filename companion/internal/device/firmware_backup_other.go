//go:build !windows

package device

import "os/exec"

func hideToolWindow(*exec.Cmd) {}
