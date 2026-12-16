# SSHPanel

macOS 自用的图形化个人云电脑工作台 + 独立加密 SSH Vault + AI Agent 鉴权网关。

## 核心能力
- **我的工作台与服务组**：跨主机卡片看板，按分组整理关注的 Nginx / PM2 / Systemd / Git / 自定义服务，支持选主机自动扫描目录与脚本联动添加。
- **独立加密 Vault**：密码、SSH 私钥、Git 凭据经 `Argon2id + AES-256-GCM` 整体加密存于本地 `vault.enc`，脱离 `~/.ssh` 与系统钥匙串，15 分钟无操作自动锁定并擦除内存 `[]byte`。
- **macOS 绕过本机 TUN**：基于 Darwin 内核路由表自动识别真实活跃物理网卡（如 `en1`/`en0`），结合 `IP_BOUND_IF` 与物理网卡独立 DNS 直连，不受本机 Clash / Surge 等 `utun` 影响。
- **图形化运维与兜底终端**：
  - SFTP 文件管理（含 2MB / 二进制安全保护与大文件末尾日志查看）
  - Nginx 词法安全原位分块配置（支持单块开关、常用模块插入、源码双视图、`/tmp` 备份与 `nginx -t` 失败自动回滚）
  - Systemd（含 `[Unit]/[Service]/[Install]` 分块查看）与 PM2 进程管理
  - Git 代码仓库（支持 Vault SSH 私钥临时 Agent 转发、Stdin 零泄露 Token 注入、URL 协议自动对齐与拉取后联动重启）
  - 底部 `xterm.js` 上下文交互终端（自动 `cd` 至对应目录）与 `⌘K` 全局命令面板
- **AI Agent 纯 Vault 直连 (`sp`)**：单次短命 `ag-*.sock`（限签 2 次 / 15 秒即焚）、5 秒一次性 `SSH_ASKPASS` 票据与 `KnownHostsCommand` 零临时文件指纹校验，完整兼容 `sp ssh`、`sp scp`、`rsync -e "sp ssh"`。

## 本地开发与构建

```bash
# 开发模式（热重载）
$(go env GOPATH)/bin/wails dev

# 运行全部 Go 自动化测试
go test -v ./...

# 生产构建 macOS 应用与 sp 命令行
$(go env GOPATH)/bin/wails build -clean
go build -o bin/sp ./cmd/sp
cp bin/sp build/bin/SSHPanel.app/Contents/MacOS/sp
```

详细架构与工程规范见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 与 [docs/DEV_SPEC.md](docs/DEV_SPEC.md)。
