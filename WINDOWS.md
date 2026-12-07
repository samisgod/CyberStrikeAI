# Windows 原生便携运行

本项目现在支持在 Windows 10/11 x64 上**不使用 WSL** 原生运行。所有运行时数据都放在程序目录，`config.yaml` 也放在 `cyberstrike-ai.exe` 旁边。

## 目录布局

便携目录（整个目录一起复制/打包即可）：

```text
CyberStrikeAI\
  cyberstrike-ai.exe        # build-windows.cmd 生成
  run.cmd                   # 启动入口
  build-windows.cmd         # 构建入口（无 C 编译器要求）
  config.yaml               # 首次运行自动从 config.example.yaml 生成
  config.example.yaml
  web\static\               # 前端静态产物
  tools\ roles\ agents\ skills\ knowledge_base\
  runtime\pi\               # Pi Worker 源码与 .builds 构建产物
  python\                   # 便携 Python 3.12（含常用包）
  node\                     # 便携 Node.js 22.19+
  data\ log\ chat_uploads\ tmp\   # 运行时自动创建
```

`data/`、`log/`、`chat_uploads/`、`tmp/`、SQLite、Pi 会话、workspace、reduction 等全部以 **config.yaml 所在目录**为根，不再依赖启动时的当前目录。

## 前置条件

- Windows 10/11 x64
- Go 1.26.11+（仅构建时需要，已加入 PATH）
- 本目录已包含 `python\python.exe`（Python 3.12，便携版）
- 本目录已包含 `node\node.exe`（Node.js >= 22.19）；如果使用系统 Node，确保 `node --version` 可用
- 不需要 MinGW/MSVC：SQLite 已切换为纯 Go 驱动（`modernc.org/sqlite`），构建时默认 `CGO_ENABLED=0`

## 构建

```bat
build-windows.cmd
```

脚本会：

1. 把 `python\`、`python\Scripts\`、`node\` 前置到 PATH，并设置 `CYBERSTRIKE_PYTHON` / `CYBERSTRIKE_NODE`；
2. 以 `CGO_ENABLED=0` 编译 `cyberstrike-ai.exe`；
3. 使用 `node` + `npm` 构建 Pi Worker 到 `runtime\pi\.builds`。

如果不需要重新构建 Pi Worker，已存在的 `.builds` 会直接复用。

## 运行

```bat
run.cmd --http
```

或直接双击/运行 `cyberstrike-ai.exe`：

- 默认读取 `cyberstrike-ai.exe` 同目录的 `config.yaml`；
- 如果只有 `config.example.yaml`，首次启动会自动生成 `config.yaml`；
- 不带 `--http` 时按配置使用 HTTPS + 自签证书；本地试用建议 `run.cmd --http`；
- 首次启动会在终端输出 `ADMIN SETUP REQUIRED` 初始密码。

从任何其他目录启动也可以，例如：

```bat
E:\CyberStrikeAI\cyberstrike-ai.exe --http
```

数据仍会写到 `E:\CyberStrikeAI\`，不会写到当前目录。

## Python 集成

- 默认直接使用 `python\python.exe`，不创建 venv；
- `security.python_path` 留空时自动检测 `python\python.exe`；也可在 `config.yaml` 中显式指定；
- 运行时根目录按 **config.yaml 所在目录 → cyberstrike-ai.exe 所在目录 → 当前工作目录** 的顺序查找，因此 `-config` 指向数据目录时仍能使用 exe 旁的 `python\`；
- 所有 `command: python3` / `command: python` 的工具配方在 Windows 下由 Go 直接映射到便携 `python.exe`，不会调用系统解释器；
- Agent 的 `exec` / `execute`、Pi 本机工具和终端 API 会做两重保障：
  1. 命令首位的 `python`、`python3`、`python.exe`、`python3.x`、`py -3` / `py -3.x` 会被改写为便携解释器的绝对路径；
  2. 每个子进程启动时都会把 `python\`、`python\Scripts\`、`node\` 重新前置到 PATH，嵌套脚本、Makefile、子进程里的 `python` 也不会落到系统 Python。
- 启动时会自动在 `python\` 下创建 `python3.exe` 别名（硬链接，失败时复制），任何未被改写的 `python3` 调用也能命中便携解释器；
- 显式激活虚拟环境的命令（包含 `activate`、`VIRTUAL_ENV` 或 `python-envs`）不会被改写，venv 中的 `python` / `pip` 仍然优先；
- 启动日志会打印 `便携 Python 已启用` 及实际路径；如果没有找到，会打印告警，此时 shell 中的 `python` 才会回退到系统 PATH；
- 不要通过系统绝对路径调用 Python（如 `C:\Users\...\Python312\python.exe`），也不要用 `py -2`；
- 内置工具：
  - `execute-python-script`：在便携 Python / 指定 venv 中执行脚本；
  - `install-python-package`：向便携 Python / 指定 venv 安装包；
  - 自定义 `env_name` 的 venv 位于 `data\python-envs\<name>`。
- 已安装的常用包包括：`requests`、`httpx[http2,socks]`、`PyYAML`、`defusedxml`、`impacket`、`angr`、`pwntools`、`arjun`、`uro`、`bloodhound`、`mcp<2` 等。

手动安装/升级包：

```bat
python\python.exe -m pip install <package>
```

## Node / Pi 集成

- `agent_runtime.node_path` 留空或为 `node` 时，自动检测 `node\node.exe`；
- 如果 `runtime\pi\.builds` 已存在，启动时不需要 npm；
- 修改了 `runtime/pi` 源码后，重新运行 `build-windows.cmd`。

## Agent 命令执行

- Windows 下 `execute` / `exec` 默认使用 `cmd.exe /d /s /c`；
- 需要 PowerShell 时显式使用：
  ```bat
  powershell -NoProfile -NonInteractive -Command "..."
  ```
- 不要使用 `/bin/sh`、`/dev/null`、bash 的 `&` 后台语法；
- 系统提示会在 Windows 下自动追加上述平台说明；
- 任务进程隔离使用 Windows Job Object（启动日志显示 `backend: windows_job`）。

## 工具说明

- `tools\` 中的 Linux/Kali 专用二进制（如 `linpeas.sh`、`gdb`、`responder`、`msfconsole`）不会自动移植；未安装时对应工具会报“找不到命令”；
- 可以安装 Windows 版工具并放入 PATH，或在 `tools\` 中新增/修改 YAML；
- 14 个 `python3` 配方在 Windows 下由执行器直接映射到便携 `python.exe`；不要依赖系统 `python3`；
- `execute-python-script` / `install-python-package` 已改为 Go 内部工具，不再依赖 `/bin/bash`。

## 已知限制

- 交互式 PTY 终端接口 `GET /api/terminal/ws` 在 Windows 仍返回 501；非交互的 `/api/terminal/run`、`/api/terminal/run/stream` 正常；
- 一键更新在 Windows 上仍需手动重启服务（不会进程内 exec 自己）；
- Docker/Kali 镜像属于 Linux 容器，不属于“无 WSL 原生运行”路径；
- `python\` 约 2.5 GB，已加入 `.gitignore`，请随便携目录一起分发。

## 排错

- **启动提示 `go-sqlite3 requires cgo`**：说明用的是旧二进制，重新执行 `build-windows.cmd`；
- **Pi 启动失败**：确认 `node\node.exe --version` >= 22.19，且 `runtime\pi\.builds` 存在；
- **Python 工具找不到模块**：用 `python\python.exe -m pip install <package>` 安装，或复用内置包；
- **确认实际使用的解释器**：查看启动日志的 `便携 Python 已启用` 路径；在 Agent 中执行 `python -c "import sys;print(sys.executable)"` 应输出便携目录下的 `python.exe`；
- **端口被占用/防火墙**：检查 `config.yaml` 的 `server.host`/`server.port`，首次监听时允许 Windows 防火墙；
- **中文乱码**：程序会为 Python 子进程设置 UTF-8；cmd 内置命令仍受系统代码页影响；
- **路径过长**：建议启用 Windows 长路径支持（`LongPathsEnabled=1`），尤其是 `runtime\pi\.builds\...\node_modules`。
