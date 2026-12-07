//go:build windows

package security

import (
	"context"
	"strings"
	"testing"
)

func TestWindowsShellCommandCmd(t *testing.T) {
	cmd := NewShellCommandContext(context.Background(), "", "echo shell-cmd-ok", "")
	ConfigureShellCmdForAgentExecute(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cmd: %v output=%q", err, string(out))
	}
	if !strings.Contains(string(out), "shell-cmd-ok") {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestWindowsShellCommandPowerShell(t *testing.T) {
	if _, err := NewShellCommandContext(context.Background(), "powershell", "Write-Output shell-ps-ok", "").Output(); err != nil {
		// PowerShell may be absent on minimal Windows images; report clearly.
		t.Skipf("powershell unavailable: %v", err)
	}
	cmd := NewShellCommandContext(context.Background(), "powershell", "Write-Output shell-ps-ok", "")
	ConfigureShellCmdForAgentExecute(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("powershell: %v output=%q", err, string(out))
	}
	if !strings.Contains(string(out), "shell-ps-ok") {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestWindowsPrepareShellCommandDoesNotInjectPOSIX(t *testing.T) {
	command := "echo hello & echo world"
	if got := PrepareShellCommandForExecute(command); got != command {
		t.Fatalf("Windows command was rewritten: %q", got)
	}
	if IsBackgroundShellCommand("echo hello &") {
		t.Fatal("cmd.exe '&' must not be treated as POSIX background")
	}
}

func TestWindowsExecToolUsesCmd(t *testing.T) {
	executor, _ := setupTestExecutor(t)
	res, err := executor.ExecuteTool(context.Background(), "exec", map[string]interface{}{
		"command": "echo exec-ok",
	})
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	if text := res.Content[0].Text; !strings.Contains(text, "exec-ok") {
		t.Fatalf("unexpected output: %q", text)
	}
}
