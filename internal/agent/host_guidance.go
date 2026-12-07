package agent

import "runtime"

// WindowsHostGuidance is appended to the single-agent system prompt on
// Windows. Pi's local execute tool uses cmd.exe there, so POSIX-only examples
// would fail even though the rest of the agent works normally.
func WindowsHostGuidance() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	return `本机执行环境（Windows）：
- execute / exec 默认通过 cmd.exe /d /s /c 执行；请使用 Windows 命令（dir、type、where、copy、move、del、mkdir、findstr 等），不要使用 /bin/sh、/dev/null、bash 的 & 后台语法。
- 需要 PowerShell 时，显式使用：powershell -NoProfile -NonInteractive -Command "..."。
- Python 请直接使用 python：python3、python.exe、py -3 等命令首位的启动器会被自动映射到程序目录的便携 Python；不要通过系统绝对路径调用 Python。复杂 Python 逻辑优先使用 execute-python-script 工具。显式 activate 虚拟环境后，venv 中的 python 仍然优先。
- 普通工具配方会直接启动二进制；如果工具未安装，错误信息会显示“找不到命令”，此时换用已安装的 Windows 工具或外部 MCP。
- 如需 POSIX 工具，可在已安装 Git Bash 的情况下显式调用 bash -lc "..."，但默认不要依赖它。`
}
