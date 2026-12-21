//go:build !windows && !darwin && !linux

package automix

import (
	"os"
	"os/exec"
)

func lowerPriority() {}

func hide(*exec.Cmd) {}

type helperJob struct{}

func attachJob(*os.Process) *helperJob { return nil }
func (*helperJob) close()              {}
