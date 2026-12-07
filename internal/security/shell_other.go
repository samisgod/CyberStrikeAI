//go:build !windows

package security

import "os/exec"

func applyRawCmdLine(cmd *exec.Cmd, cmdLine string) {}
