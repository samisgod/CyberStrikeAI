//go:build windows

package security

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cyberstrike-ai/internal/config"
	"cyberstrike-ai/internal/mcp"

	"go.uber.org/zap"
)

func repoPythonPath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("runtime.Caller unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	python := filepath.Join(root, "python", "python.exe")
	if st, err := os.Stat(python); err != nil || st.IsDir() {
		t.Skipf("bundled Python not present at %s", python)
	}
	return python
}

func TestResolveToolCommandMapsPython3(t *testing.T) {
	python := repoPythonPath(t)
	executor, _ := setupTestExecutor(t)
	executor.SetPythonPath(python)

	exe, prefix := executor.resolveToolCommand("python3")
	if exe != python || len(prefix) != 0 {
		t.Fatalf("python3 => %q %v, want %q", exe, prefix, python)
	}
	exe, prefix = executor.resolveToolCommand("pip3")
	if exe != python || strings.Join(prefix, " ") != "-m pip" {
		t.Fatalf("pip3 => %q %v", exe, prefix)
	}
}

func TestExecutePythonScriptInternalTool(t *testing.T) {
	python := repoPythonPath(t)
	executor, _ := setupTestExecutor(t)
	executor.SetPythonPath(python)
	executor.SetPortableRoot(filepath.Dir(filepath.Dir(python)))

	res, err := executor.executeInternalTool(context.Background(), "execute-python-script", "internal:execute_python_script", map[string]interface{}{
		"script": "print(40 + 2)",
	})
	if err != nil {
		t.Fatalf("executeInternalTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	if text := res.Content[0].Text; !strings.Contains(text, "42") {
		t.Fatalf("unexpected output: %q", text)
	}
}

func TestSplitCommandArgs(t *testing.T) {
	got := splitCommandArgs(`-X faulthandler --flag="a b" 'c d'`)
	want := []string{"-X", "faulthandler", "--flag=a b", "c d"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("splitCommandArgs = %v, want %v", got, want)
	}
}

func TestExecuteToolMapsPython3Recipe(t *testing.T) {
	python := repoPythonPath(t)
	cfg := &config.SecurityConfig{Tools: []config.ToolConfig{{
		Name:    "py-probe",
		Command: "python3",
		Args:    []string{"-c", "print(6 * 7)"},
		Enabled: true,
	}}}
	executor := NewExecutor(cfg, mcp.NewServer(zap.NewNop()), zap.NewNop())
	executor.SetPythonPath(python)

	res, err := executor.ExecuteTool(context.Background(), "py-probe", map[string]interface{}{})
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	if text := res.Content[0].Text; !strings.Contains(text, "42") {
		t.Fatalf("unexpected output: %q", text)
	}
}

func TestRewritePython3CommandUsesBundledPython(t *testing.T) {
	python := repoPythonPath(t)
	t.Setenv("CYBERSTRIKE_PYTHON", python)
	got := RewritePython3Command("python3 -c \"print(1)\"")
	if !strings.Contains(got, python) || strings.Contains(strings.ToLower(got), "python3") {
		t.Fatalf("python3 was not rewritten: %q", got)
	}
}

func TestExecToolRewritesPython3ToBundledPython(t *testing.T) {
	python := repoPythonPath(t)
	t.Setenv("CYBERSTRIKE_PYTHON", python)
	executor, _ := setupTestExecutor(t)
	res, err := executor.ExecuteTool(context.Background(), "exec", map[string]interface{}{
		"command": `python3 -c "print(21*2)"`,
	})
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	if text := res.Content[0].Text; !strings.Contains(text, "42") {
		t.Fatalf("unexpected output: %q", text)
	}
}

// TestExecToolPrefersBundledPythonOverPathShim puts fake python launchers ahead
// of the bundled runtime on PATH. Every launcher form the model may emit must
// still run the bundled interpreter.
func TestExecToolPrefersBundledPythonOverPathShim(t *testing.T) {
	python := repoPythonPath(t)
	shim := t.TempDir()
	for _, name := range []string{"python.bat", "python3.bat", "py.bat"} {
		body := "@echo off\r\necho system-python\r\n"
		if err := os.WriteFile(filepath.Join(shim, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write shim %s: %v", name, err)
		}
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CYBERSTRIKE_PYTHON", python)

	executor, _ := setupTestExecutor(t)
	for _, command := range []string{
		`python -c "import sys;print(sys.executable)"`,
		`python3 -c "import sys;print(sys.executable)"`,
		`py -3 -c "import sys;print(sys.executable)"`,
		`cmd /d /c python -c "import sys;print(sys.executable)"`,
	} {
		res, err := executor.ExecuteTool(context.Background(), "exec", map[string]interface{}{"command": command})
		if err != nil {
			t.Fatalf("ExecuteTool(%q): %v", command, err)
		}
		if res == nil || res.IsError {
			t.Fatalf("ExecuteTool(%q) returned %#v", command, res)
		}
		text := res.Content[0].Text
		if strings.Contains(text, "system-python") {
			t.Fatalf("command used the PATH shim: %q => %q", command, text)
		}
		if !strings.Contains(strings.ToLower(text), strings.ToLower(python)) {
			t.Fatalf("command did not run the bundled interpreter: %q => %q", command, text)
		}
	}
}

// TestExecToolChildShellSeesBundledPythonOnPath checks the nested case: a
// script/batch calls bare `python` itself, so command rewriting cannot help.
// The child environment must already have the bundled runtime first on PATH.
func TestExecToolChildShellSeesBundledPythonOnPath(t *testing.T) {
	python := repoPythonPath(t)
	shim := t.TempDir()
	if err := os.WriteFile(filepath.Join(shim, "python.bat"), []byte("@echo off\r\necho system-python\r\n"), 0o600); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	runner := filepath.Join(shim, "runner.bat")
	body := "@echo off\r\npython -c \"import sys;print(sys.executable)\"\r\n"
	if err := os.WriteFile(runner, []byte(body), 0o600); err != nil {
		t.Fatalf("write runner: %v", err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CYBERSTRIKE_PYTHON", python)

	executor, _ := setupTestExecutor(t)
	res, err := executor.ExecuteTool(context.Background(), "exec", map[string]interface{}{
		"command": `"` + runner + `"`,
	})
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	text := res.Content[0].Text
	if strings.Contains(text, "system-python") {
		t.Fatalf("nested python used the PATH shim: %q", text)
	}
	if !strings.Contains(strings.ToLower(text), strings.ToLower(python)) {
		t.Fatalf("nested python did not use the bundled interpreter: %q", text)
	}
}

func TestInstallPythonPackageInternalTool(t *testing.T) {
	python := repoPythonPath(t)
	executor, _ := setupTestExecutor(t)
	executor.SetPythonPath(python)
	executor.SetPortableRoot(filepath.Dir(filepath.Dir(python)))

	res, err := executor.executeInternalTool(context.Background(), "install-python-package", "internal:install_python_package", map[string]interface{}{
		"package": "defusedxml",
	})
	if err != nil {
		t.Fatalf("executeInternalTool: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("unexpected result: %#v", res)
	}
	text := strings.ToLower(res.Content[0].Text)
	if !strings.Contains(text, "defusedxml") {
		t.Fatalf("unexpected pip output: %q", text)
	}
}
