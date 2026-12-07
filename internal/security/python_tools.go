package security

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"cyberstrike-ai/internal/mcp"

	"go.uber.org/zap"
)

// executePythonScript runs python code with the portable interpreter. The
// default environment uses the bundled Python directly (all preinstalled
// packages visible); a named env is a local venv under data/python-envs.
func (e *Executor) executePythonScript(ctx context.Context, args map[string]interface{}) (*mcp.ToolResult, error) {
	script, _ := args["script"].(string)
	if strings.TrimSpace(script) == "" {
		return pythonErrorResult("错误: script 参数不能为空"), nil
	}
	envName, _ := args["env_name"].(string)
	additional, _ := args["additional_args"].(string)

	python, err := e.pythonExecutable(ctx, envName)
	if err != nil {
		return pythonErrorResult(err.Error()), nil
	}

	dir := e.pythonTempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return pythonErrorResult(fmt.Sprintf("创建 Python 临时目录失败: %v", err)), nil
	}
	f, err := os.CreateTemp(dir, "csai-python-*.py")
	if err != nil {
		return pythonErrorResult(fmt.Sprintf("创建 Python 脚本失败: %v", err)), nil
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		return pythonErrorResult(fmt.Sprintf("写入 Python 脚本失败: %v", err)), nil
	}
	if err := f.Close(); err != nil {
		return pythonErrorResult(fmt.Sprintf("关闭 Python 脚本失败: %v", err)), nil
	}

	argv := []string{"-u"}
	argv = append(argv, splitCommandArgs(additional)...)
	argv = append(argv, path)
	return e.runPythonCommand(ctx, python, argv, "execute-python-script")
}

// installPythonPackage installs a package into the bundled Python or a named
// local venv.
func (e *Executor) installPythonPackage(ctx context.Context, args map[string]interface{}) (*mcp.ToolResult, error) {
	pkg, _ := args["package"].(string)
	if strings.TrimSpace(pkg) == "" {
		return pythonErrorResult("错误: package 参数不能为空"), nil
	}
	envName, _ := args["env_name"].(string)
	additional, _ := args["additional_args"].(string)

	python, err := e.pythonExecutable(ctx, envName)
	if err != nil {
		return pythonErrorResult(err.Error()), nil
	}
	argv := []string{"-m", "pip", "install", "--disable-pip-version-check", strings.TrimSpace(pkg)}
	argv = append(argv, splitCommandArgs(additional)...)
	return e.runPythonCommand(ctx, python, argv, "install-python-package")
}

func (e *Executor) runPythonCommand(ctx context.Context, python string, argv []string, label string) (*mcp.ToolResult, error) {
	cmd := exec.CommandContext(ctx, python, argv...)
	applyDefaultTerminalEnv(cmd)
	attachNonInteractiveStdin(cmd)
	_ = prepareShellCmdSession(cmd)

	var cb ToolOutputCallback
	if c, ok := ctx.Value(ToolOutputCallbackCtxKey).(ToolOutputCallback); ok && c != nil {
		cb = e.wrapToolOutputCallback(ctx, c)
	} else if mcp.MCPExecutionIDFromContext(ctx) != "" {
		cb = e.wrapToolOutputCallback(ctx, nil)
	}
	output, err := streamCommandOutput(
		ctx,
		cmd,
		cb,
		ResolveShellNoOutputTimeoutSeconds(e.shellNoOutputTimeoutSec),
		e.toolOutputMaxBytes,
		e.spillOptsFromContext(ctx),
	)
	if err != nil {
		e.logger.Warn("Python 内部工具执行失败", zap.String("tool", label), zap.String("python", python))
		return pythonErrorResult(FormatCommandFailureFromErr(err, output)), nil
	}
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: string(output)}}}, nil
}

func (e *Executor) pythonExecutable(ctx context.Context, envName string) (string, error) {
	base, err := e.basePython()
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(envName)
	if name == "" || strings.EqualFold(name, "default") {
		return base, nil
	}
	if !validPythonEnvName(name) {
		return "", fmt.Errorf("非法的 Python 虚拟环境名称: %q（仅允许字母、数字、点、下划线和短横线）", envName)
	}

	envDir := ""
	if e != nil {
		if root := strings.TrimSpace(e.portableRoot); root != "" {
			envDir = filepath.Join(root, "data", "python-envs", name)
		}
	}
	if envDir == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", fmt.Errorf("无法确定 Python 虚拟环境目录: %w", homeErr)
		}
		envDir = filepath.Join(home, ".cyberstrike", "venvs", name)
	}
	python := venvPython(envDir)
	if st, statErr := os.Stat(python); statErr == nil && !st.IsDir() {
		return python, nil
	}

	if err := os.MkdirAll(filepath.Dir(envDir), 0o700); err != nil {
		return "", fmt.Errorf("创建 Python 虚拟环境父目录失败: %w", err)
	}
	cmd := exec.CommandContext(ctx, base, "-m", "venv", envDir)
	applyDefaultTerminalEnv(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("创建 Python 虚拟环境失败: %w (%s)", err, tailText(string(out), 2000))
	}
	if st, statErr := os.Stat(python); statErr != nil || st.IsDir() {
		return "", fmt.Errorf("虚拟环境缺少 Python 解释器: %s", python)
	}
	return python, nil
}

func (e *Executor) basePython() (string, error) {
	python := ""
	if e != nil {
		python = strings.TrimSpace(e.pythonPath)
	}
	if python == "" && e != nil {
		if root := strings.TrimSpace(e.portableRoot); root != "" {
			candidate := filepath.Join(root, "python", "python.exe")
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				python = candidate
			}
		}
	}
	if python == "" {
		if bundled := BundledPythonCommand(); bundled != "" {
			python = bundled
		}
	}
	if python == "" {
		if runtime.GOOS == "windows" {
			// Never fall back to python3: on Windows it is often the
			// Microsoft Store app-execution alias, not an interpreter.
			python = "python"
		} else {
			python = "python3"
		}
	}
	if strings.ContainsAny(python, `/\`) {
		if st, err := os.Stat(python); err != nil || st.IsDir() {
			return "", fmt.Errorf("Python 解释器不存在: %s", python)
		}
	}
	return python, nil
}

func (e *Executor) pythonTempDir() string {
	if e != nil {
		if root := strings.TrimSpace(e.portableRoot); root != "" {
			return filepath.Join(root, "tmp", "python")
		}
	}
	return os.TempDir()
}

func venvPython(envDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(envDir, "Scripts", "python.exe")
	}
	return filepath.Join(envDir, "bin", "python")
}

func validPythonEnvName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func pythonErrorResult(text string) *mcp.ToolResult {
	return &mcp.ToolResult{
		Content: []mcp.Content{{Type: "text", Text: text}},
		IsError: true,
	}
}

func tailText(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return "..." + s[len(s)-limit:]
}

// splitCommandArgs splits the additonal_args string without invoking a shell.
// It supports single/double quotes and backslash escapes, matching the common
// subset users expect from the previous bash wrapper.
func splitCommandArgs(s string) []string {
	var args []string
	var b strings.Builder
	var inSingle, inDouble, escaped bool
	flush := func() {
		if b.Len() > 0 {
			args = append(args, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && !inSingle {
			escaped = true
			continue
		}
		if r == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if r == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if unicode.IsSpace(r) && !inSingle && !inDouble {
			flush()
			continue
		}
		b.WriteRune(r)
	}
	flush()
	return args
}
