//go:build windows

package multiagent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cyberstrike-ai/internal/agent"
	"cyberstrike-ai/internal/agentruntime"
	"cyberstrike-ai/internal/config"
	"cyberstrike-ai/internal/mcp"

	"go.uber.org/zap"
)

func TestPiNativeExecuteUsesWindowsCmd(t *testing.T) {
	cfg := &config.Config{}
	cfg.MultiAgent.Runtime.ReductionRootDir = t.TempDir()
	cfg.Agent.ShellNoOutputTimeoutSeconds = -1
	srv := mcp.NewServer(zap.NewNop())
	ag := agent.NewAgent(&cfg.OpenAI, &cfg.Agent, srv, nil, zap.NewNop(), 2)
	r := &piRun{cfg: cfg, ag: ag, conversationID: "fixture"}

	result, err := r.executePiLocal(context.Background(), agentruntime.ToolCall{
		Name:      "execute",
		Arguments: map[string]any{"command": "echo pi-exec-ok"},
	})
	if err != nil {
		t.Fatalf("executePiLocal: %v", err)
	}
	if result.IsError || !strings.Contains(result.Content, "pi-exec-ok") {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestPiNativeExecuteUsesBundledPython(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("runtime.Caller unavailable")
	}
	python := filepath.Join(filepath.Dir(file), "..", "..", "python", "python.exe")
	if st, err := os.Stat(python); err != nil || st.IsDir() {
		t.Skipf("bundled Python not present at %s", python)
	}
	shim := t.TempDir()
	if err := os.WriteFile(filepath.Join(shim, "python.bat"), []byte("@echo off\r\necho system-python\r\n"), 0o600); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CYBERSTRIKE_PYTHON", python)

	cfg := &config.Config{}
	cfg.MultiAgent.Runtime.ReductionRootDir = t.TempDir()
	cfg.Agent.ShellNoOutputTimeoutSeconds = -1
	srv := mcp.NewServer(zap.NewNop())
	ag := agent.NewAgent(&cfg.OpenAI, &cfg.Agent, srv, nil, zap.NewNop(), 2)
	r := &piRun{cfg: cfg, ag: ag, conversationID: "fixture"}

	result, err := r.executePiLocal(context.Background(), agentruntime.ToolCall{
		Name:      "execute",
		Arguments: map[string]any{"command": `python -c "import sys;print(sys.executable)"`},
	})
	if err != nil {
		t.Fatalf("executePiLocal: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected result: %+v", result)
	}
	if strings.Contains(result.Content, "system-python") {
		t.Fatalf("Pi execute used the PATH shim: %q", result.Content)
	}
	if !strings.Contains(strings.ToLower(result.Content), strings.ToLower(python)) {
		t.Fatalf("Pi execute did not use the bundled interpreter: %q", result.Content)
	}
}
