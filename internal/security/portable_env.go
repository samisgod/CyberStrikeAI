package security

import (
	"os"
	"os/exec"
	"runtime"

	"cyberstrike-ai/internal/config"
)

// ApplyPortableRuntimeEnv puts the bundled runtime directories (python,
// python\Scripts, node) at the front of a child process PATH. Every shell and
// tool spawn applies it so a bare `python` resolves to the portable interpreter
// even if the server process PATH was changed after startup, and so tools that
// shell out internally (scripts, Makefiles, MCP servers) see the same runtime.
func ApplyPortableRuntimeEnv(cmd *exec.Cmd) {
	if cmd == nil || runtime.GOOS != "windows" {
		return
	}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = config.EnsurePortablePathEnv(cmd.Env)
}
