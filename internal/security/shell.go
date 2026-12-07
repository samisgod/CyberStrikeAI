package security

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ShellCommand is the resolved executable and argument prefix used to run a
// shell command string. CmdLine is used on Windows for cmd.exe/PowerShell:
// their /c / -Command parsing is incompatible with Go's generic argument
// quoting when the command itself contains quotes (for example
// `python -c "print(1)"`).
type ShellCommand struct {
	Path    string
	Args    []string
	CmdLine string
}

// DefaultShellName returns the platform shell used by exec/execute when the
// caller does not select one explicitly. Windows has no /bin/sh, so cmd.exe is
// the only safe default there.
func DefaultShellName() string {
	if runtime.GOOS == "windows" {
		return "cmd"
	}
	return "sh"
}

// ShellCommandFor resolves a shell name (or path) into the executable and the
// arguments that must prefix the command string. Unknown Windows shells fall
// back to cmd.exe rather than trying to pass a POSIX -c flag to an arbitrary
// executable.
func ShellCommandFor(name, command string) ShellCommand {
	name = strings.TrimSpace(name)
	base := strings.ToLower(filepath.Base(name))
	if base == "" || base == "default" {
		if runtime.GOOS == "windows" {
			return ShellCommand{Path: "cmd.exe", CmdLine: "/d /c " + command}
		}
		return ShellCommand{Path: "sh", Args: []string{"-c", command}}
	}
	switch base {
	case "cmd", "cmd.exe":
		return ShellCommand{Path: "cmd.exe", CmdLine: "/d /c " + command}
	case "powershell", "powershell.exe":
		return ShellCommand{Path: "powershell.exe", CmdLine: "-NoProfile -NonInteractive -Command " + command}
	case "pwsh", "pwsh.exe":
		return ShellCommand{Path: "pwsh.exe", CmdLine: "-NoProfile -NonInteractive -Command " + command}
	case "sh", "bash", "zsh", "dash", "ksh":
		return ShellCommand{Path: name, Args: []string{"-c", command}}
	default:
		if runtime.GOOS == "windows" {
			return ShellCommand{Path: "cmd.exe", CmdLine: "/d /c " + command}
		}
		return ShellCommand{Path: name, Args: []string{"-c", command}}
	}
}

// NewShellCommandContext builds an exec.Cmd for command using the requested
// shell. An empty shell means the platform default.
func NewShellCommandContext(ctx context.Context, shell, command, dir string) *exec.Cmd {
	spec := ShellCommandFor(shell, command)
	cmd := exec.CommandContext(ctx, spec.Path)
	if spec.CmdLine != "" {
		applyRawCmdLine(cmd, spec.CmdLine)
	} else {
		cmd.Args = append(cmd.Args, spec.Args...)
	}
	cmd.Dir = dir
	return cmd
}

// NewShellCommand is the background-safe variant that keeps the command alive
// independently of the caller's context.
func NewShellCommand(shell, command, dir string) *exec.Cmd {
	spec := ShellCommandFor(shell, command)
	cmd := exec.Command(spec.Path)
	if spec.CmdLine != "" {
		applyRawCmdLine(cmd, spec.CmdLine)
	} else {
		cmd.Args = append(cmd.Args, spec.Args...)
	}
	cmd.Dir = dir
	return cmd
}
