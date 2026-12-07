package config

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	portableRootMu sync.RWMutex
	portableRoot   string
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
// runtimes discoverable by tools, Pi, MCP servers and agent shell commands
// without touching the machine-wide PATH.
//
// The runtimes are searched in the config directory first, then beside the
// executable and finally in the current working directory. This matters when
// -config points at a data directory while python\ and node\ still live next
// to cyberstrike-ai.exe.
func PreparePortableEnv(configDir string) {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		return
	}
	root := resolvePortableRoot(configDir)
	setPortableRoot(root)
	_ = os.Setenv("CYBERSTRIKE_ROOT", configDir)
	if runtime.GOOS != "windows" {
		return
	}
	_ = os.Setenv("PYTHONUTF8", "1")
	_ = os.Setenv("PYTHONIOENCODING", "utf-8")
	if python := PortablePythonPath(); python != "" {
		_ = os.Setenv("CYBERSTRIKE_PYTHON", python)
		EnsurePortablePythonAlias()
	}
	if node := PortableNodePath(); node != "" {
		_ = os.Setenv("CYBERSTRIKE_NODE", node)
	}
	for _, entry := range EnsurePortablePathEnv([]string{"PATH=" + os.Getenv("PATH")}) {
		key, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(key, "PATH") {
			_ = os.Setenv("PATH", value)
		}
	}
}

// PortableRuntimeRoot returns the directory that owns python\ and node\ for
// this installation. It is resolved during startup by PreparePortableEnv.
func PortableRuntimeRoot() string {
	portableRootMu.RLock()
	defer portableRootMu.RUnlock()
	return portableRoot
}

func setPortableRoot(dir string) {
	portableRootMu.Lock()
	portableRoot = strings.TrimSpace(dir)
	portableRootMu.Unlock()
}

// PortablePythonPath returns the bundled interpreter path. CYBERSTRIKE_PYTHON
// (set by run.cmd or explicit configuration) wins; otherwise the portable
// runtime roots are searched for python\python.exe. It never returns "python3":
// on Windows that name often resolves to the Microsoft Store alias.
func PortablePythonPath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if path := strings.TrimSpace(os.Getenv("CYBERSTRIKE_PYTHON")); path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	for _, root := range portableRuntimeRoots() {
		candidate := filepath.Join(root, "python", "python.exe")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}

// PortableNodePath returns the bundled node.exe when one is available.
func PortableNodePath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if path := strings.TrimSpace(os.Getenv("CYBERSTRIKE_NODE")); path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	for _, root := range portableRuntimeRoots() {
		candidate := filepath.Join(root, "node", "node.exe")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}

// PortableRuntimeDirs lists the existing bundled-runtime directories in the
// order they must appear on PATH (python before Scripts before node).
func PortableRuntimeDirs() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	var dirs []string
	seen := make(map[string]struct{})
	add := func(dir string) {
		key := strings.ToLower(filepath.Clean(dir))
		if _, ok := seen[key]; ok {
			return
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			seen[key] = struct{}{}
			dirs = append(dirs, dir)
		}
	}
	// An explicitly configured interpreter or node binary wins even when it
	// lives outside the portable root.
	if python := PortablePythonPath(); python != "" {
		home := filepath.Dir(python)
		add(home)
		add(filepath.Join(home, "Scripts"))
	}
	if node := PortableNodePath(); node != "" {
		add(filepath.Dir(node))
	}
	for _, root := range portableRuntimeRoots() {
		add(filepath.Join(root, "python"))
		add(filepath.Join(root, "python", "Scripts"))
		add(filepath.Join(root, "node"))
	}
	return dirs
}

// EnsurePortablePathEnv prepends the bundled runtime directories to the PATH
// entry of a child-process environment. Every shell/tool spawn calls this so a
// bare `python` resolves to the bundled interpreter even if the server process
// PATH was changed after startup.
func EnsurePortablePathEnv(env []string) []string {
	if runtime.GOOS != "windows" {
		return env
	}
	dirs := PortableRuntimeDirs()
	if len(dirs) == 0 {
		return env
	}
	pathIndex := -1
	pathKey := "PATH"
	oldPath := os.Getenv("PATH")
	for i, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "PATH") {
			pathIndex, pathKey, oldPath = i, key, value
			break
		}
	}
	existing := make(map[string]struct{})
	for _, part := range strings.Split(oldPath, string(os.PathListSeparator)) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		existing[strings.ToLower(filepath.Clean(part))] = struct{}{}
	}
	prepend := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		key := strings.ToLower(filepath.Clean(dir))
		if _, ok := existing[key]; ok {
			continue
		}
		existing[key] = struct{}{}
		prepend = append(prepend, dir)
	}
	if len(prepend) == 0 {
		if pathIndex >= 0 {
			return env
		}
		// The child env has no PATH entry of its own; give it the inherited one
		// so bare-command lookups still work.
		if strings.TrimSpace(oldPath) == "" {
			return env
		}
		return append(env, "PATH="+oldPath)
	}
	joined := strings.Join(prepend, string(os.PathListSeparator))
	if strings.TrimSpace(oldPath) != "" {
		joined += string(os.PathListSeparator) + oldPath
	}
	if pathIndex >= 0 {
		out := make([]string, len(env))
		copy(out, env)
		out[pathIndex] = pathKey + "=" + joined
		return out
	}
	return append(env, "PATH="+joined)
}

// EnsurePortablePythonAlias creates python3.exe beside the bundled python.exe.
// Scripts, Makefiles and MCP servers routinely call python3; without the alias
// those calls fall through to the Microsoft Store alias on Windows.
func EnsurePortablePythonAlias() {
	if runtime.GOOS != "windows" {
		return
	}
	python := PortablePythonPath()
	if python == "" {
		return
	}
	alias := filepath.Join(filepath.Dir(python), "python3.exe")
	if st, err := os.Stat(alias); err == nil && !st.IsDir() {
		return
	}
	if err := os.Link(python, alias); err == nil {
		return
	}
	src, err := os.Open(python)
	if err != nil {
		return
	}
	defer src.Close()
	dst, err := os.OpenFile(alias, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(alias)
		return
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(alias)
	}
}

func resolvePortableRoot(configDir string) string {
	for _, dir := range []string{configDir, executableDir(), cwdDir()} {
		if dirHasPortableRuntime(dir) {
			return dir
		}
	}
	return configDir
}

func dirHasPortableRuntime(dir string) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return false
	}
	for _, rel := range []string{
		filepath.Join("python", "python.exe"),
		filepath.Join("node", "node.exe"),
	} {
		if st, err := os.Stat(filepath.Join(dir, rel)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func portableRuntimeRoots() []string {
	var roots []string
	seen := make(map[string]struct{})
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(dir))
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		roots = append(roots, dir)
	}
	add(PortableRuntimeRoot())
	add(executableDir())
	add(cwdDir())
	return roots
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

func regularFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// rebaseBundledRuntime re-roots a bundled runtime binary path onto the current
// installation. A copied or renamed portable package keeps the old absolute
// path in config.yaml; the matching binary beside the current config directory
// is the interpreter the package actually ships.
func rebaseBundledRuntime(configDir, path, dirName, binaryName string) string {
	if strings.TrimSpace(configDir) == "" || strings.TrimSpace(path) == "" {
		return ""
	}
	if !strings.EqualFold(filepath.Base(filepath.Dir(path)), dirName) ||
		!strings.EqualFold(filepath.Base(path), binaryName) {
		return ""
	}
	candidate := filepath.Join(configDir, dirName, binaryName)
	if regularFile(candidate) {
		return candidate
	}
	return ""
}

// PortableConfigPath converts an absolute path that points inside the current
// installation back into a path relative to the config directory. Portable
// packages resolve bundled runtime paths at startup; writing the resolved
// absolute path back to config.yaml would break the package when it is copied
// or renamed. Paths outside the installation are returned unchanged.
func PortableConfigPath(configPath, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || !filepath.IsAbs(value) {
		return value
	}
	configDir := filepath.Dir(configPath)
	if configDir == "" || configDir == "." {
		return value
	}
	if abs, err := filepath.Abs(configDir); err == nil {
		configDir = abs
	}
	rel, err := filepath.Rel(configDir, filepath.Clean(value))
	if err != nil {
		return value
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return value
	}
	// A bare file name directly in the config directory is not treated as
	// config-relative on load (it could be a PATH lookup), so keep it absolute.
	if !strings.ContainsAny(rel, `/\`) {
		return value
	}
	return rel
}

// applyPortableDefaults fills the Windows-only runtime paths that live beside
// config.yaml. Explicit config values win; only empty/default values are
// auto-detected.
func applyPortableDefaults(cfg *Config, configPath string) {
	if cfg == nil {
		return
	}
	configDir := filepath.Dir(configPath)
	setPortableRoot(resolvePortableRoot(configDir))

	pythonPath := strings.TrimSpace(expandEnvVar(cfg.Security.PythonPath))
	if pythonPath != "" && !filepath.IsAbs(pythonPath) && strings.ContainsAny(pythonPath, `/\`) {
		pythonPath = filepath.Join(configDir, pythonPath)
	}
	if pythonPath == "" && runtime.GOOS == "windows" {
		candidate := filepath.Join(configDir, "python", "python.exe")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			pythonPath = candidate
		} else if bundled := PortablePythonPath(); bundled != "" {
			pythonPath = bundled
		}
	}
	if filepath.IsAbs(pythonPath) && !regularFile(pythonPath) {
		// The package was copied or its directory was renamed: the stored
		// absolute path is stale. Use the bundled interpreter instead.
		if repaired := rebaseBundledRuntime(configDir, pythonPath, "python", "python.exe"); repaired != "" {
			pythonPath = repaired
		} else if bundled := PortablePythonPath(); bundled != "" && !strings.EqualFold(bundled, pythonPath) {
			pythonPath = bundled
		}
	}
	cfg.Security.PythonPath = pythonPath

	nodePath := strings.TrimSpace(expandEnvVar(cfg.AgentRuntime.NodePath))
	if nodePath == "" || strings.EqualFold(nodePath, "node") {
		candidate := filepath.Join(configDir, "node", "node.exe")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			nodePath = candidate
		} else if bundled := PortableNodePath(); bundled != "" {
			nodePath = bundled
		}
	} else if !filepath.IsAbs(nodePath) && strings.ContainsAny(nodePath, `/\`) {
		nodePath = filepath.Join(configDir, nodePath)
	}
	if filepath.IsAbs(nodePath) && !regularFile(nodePath) {
		if repaired := rebaseBundledRuntime(configDir, nodePath, "node", "node.exe"); repaired != "" {
			nodePath = repaired
		} else if bundled := PortableNodePath(); bundled != "" && !strings.EqualFold(bundled, nodePath) {
			nodePath = bundled
		}
	}
	cfg.AgentRuntime.NodePath = nodePath

	workerPath := strings.TrimSpace(expandEnvVar(cfg.AgentRuntime.WorkerPath))
	if workerPath != "" && !filepath.IsAbs(workerPath) && strings.ContainsAny(workerPath, `/\`) {
		workerPath = filepath.Join(configDir, workerPath)
	}
	cfg.AgentRuntime.WorkerPath = workerPath
}

// normalizeExternalMCPPython makes the bundled interpreter usable in Windows
// configs that say `python`, `python3` or their .exe forms. The bundled
// distribution only ships python.exe, and external MCP config expands ${VAR}
// before this runs.
func normalizeExternalMCPPython(server *ExternalMCPServerConfig, pythonPath string) {
	if server == nil || runtime.GOOS != "windows" {
		return
	}
	switch strings.ToLower(filepath.Base(server.Command)) {
	case "python", "python.exe", "python3", "python3.exe":
		if strings.TrimSpace(pythonPath) != "" {
			server.Command = pythonPath
			return
		}
		if strings.HasPrefix(strings.ToLower(filepath.Base(server.Command)), "python3") {
			// Never let a bare python3 hit the Microsoft Store alias.
			server.Command = "python"
		}
	}
}
