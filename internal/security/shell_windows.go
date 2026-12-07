//go:build windows

package security

import (
	"os/exec"
	"syscall"
)

// applyRawCmdLine passes the command line to CreateProcess verbatim. cmd.exe
// and PowerShell need this because generic argv quoting changes what their
// own command-string parsers see.
func applyRawCmdLine(cmd *exec.Cmd, cmdLine string) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = cmdLine
}
