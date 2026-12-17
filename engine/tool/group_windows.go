package tool

import (
	"os"
	"os/exec"
)

// inGroup does nothing here: the builds that start programs of their own
// run on a Mac, see group_unix.go.
func inGroup(*exec.Cmd) {}

// killGroup kills the program alone.
func killGroup(p *os.Process) error { return p.Kill() }
