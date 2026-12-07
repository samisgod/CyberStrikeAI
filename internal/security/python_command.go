package security

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var python3CommandPattern = regexp.MustCompile(`(?i)\bpython3(?:\.exe)?\b`)

// BundledPythonCommand returns the portable interpreter path when it can be
// found. It never returns "python3": on Windows that name often resolves to
// the Microsoft Store app-execution alias.
func BundledPythonCommand() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if path := strings.TrimSpace(os.Getenv("CYBERSTRIKE_PYTHON")); path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	for _, base := range []string{cwdDir(), executableDir()} {
		if base == "" {
			continue
		}
		candidate := filepath.Join(base, "python", "python.exe")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}

// RewritePython3Command replaces bare python3/python3.exe tokens with the
// bundled interpreter. This covers agent exec/execute commands, the terminal
// API, and any tool that still carries the historical python3 alias.
func RewritePython3Command(command string) string {
	if runtime.GOOS != "windows" || strings.TrimSpace(command) == "" {
		return command
	}
	python := BundledPythonCommand()
	if python == "" {
		return command
	}
	quoted := python
	if strings.ContainsAny(python, " \t") {
		quoted = `"` + python + `"`
	}
	return python3CommandPattern.ReplaceAllString(command, quoted)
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
