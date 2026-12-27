//go:build !windows

package os

import "os/exec"

func shellCommand(line string) *exec.Cmd {
	return exec.Command("sh", "-c", line)
}
