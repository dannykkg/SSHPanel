<div align="center">

<img src="website/public/appicon.png" alt="SSHPanel" width="96" height="96" />

# SSHPanel

**按运行的服务管理你的服务器。**

面向 **macOS**（并提供 **Windows 预览版**）的本地优先图形化云主机工作台、独立加密 SSH Vault 与 AI Agent 零泄露鉴权网关。

[![License: AGPL v3](https://img.shields.io/badge/License-AGPLv3-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/dannykkg/SSHPanel?include_prereleases)](https://github.com/dannykkg/SSHPanel/releases)
[![Platforms](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20(Preview)-lightgrey)](#下载与安装)
[![Website](https://img.shields.io/badge/官网-SSHPanel-6c5cf6)](https://dannykkg.github.io/SSHPanel/)

[English](README.md) · **简体中文** · [官方网站](https://dannykkg.github.io/SSHPanel/) · [下载 Release](https://github.com/dannykkg/SSHPanel/releases/latest)

<br />

<img src="docs/images/hero-zh.png" alt="SSHPanel 工作台示意图" width="100%" />

</div>

---

## 为什么做 SSHPanel？

传统 SSH 客户端按 IP 和端口组织主机，连上去只有一个黑框终端。**SSHPanel** 把散落在多台服务器上的 **Nginx、PM2、Systemd、Git 仓库、Docker 容器、数据库与自定义脚本** 汇集到同一个工作台，**无需在目标服务器安装任何 Agent**，全部基于标准 SSH 直连完成。

同时，所有密码、SSH 私钥、数据库凭据与 Git Token 均保存在独立加密的本地 Vault（`Argon2id + AES-256-GCM`）中，并通过伴生命令 `sp` 让 **Claude Code、Cursor、Codex** 等 AI Agent 在你人工审批后安全连接服务器，全程零凭据泄露。

---

## 核心能力

- **工作台与服务组** — 跨主机卡片看板，按项目分组整理 Nginx / PM2 / Systemd / Git / 自定义服务，支持实时状态巡检、一键操作与选目录自动扫描添加。
- **独立加密 Vault** — 主密码经 `Argon2id` 派生密钥，使用 `AES-256-GCM` 整体加密存于本地 `vault.enc`，完全脱离 `~/.ssh` 与系统钥匙串；默认 15 分钟无操作自动锁定并擦除内存 `[]byte`。
- **AI Agent 纯 Vault 零泄露直连（`sp` CLI）** — 完整兼容 `sp ssh`、`sp scp`、`rsync -e "sp ssh"`：
  - 按主机与会话显式弹窗审批
  - 单次短命 `ag-*.sock` 代理（限签 2 次 / 15 秒自动销毁）
  - 5 秒一次性 `SSH_ASKPASS` 票据与零临时文件 `KnownHostsCommand` 主机指纹校验
- **全栈图形化运维与上下文终端**：
  - **SFTP 文件管理** — 拖拽传输、目录书签、2MB / 二进制安全保护、大日志文件按尾部增量查看
  - **Nginx 分块可视化配置** — 词法安全原位编辑、单块开关、源码双视图、`/tmp` 自动备份与 `nginx -t` 失败自动回滚
  - **Systemd / PM2 / Caddy / Supervisor / 防火墙 / Crontab** — 进程控制、Unit 分块查看与实时日志流
  - **Git 仓库部署** — 支持 Vault 私钥临时 Agent 转发与 Stdin 零泄露 Token 注入（私钥永不落盘远程服务器），拉取后联动重启服务
  - **内置数据库客户端** — 复用 SSH 隧道直连 MySQL、PostgreSQL、MongoDB 与 Redis
  - **Docker 与 Compose** — 容器、镜像、编排栈状态管理、日志查看与一键进 Shell
  - **本机与 Windows / WSL 监控** — CPU、内存、磁盘、网络与 GPU 实时图表与进程管理
  - **`⌘K` / `Ctrl+K` 全局命令面板 + `xterm.js` 底部终端** — 从任意目录或服务卡片打开终端即自动 `cd` 至对应工作目录
- **macOS 绕过本机 TUN** — 读取 Darwin 内核路由表自动识别真实物理网卡（`en0`/`en1`），通过 `IP_BOUND_IF` 与物理网卡独立 DNS 直连，不受 Clash / Surge 等 `utun` 代理与 Fake-IP 干扰。
- **端到端加密自建中继（Relay）** — 一键部署 `sp-relay` / `sp-node` 到自有中转机，随时安全连回家里 NAS 或内网机器，中继服务器全程仅转发密文。

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/dannykkg/SSHPanel/releases/latest)** 下载对应平台预编译包：

### macOS（Apple Silicon / Intel）

1. 下载 `SSHPanel-macOS-arm64.dmg`（M 系列芯片）或 `SSHPanel-macOS-amd64.dmg`（Intel 芯片）。
2. 打开 `.dmg` 镜像，将 `SSHPanel.app` 拖入 `Applications`（应用程序）。
3. 开源预编译包暂未进行 Apple 开发者公证，首次打开若提示“已损坏，无法打开”，在终端执行一次解除隔离属性即可：
   ```bash
   xattr -cr /Applications/SSHPanel.app
   ```
4. *（可选）* 在应用内 **AI Agent** 页面一键安装 `sp` 命令行软链（或手动软链 `/Applications/SSHPanel.app/Contents/MacOS/sp` 到 `PATH`）。

### Windows（x64 / ARM64 · 预览版）

> **实验性说明**：目前主力开发与日常重度使用均在 macOS 上完成，Windows 预编译包由 GitHub Actions 自动构建，尚未在真机上完成深度测试，欢迎 Windows 用户体验并提交 Issue 反馈。
>
> **当前平台差异**：本机终端 PTY、Touch ID 解锁与绕过本机 TUN 目前仅支持 macOS。

1. 下载 `SSHPanel-Windows-x64.zip`（或 `SSHPanel-Windows-arm64.zip`）。
2. 解压到任意目录（保持 `SSHPanel.exe`、`sp.exe` 和 `relay/` 文件夹同目录），双击运行 `SSHPanel.exe`。
3. 如遇 Windows SmartScreen 提示未知发布者，点击 **更多信息 → 仍要运行**，或按下方步骤自行从源码编译。

---

## 本地开发与源码构建

### 环境依赖

- **Go** `1.26+`
- **Node.js** `22+`
- **Wails v2 CLI**：`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3`

### macOS

```bash
# 开发模式（热重载）
./start.sh dev

# 运行全部 Go 测试与前端 TypeScript 类型检查
./start.sh test

# 生产构建（SSHPanel.app + sp CLI + 内置 Linux Relay 资源）
./start.sh build

# 安装到 /Applications 并软链 sp 命令
./start.sh install
```

### Windows（PowerShell）

```powershell
# 生产构建（默认 amd64；ARM64 加 -Arch arm64，生成安装包加 -NSIS）
.\build-windows.ps1

# 运行测试
.\build-windows.ps1 -Action test
```

详细架构设计与开发规范请参阅 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 与 [docs/DEV_SPEC.md](docs/DEV_SPEC.md)。

---

## 安全说明

- **无账号、无云同步、无遥测**：应用不向任何第三方服务器上传你的主机信息或凭据。
- **凭据完全本地加密**：所有密钥仅保存在系统应用数据目录的 `vault.enc` 中，采用 `Argon2id + AES-256-GCM` 加密。
- **全量开源可审计**：Vault、SSH 连接池、AI Agent 网关与 Relay 代码全部公开透明，欢迎审计与贡献。

---

## 开源协议

本项目基于 **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)** 协议开源。

> 个人与企业日常自用均完全免费；仅当你修改源码并重新分发或对外提供网络服务时，才需要按 AGPL-3.0 开源对应修改。
