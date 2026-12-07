package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ResolveConfigPath returns the absolute path of the configuration file.
//
// An explicit -config value is used as-is (relative to the launch directory).
// Without one, a portable install reads config.yaml next to the executable,
// then falls back to the current working directory for development runs.
func ResolveConfigPath(flagValue string) (string, error) {
	if value := strings.TrimSpace(flagValue); value != "" {
		return filepath.Abs(value)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidate := filepath.Join(dir, "config.yaml")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			return candidate, nil
		}
		if st, err := os.Stat(filepath.Join(dir, "config.example.yaml")); err == nil && st.Mode().IsRegular() {
			return candidate, nil
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, "config.yaml"), nil
}

// PreparePortableEnv wires the process to resources that live beside the
// configuration file. On Windows this makes the bundled Python and Node
// runtimes discoverable by tools, Pi, and MCP servers without touching the
// machine-wide PATH.
func PreparePortableEnv(configDir string) {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		return
	}
	_ = os.Setenv("CYBERSTRIKE_ROOT", configDir)
	if runtime.GOOS != "windows" {
		return
	}
	_ = os.Setenv("PYTHONUTF8", "1")
	_ = os.Setenv("PYTHONIOENCODING", "utf-8")
	if st, err := os.Stat(filepath.Join(configDir, "python", "python.exe")); err == nil && !st.IsDir() {
		_ = os.Setenv("CYBERSTRIKE_PYTHON", filepath.Join(configDir, "python", "python.exe"))
	}
	if st, err := os.Stat(filepath.Join(configDir, "node", "node.exe")); err == nil && !st.IsDir() {
		_ = os.Setenv("CYBERSTRIKE_NODE", filepath.Join(configDir, "node", "node.exe"))
	}

	prepend := make([]string, 0, 3)
	for _, dir := range []string{
		filepath.Join(configDir, "python"),
		filepath.Join(configDir, "python", "Scripts"),
		filepath.Join(configDir, "node"),
	} {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			prepend = append(prepend, dir)
		}
	}
	if len(prepend) == 0 {
		return
	}
	if old := os.Getenv("PATH"); old != "" {
		prepend = append(prepend, old)
	}
	_ = os.Setenv("PATH", strings.Join(prepend, string(os.PathListSeparator)))
}

// applyPortableDefaults fills the Windows-only runtime paths that live beside
// config.yaml. Explicit config values win; only empty/default values are
// auto-detected.
func applyPortableDefaults(cfg *Config, configPath string) {
	if cfg == nil {
		return
	}
	configDir := filepath.Dir(configPath)

	pythonPath := strings.TrimSpace(expandEnvVar(cfg.Security.PythonPath))
	if pythonPath != "" && !filepath.IsAbs(pythonPath) && strings.ContainsAny(pythonPath, `/\`) {
		pythonPath = filepath.Join(configDir, pythonPath)
	}
	if pythonPath == "" && runtime.GOOS == "windows" {
		candidate := filepath.Join(configDir, "python", "python.exe")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			pythonPath = candidate
		}
	}
	cfg.Security.PythonPath = pythonPath

	nodePath := strings.TrimSpace(expandEnvVar(cfg.AgentRuntime.NodePath))
	if nodePath == "" || strings.EqualFold(nodePath, "node") {
		candidate := filepath.Join(configDir, "node", "node.exe")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			nodePath = candidate
		}
	} else if !filepath.IsAbs(nodePath) && strings.ContainsAny(nodePath, `/\`) {
		nodePath = filepath.Join(configDir, nodePath)
	}
	cfg.AgentRuntime.NodePath = nodePath

	workerPath := strings.TrimSpace(expandEnvVar(cfg.AgentRuntime.WorkerPath))
	if workerPath != "" && !filepath.IsAbs(workerPath) && strings.ContainsAny(workerPath, `/\`) {
		workerPath = filepath.Join(configDir, workerPath)
	}
	cfg.AgentRuntime.WorkerPath = workerPath
}

// normalizeExternalMCPPython makes the bundled interpreter usable in Windows
// configs that still say `python3`. The bundled distribution only ships
// python.exe, and external MCP config expands ${VAR} before this runs.
func normalizeExternalMCPPython(server *ExternalMCPServerConfig, pythonPath string) {
	if server == nil || runtime.GOOS != "windows" {
		return
	}
	switch strings.ToLower(filepath.Base(server.Command)) {
	case "python3", "python3.exe":
		if strings.TrimSpace(pythonPath) != "" {
			server.Command = pythonPath
		} else {
			// Never let a bare python3 hit the Microsoft Store alias.
			server.Command = "python"
		}
	}
}
