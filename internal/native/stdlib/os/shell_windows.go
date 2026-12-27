package os

import (
	"os/exec"
	"syscall"
)

// shellCommand passes line to cmd.exe verbatim. exec.Command would escape its
// quotes as \", which cmd does not understand; with /S it strips exactly the
// outer pair.
func shellCommand(line string) *exec.Cmd {
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + line + `"`}
	return cmd
}
