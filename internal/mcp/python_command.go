package mcp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// normalizePythonCommand avoids the Microsoft Store python3 alias on Windows.
// External MCP configs can be added at runtime through the API, bypassing
// config.Load normalization, so this is the last line of defense.
func normalizePythonCommand(command string) string {
	if runtime.GOOS != "windows" {
		return command
	}
	base := strings.ToLower(filepath.Base(strings.TrimSpace(command)))
	if base != "python3" && base != "python3.exe" {
		return command
	}
	if path := strings.TrimSpace(os.Getenv("CYBERSTRIKE_PYTHON")); path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	for _, dir := range []string{cwdDir(), executableDir()} {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, "python", "python.exe")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return "python"
}

func cwdDir() string {
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return ""
}

func executableDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return ""
}
