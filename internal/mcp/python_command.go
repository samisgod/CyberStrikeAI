package mcp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"cyberstrike-ai/internal/config"
)

// normalizePythonCommand makes sure external MCP servers use the portable
// interpreter instead of a machine-wide python. It never returns "python3" on
// Windows: that name often resolves to the Microsoft Store app-execution alias.
// External MCP configs can be added at runtime through the API, bypassing
// config.Load normalization, so this is the last line of defense.
func normalizePythonCommand(command string) string {
	if runtime.GOOS != "windows" {
		return command
	}
	base := strings.ToLower(filepath.Base(strings.TrimSpace(command)))
	switch base {
	case "python", "python.exe", "python3", "python3.exe":
	default:
		return command
	}
	if path := config.PortablePythonPath(); path != "" {
		return path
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
	if base == "python3" || base == "python3.exe" {
		return "python"
	}
	return command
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
