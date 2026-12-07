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
- Python 请使用 python（程序目录的便携 Python 已加入 PATH），不要使用 python3：Windows 上 python3 常是 Microsoft Store 的应用执行别名。复杂 Python 逻辑优先使用 execute-python-script 工具。
- 普通工具配方会直接启动二进制；如果工具未安装，错误信息会显示“找不到命令”，此时换用已安装的 Windows 工具或外部 MCP。
- 如需 POSIX 工具，可在已安装 Git Bash 的情况下显式调用 bash -lc "..."，但默认不要依赖它。`
}
