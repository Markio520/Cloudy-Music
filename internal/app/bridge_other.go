//go:build !windows

package app

import "os/exec"

func hideBridgeWindow(*exec.Cmd) {}
