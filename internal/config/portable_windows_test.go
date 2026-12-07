//go:build windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func snapshotPortableEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"PATH", "CYBERSTRIKE_ROOT", "CYBERSTRIKE_PYTHON", "CYBERSTRIKE_NODE",
		"PYTHONUTF8", "PYTHONIOENCODING",
	} {
		t.Setenv(key, os.Getenv(key))
	}
	previous := PortableRuntimeRoot()
	t.Cleanup(func() { setPortableRoot(previous) })
}

func writeFixtureFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("stub"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestApplyPortableDefaultsRepairsRenamedInstall(t *testing.T) {
	snapshotPortableEnv(t)
	t.Setenv("CYBERSTRIKE_NODE", "")
	t.Setenv("CYBERSTRIKE_PYTHON", "")
	root := t.TempDir()
	node := filepath.Join(root, "node", "node.exe")
	python := filepath.Join(root, "python", "python.exe")
	writeFixtureFile(t, node)
	writeFixtureFile(t, python)

	staleRoot := filepath.Join(t.TempDir(), "old-install")
	cfg := &Config{}
	cfg.AgentRuntime.NodePath = filepath.Join(staleRoot, "node", "node.exe")
	cfg.Security.PythonPath = filepath.Join(staleRoot, "python", "python.exe")

	applyPortableDefaults(cfg, filepath.Join(root, "config.yaml"))

	if cfg.AgentRuntime.NodePath != node {
		t.Fatalf("stale node path was not repaired: %q, want %q", cfg.AgentRuntime.NodePath, node)
	}
	if cfg.Security.PythonPath != python {
		t.Fatalf("stale python path was not repaired: %q, want %q", cfg.Security.PythonPath, python)
	}
}

func TestApplyPortableDefaultsResolvesRelativeNodePath(t *testing.T) {
	snapshotPortableEnv(t)
	root := t.TempDir()
	node := filepath.Join(root, "node", "node.exe")
	writeFixtureFile(t, node)

	cfg := &Config{}
	cfg.AgentRuntime.NodePath = filepath.Join("node", "node.exe")

	applyPortableDefaults(cfg, filepath.Join(root, "config.yaml"))

	if cfg.AgentRuntime.NodePath != node {
		t.Fatalf("relative node path = %q, want %q", cfg.AgentRuntime.NodePath, node)
	}
}

func TestPortableConfigPathKeepsInstalledPathsRelocatable(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "config.yaml")

	if got := PortableConfigPath(configPath, filepath.Join(root, "node", "node.exe")); got != filepath.Join("node", "node.exe") {
		t.Fatalf("node path = %q", got)
	}
	if got := PortableConfigPath(configPath, filepath.Join(root, "runtime", "pi", "dist", "worker.js")); got != filepath.Join("runtime", "pi", "dist", "worker.js") {
		t.Fatalf("worker path = %q", got)
	}
	if got := PortableConfigPath(configPath, "node"); got != "node" {
		t.Fatalf("sentinel path changed: %q", got)
	}
	outside := filepath.Join(t.TempDir(), "custom", "node.exe")
	if got := PortableConfigPath(configPath, outside); got != outside {
		t.Fatalf("external path changed: %q, want %q", got, outside)
	}
	direct := filepath.Join(root, "node.exe")
	if got := PortableConfigPath(configPath, direct); got != direct {
		t.Fatalf("bare file in config dir changed: %q, want %q", got, direct)
	}
}

func TestPreparePortableEnvPrefersBundledRuntime(t *testing.T) {
	snapshotPortableEnv(t)
	root := t.TempDir()
	python := filepath.Join(root, "python", "python.exe")
	node := filepath.Join(root, "node", "node.exe")
	writeFixtureFile(t, python)
	writeFixtureFile(t, node)

	PreparePortableEnv(root)

	if got := PortablePythonPath(); got != python {
		t.Fatalf("PortablePythonPath = %q, want %q", got, python)
	}
	if got := PortableNodePath(); got != node {
		t.Fatalf("PortableNodePath = %q, want %q", got, node)
	}
	if _, err := os.Stat(filepath.Join(root, "python", "python3.exe")); err != nil {
		t.Fatalf("python3.exe alias was not created: %v", err)
	}
	parts := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))
	if len(parts) == 0 || !strings.EqualFold(parts[0], filepath.Join(root, "python")) {
		t.Fatalf("bundled python dir is not first on PATH: %q", os.Getenv("PATH"))
	}

	// Repeated startup must not stack duplicate PATH entries.
	PreparePortableEnv(root)
	count := 0
	for _, part := range strings.Split(os.Getenv("PATH"), string(os.PathListSeparator)) {
		if strings.EqualFold(part, filepath.Join(root, "python")) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("bundled python dir appears %d times on PATH", count)
	}
}

func TestPreparePortableEnvHonorsExplicitInterpreter(t *testing.T) {
	snapshotPortableEnv(t)
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "python", "python.exe"))
	custom := filepath.Join(root, "custom", "python.exe")
	writeFixtureFile(t, custom)
	t.Setenv("CYBERSTRIKE_PYTHON", custom)

	PreparePortableEnv(root)

	if got := PortablePythonPath(); got != custom {
		t.Fatalf("PortablePythonPath = %q, want explicit %q", got, custom)
	}
}

func TestEnsurePortablePathEnvPreservesKeyAndOrder(t *testing.T) {
	snapshotPortableEnv(t)
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "python", "python.exe"))
	PreparePortableEnv(root)

	env := EnsurePortablePathEnv([]string{"Path=C:\\Windows", "FOO=bar"})
	if len(env) != 2 {
		t.Fatalf("unexpected env: %v", env)
	}
	if !strings.HasPrefix(env[0], "Path=") {
		t.Fatalf("PATH key case was not preserved: %q", env[0])
	}
	if !strings.Contains(env[0], filepath.Join(root, "python")) {
		t.Fatalf("bundled python dir missing from child env: %q", env[0])
	}
	// Already-present dirs are not duplicated.
	env = EnsurePortablePathEnv(env)
	if count := strings.Count(env[0], filepath.Join(root, "python")); count != 1 {
		t.Fatalf("bundled python dir appears %d times after second call: %q", count, env[0])
	}

	// An explicit child environment without PATH still gets one.
	bare := EnsurePortablePathEnv([]string{"FOO=bar"})
	if len(bare) != 2 || !strings.HasPrefix(bare[1], "PATH=") {
		t.Fatalf("child env without PATH was not repaired: %v", bare)
	}
	if !strings.Contains(bare[1], filepath.Join(root, "python")) {
		t.Fatalf("repaired PATH does not contain the bundled python dir: %q", bare[1])
	}
}
