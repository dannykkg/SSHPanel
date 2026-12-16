# SSHPanel 可执行开发规范（DEV_SPEC · 审核修订版 v1.1）

> 本文档是 [ARCHITECTURE.md](ARCHITECTURE.md) 的工程落地规范，已针对**协议可行性、安全边界、macOS 路由机制、生产配置防毁坏与异常逻辑闭环**完成全面审核修订。
> 界面视觉与交互以原型 v3（`sshpanel-prototype.html`）为基准，开发时 **1:1 还原原型风格、布局密度与极简文案**。

---

## 一、 界面设计规范（还原原型 v3 风格）

开发前端（React + TypeScript + Tailwind CSS）时严格遵守以下视觉基准，避免回退成“边框堆砌的传统后台模板”：

### 1. 整体气质与色彩系统
- **macOS 原生桌面感**：
  - 使用 Wails `mac.TitleBarHiddenInset()`，窗口左上角红黄绿三点嵌入左侧栏顶部 `52px` 拖拽区（`--wails-draggable: drag`）。
  - 左侧栏固定宽 `236px`（窄窗口可折叠），右侧主画布带极淡的紫蓝径向氛围光（主强调色 `#7c6cff`，辅光 `#38bdf8`），支持明暗主题自适应。
- **克制的表面层次与发丝边框**：
  - 表面层级采用低对比度阶梯（`s1: 3%` / `s2: 5.5%` / `s3: 9%` 前景混色），边框统一使用 `8%` 透明发丝线（`--line`），悬停提升至 `14%`。
  - 卡片圆角 `16px`，微阴影 + 悬停 `translateY(-2px)` 轻浮效果；弹窗与 `⌘K` 面板使用 `20px` 圆角 + `backdrop-filter: blur(14px)` 毛玻璃遮罩。
- **代码区与终端始终深色**：
  - 无论系统处于浅色还是深色模式，Nginx 分块/源码编辑框、Systemd Unit 查看框、日志弹窗和底部 `xterm.js` 终端**固定使用深色面板**（`#0c0e13` / `#0b0d12`），配语法高亮。

### 2. 图标、状态与信息降噪
- **彩色圆角图标块（Icon Tile）**：用色彩编码取代冗余文字标签——
  - Nginx `#10b981`（翠绿）、PM2 `#6366f1`（靛蓝）、Systemd `#f59e0b`（琥珀）、Git `#f97316`（橙）、自定义服务 `#a855f7`（紫）；主机支持自定义主题色。
- **悬停显露次要操作（Hover Reveal）**：
  - 卡片移除、文件行编辑/下载/删除、Systemd/PM2 的日志/分块/收藏/停止、AI 授权行的“测试”按钮，**默认隐藏，鼠标悬停整行时淡入**，仅常驻最核心的 1–2 个主动作。
- **去技术黑话文案原则**：
  - 主界面用直白短语（如 **`en1 直连`** 动态显示真实物理网卡名、`密钥代签`、`一次性密码`、`Vault 密钥转发`），把 `AES-256-GCM`、`SSH_AUTH_SOCK`、`IP_BOUND_IF` 等底层术语退居 Tooltip 或锁屏底注。

### 3. 核心页面结构与全局快捷方式
1. **全局顶栏（`52px`）**：左面包屑 + 中央 **`⌘K` 命令面板触发条** + 右侧物理网卡状态胶囊（如 `en1 直连`，仅检测到本机存在活跃 `utun*` 时高亮提示）、终端开关（`⌃\``）、`+ 添加服务` 主按钮。
2. **工作台首页**：时段问候语 + 一句话概况 → 横向主机概览卡片（CPU / 内存 / 磁盘进度条与实时延迟，离线主机清晰降级显示而不阻塞页面）→ 分段控件切换服务组 → 关注服务卡片网格。
3. **主机详情页**：大图标主机头 + `绕过 TUN` 滑动开关 + 4 格指标卡（CPU / 内存 / 磁盘 / 延迟折线图）→ 下划线式 Tab（`文件` / `Nginx` / `Systemd` / `PM2` / `代码仓库` / `更多`）。
4. **`⌘K` 命令面板**：支持键盘 `↑↓` 选择、`↵` 直达任意主机/服务/打开终端/锁定 Vault、`Esc` 关闭。
5. **底部抽屉终端**：默认收起，高度可拖拽调节（默认 `270px`），从任意目录或服务卡片点“终端”时自动弹起并切换主机 + `cd` 至对应路径；顶栏带快捷命令胶囊（`ls -la` / `df -h` / `ss -tulpn` / `pm2 list`）。

---

## 二、 本地存储与独立加密 Vault 规范（逻辑闭环修订）

采用**非敏感元数据与加密保险箱双文件分离**，无 CGo/SQLite 迁移负担。所有文件位于 `~/Library/Application Support/SSHPanel/`（目录权限 `0700`，文件权限 `0600`），写入统一加进程内互斥锁并采用「同目录临时文件 + `fsync` + `os.Rename` 原子替换」。

### 1. 文件划分
| 文件 | 内容 | 加密状态 |
| :--- | :--- | :--- |
| `state.json` | 主机非敏感元数据（ID、唯一别名、名称、地址、端口、用户、认证类型、绕过 TUN、允许 AI、主题色、收藏书签、**`hostKeyPub` 服务端公钥完整行**）、服务组列表、工作台卡片（含自定义服务的 `statusCmd`）、Git 仓库绑定配置、全局设置（AI 总开关、自动锁定分钟数） | 明文 JSON（零密码/零私钥） |
| `vault.enc` | 所有主机的登录密码 / SSH 私钥 PEM / 私钥口令 + Vault 托管的 Git SSH 私钥 / GitHub·Gitee PAT Token | `Argon2id` + `AES-256-GCM` 整体加密 |

### 2. Vault 三态生命周期与内存擦除（修复 `string` 不可清零与活跃任务误锁问题）
- **明确三态状态机**：
  1. `uninitialized`（`vault.enc` 不存在）：首次启动展示「创建主密码（含二次确认）」引导页；初始化后创建空 `vault.enc` 并进入 `unlocked`。
  2. `locked`（`vault.enc` 已存在但内存未持有密钥）：展示毛玻璃解锁遮罩。
  3. `unlocked`：正常操作态。**所有涉及 SSH 连接、凭证读取、服务控制的 Go 绑定方法统一前置 `requireUnlocked()` 守卫**，锁定态下一律拒绝调用。
- **`vault.enc` 格式与主密码修改**：
  ```json
  {
    "version": 1,
    "kdf": "argon2id",
    "salt": "<base64 16B 随机盐>",
    "argon2": { "time": 3, "memoryKB": 65536, "threads": 4 },
    "nonce": "<base64 12B 随机每次写入重生成>",
    "ciphertext": "<base64 AES-256-GCM 密文>"
  }
  ```
  *注：每次保存 `vault.enc` 必须重新生成随机 12B `nonce`（严禁在相同派生密钥下复用 GCM Nonce）；提供 `ChangeMasterPassword(oldPwd, newPwd)` 重新生成 `salt` 与 `nonce` 重加密落盘。*
- **内存安全类型约束（必须用 `[]byte`）**：
  - Go 的 `string` 不可变，无法在锁定时擦除内存。内存结构体中主密钥 `masterKey` 及所有密码、PEM 私钥、口令、PAT Token **在 Go 内存中一律以 `[]byte` 存储**（仅在单次握手/签名的局部作用域内解析使用）。
- **防误锁的活跃度判定与锁定清理**：
  - **活跃度来源**：① 前端鼠标/键盘交互节流心跳（每 30s 至多上报一次 `TouchActivity()`）；② 正在进行的 SFTP 上传/下载任务；③ 底部终端 PTY 有输入输出；④ 本地 `sp` 产生新鉴权请求。**只要任一通道活跃即重置 15 分钟倒计时**，绝不在传大文件或终端操作中途突然锁屏。
  - **触发锁定时（手动锁定或真闲置超时）**：
    1. 遍历并对所有敏感 `[]byte` 执行 `clear()` 置零，置空指针；
    2. 立即关闭所有短命 `agent-*.sock`，`vault.sock` 拒绝一切后续请求；
    3. 关闭 `sshpool` 中全部活跃 `*ssh.Client` / `*sftp.Client` / PTY 会话，并向前端发送 `vault:locked` 事件切回锁屏页。

### 3. 核心数据模型（补齐 `statusCmd` 与主机指纹）
```go
type HostMeta struct {
    ID         string   `json:"id"`
    Alias      string   `json:"alias"`      // 唯一简短别名，仅限 [a-zA-Z0-9_-]，供 sp ssh <alias> 使用
    Name       string   `json:"name"`
    Host       string   `json:"host"`
    Port       int      `json:"port"`
    Username   string   `json:"username"`
    AuthType   string   `json:"authType"`   // "ssh_key" | "password"
    BypassTun  bool     `json:"bypassTun"`
    AllowAgent bool     `json:"allowAgent"`
    Hue        string   `json:"hue"`
    Bookmarks  []string `json:"bookmarks"`
    HostKeyPub string   `json:"hostKeyPub"` // 格式: "<key-type> <base64-key>"，首次连接确认后锁定
}

type WorkbenchItem struct {
    ID         string      `json:"id"`
    Title      string      `json:"title"`
    GroupID    string      `json:"groupId"`
    HostID     string      `json:"hostId"`
    Kind       string      `json:"kind"`       // "nginx" | "pm2" | "systemd" | "git" | "custom"
    Target     string      `json:"target"`     // conf路径 / pm2名 / unit名 / gitRepoId / 自定义标识
    Workdir    string      `json:"workdir"`
    Endpoint   string      `json:"endpoint"`
    Note       string      `json:"note"`
    CustomCmds *CustomCmds `json:"customCmds,omitempty"`
}

type CustomCmds struct {
    StatusCmd  string `json:"statusCmd"`  // 必填（向导自动生成如 pgrep -f xxx），退出码 0 视为运行中
    StartCmd   string `json:"startCmd"`
    StopCmd    string `json:"stopCmd"`
    RestartCmd string `json:"restartCmd"`
    LogPath    string `json:"logPath"`
}
```

---

## 三、 核心后端工程实现规范（消除协议与系统深坑）

### 1. macOS 绕过本机 TUN（`internal/netdial` · 路由表级精确识别）
摒弃“按名字盲猜 `en0`”的不严谨做法（多网卡/扩展坞 Mac 上活跃物理网卡常为 `en1`、`en5` 等）：
1. **通过内核路由表定位真实物理默认网关网卡**：
   - 使用 `golang.org/x/net/route`（`route.FetchRIB(syscall.AF_INET, syscall.NET_RT_DUMP, 0)`）直接读取 Darwin 内核路由表（微秒级、零子进程开销）。
   - 筛选目标为 `0.0.0.0/0`（默认路由）、包含 `RTF_UP | RTF_GATEWAY` 标志、且接口名**不属于**虚拟/隧道接口（排除 `utun*`、`ppp*`、`ipsec*`、`lo*`、`awdl*`、`llw*`、`bridge*`、`anpi*`、`gif*`、`stf*`）的物理接口（包含被 TUN 压制为 `RTF_IFSCOPE` 作用域默认路由的物理网卡，如 `en1`），提取其 `iface.Name`、`iface.Index` 以及是否同时具备全局 IPv6 默认路由。
2. **协议族匹配与防 Fake-IP DNS 解析**：
   - **防 IPv6 死等**：若该物理网卡无全局 IPv6 默认路由（国内常见纯 IPv4 宽带），强制只解析 `A` 记录并使用 `"tcp4"` 拨号；仅在物理网卡具备双栈默认路由时才允许 IPv6。
   - **直连 DNS**：当 `Host` 为域名时，使用 `Control` 绑定了 `IP_BOUND_IF = iface.Index` 的 UDP/TCP Dialer 向 `223.5.5.5:53`（超时 2s 自动回退 `1.1.1.1:53`）查询真实 IP，彻底绕过代理软件的 `198.18.0.0/15` Fake-IP。
3. **TCP 绑定物理网卡与虚拟组网冲突诊断**：
   - `net.Dialer.Control` 对 IPv4 Socket 设置 `syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_BOUND_IF, iface.Index)`（若走 IPv6 则设 `IPV6_BOUND_IF`）。
   - **边界诊断**：若开启 `BypassTun` 后连接超时，且目标 IP 属于 `100.64.0.0/10`（Tailscale/CGNAT）或非当前物理网段的私有内网地址，错误信息明确提示：*「目标地址可能是组网/VPN 内网地址，请尝试关闭该主机的“绕过 TUN”」*。

### 2. SSH/SFTP 连接池、`$PATH` 补齐与非阻塞状态刷新（`internal/sshpool`）
1. **非交互式 Shell 环境 `$PATH` 兜底（解决 `pm2/nginx: command not found`）**：
   - 远端非登录 `ssh.Session.Run` 默认不加载 `~/.bashrc` / `~/.nvm`，常找不到 `pm2`、`node` 或 `/usr/sbin/nginx`。
   - 所有后台业务命令统一由 `Exec(ctx, hostId, workdir, cmd)` 封装：
     ```sh
     export PATH="$PATH:/usr/local/sbin:/usr/local/bin:/usr/sbin:/sbin:$HOME/.local/bin:$HOME/.volta/bin"
     if [ -d "$HOME/.nvm/versions/node" ]; then
       NVM_BIN="$(ls -d "$HOME/.nvm/versions/node"/*/bin 2>/dev/null | tail -n 1)"
       [ -n "$NVM_BIN" ] && export PATH="$NVM_BIN:$PATH"
     fi
     cd '<escaped_workdir>' && <cmd>
     ```
     *（注：直接挂载最新 NVM `bin` 目录比 `. nvm.sh` 快 10 倍以上，避免每次点按钮耗时 500ms 加载 `nvm.sh`！）*
2. **主机指纹（TOFU）首次确认闭环**：
   - 新增/编辑主机点击保存时（或首次连接 `HostKeyPub == ""` 时），若未记录公钥，向前端返回指纹确认事件/弹窗（或首次自动 TOFU 落盘写入 `state.json`）；后续连接严格比对 `HostKeyPub`，不一致立即阻断并告警。
3. **精准 CPU 差分与零开销延迟测量**：
   - `/proc/stat` 是开机累计时间片，不能单次读数算百分比：Go 内存按主机缓存上一次 `(totalJiffies, idleJiffies)`，首次打开主机时相隔 `250ms` 采样两次得出初值，之后每 5s 与上次快照做 `Δ` 差分得出真实瞬时 CPU 占用率。
   - **延迟（RTT）测量**：直接测量在已建 `*ssh.Client` 上执行 `client.SendRequest("keepalive@openssh.com", true, nil)` 的往返耗时，零新建连接开销。
4. **工作台首页“秒开 + 按主机并发聚合刷新”**：
   - 打开工作台首页时，`ListHosts()` 与 `ListWorkbench()` 立即返回本地 `state.json` 数据（卡片初始状态为 `checking`），界面 `< 10ms` 渲染完成。
   - 随后异步触发 `RefreshAllStatus()`：按 `hostId` 分组并发连接各主机（单机拨号超时 5s，某台机器关机仅将该机器及名下卡片标为 `离线`，绝不拖慢其它机器），每台主机只发 **1 条聚合探测脚本** 一次性取回 CPU/内存/磁盘 + 该主机所有已挂载卡片的状态（`systemctl is-active` / `pm2 jlist` / `git rev-list` / 自定义 `statusCmd`），逐台通过 `host:metrics` 与 `workbench:status` 事件流式更新 UI。
5. **SFTP 大文件与二进制保护**：
   - `ReadTextFile` 先执行 `sftp.Stat()`：若文件 `> 2MB` 拒绝全量加载进编辑器（提示下载或切换为“查看末尾 1000 行日志”）；读取前 `512` 字节若包含 `\x00` 判定为二进制文件并拦截提示，防止 WebView 内存溢出卡死。

### 3. Nginx 原位顺序分块解析与防毁坏事务回写（`internal/services/nginx`）
针对真实线上配置（含 Certbot 单文件双 `server {}`、`upstream {}`、正则 `{4}`、字符串内 `;`）做严格防毁坏设计：
1. **带引号与注释状态机的词法扫描器（Lexer）**：
   - 实现轻量状态机跟踪单引号 `'...'`、双引号 `"..."`（含 `\"` 转义）及 `#` 行注释，仅在非字符串、非注释上下文中计数 `{` `}` 与语句结束符 `;`，确保 `location ~ "^/p/[0-9]{4}$"` 或 `add_header CSP "a; b"` 绝不切错。
   - 若原文件括号本身不闭合或存在无法识别的复杂宏，**自动降级为「纯源码编辑模式」**并提示用户，绝不强行拆块写坏文件。
2. **原位顺序切片（In-place Sequential Slicing，严禁打乱重排）**：
   - **保留完整文件拓扑**：按原文件出现顺序识别所有顶层节点（如 `upstream`、`map`、`server #1 (443)`、`server #2 (80 跳转)`）。若单文件含多个 `server {}`，界面顶部切换或分段展示各 `server` 块，写回时完整保留所有非当前编辑的顶层块与前导注释。
   - **Server 内部顺序成块**：在单个 `server {}` 内不跨位置抽离重排指令，仅将**连续相邻**的同类指令归为一块（连续的 `listen/server_name/root/index` → `监听与域名`；连续的 `ssl_*` → `SSL 证书`；每个 `location ... {}` → 独立路由块；其余连续指令 → `通用指令块`）。
3. **可逆停用标记**：
   - 停用某块时，写回为 `# [sshpanel:block:off:<type>:<title>]` 包裹的逐行 `# [sshpanel:off] <原代码>`；再次解析时精准还原为 `enabled: false` 的模块卡片。
4. **安全备份位置与 `nginx -t` 失败自动回滚（关键运维防坑）**：
   - **严禁**将备份文件以 `.conf` 结尾存放在 `/etc/nginx/conf.d/` 目录内（否则 `include conf.d/*.conf` 会把备份一并加载导致 `duplicate listen/server_name` 崩溃！）。备份统一写入 `/tmp/.sshpanel_nginx_<sha1>.bak`。
   - 点击「保存并重载」采用**原子预检事务**：备份原文件到 `/tmp` → 写入新内容 → 执行 `nginx -t` → **若校验通过**则执行 `nginx -s reload`；**若 `nginx -t` 报错**，立即将 `/tmp` 备份自动回滚恢复到原路径（保证线上磁盘配置始终处于合法状态），并将 `nginx -t` 错误详情展示在前端供用户继续修改内存草稿。

### 4. Git 代码仓库拉取与零泄露凭据注入（`internal/services/git`）
彻底修复 `GIT_ASKPASS` 无脚本不可行、`sshd` 拒绝环境变量、`/proc/<pid>/cmdline` 泄露 Token 以及 `ssh.Client` 重复注册通道崩溃等四大问题：

1. **前置检查：Remote URL 协议与鉴权方式自动对齐**：
   - 读取仓库 `git remote get-url origin`：
     - 若用户选「Vault 密钥转发（SSH）」但 `origin` 是 `https://github.com/owner/repo.git`，单次拉取命令自动注入 `-c url."git@github.com:".insteadOf="https://github.com/"`（反之选「Vault Token（HTTPS）」而 `origin` 是 `git@github.com:owner/repo.git` 时，通过临时转换的 HTTPS URL 拉取，不改动服务器 `.git/config`）。
2. **方式一：Vault 密钥转发（动态代理路由 + 免 `known_hosts` 卡死）**：
   - **修复重复注册 Bug**：`golang.org/x/crypto/ssh` 中每个 `*ssh.Client` 只能调用一次 `HandleChannelOpen("auth-agent@openssh.com")`。因此由 `sshpool` 在建连时统一注册一个 **`ScopedAgentRouter`**（默认无密钥、拒绝一切远端签名请求）。
   - 执行 `git pull` 时：为该主机的 `ScopedAgentRouter` 临时挂载选定的 Git 私钥（引用计数 +1，`defer` 中立即卸载归零），在新建 `session` 上调用 `agent.RequestAgentForwarding(session)`（若返回错误则明确提示服务器 `/etc/ssh/sshd_config` 禁用了 `AllowAgentForwarding`）。
   - 命令前缀固定加上 `GIT_SSH_COMMAND="ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new"`，防止服务器首次连接 `github.com` 因缺少 `known_hosts` 卡死失败。
3. **方式二：Vault PAT Token 零落盘、零 `ps` 泄露注入（通过 SSH `Stdin` 管道）**：
   - 严禁把 Token 拼进命令行参数（防 `/proc/<pid>/cmdline` 全局可读泄露），也不依赖 `session.Setenv`（防 `sshd` 拦截）或写远端临时脚本。
   - Go 打开 `stdin, _ := session.StdinPipe()`，写入 `<token>\n` 后关闭 `stdin`；远端执行单行 POSIX `sh`：
     ```sh
     IFS= read -r _SP_TOK && export _SP_TOK && GIT_TERMINAL_PROMPT=0 git -c credential.helper='!f() { printf "%s\n" "username=x-access-token" "password=$_SP_TOK"; }; f' pull --ff-only origin main
     ```
     *原理：`cmdline` 中只有字面量 `$_SP_TOK` 无真实密钥，Token 经加密 SSH `stdin` 直接读入当前 `sh` 私有内存环境变量（`/proc/<pid>/environ` 仅同 UID `0400` 可读），兼容 Git 1.8+，服务器磁盘与历史记录 100% 零残留。*
4. **方式三：服务器自带凭据**：直接附加 `GIT_TERMINAL_PROMPT=0`（防止无凭据时后台挂起死等输入）执行拉取。

### 5. 添加服务向导的智能联动探测（`internal/services/discover`）
- **已有服务聚合**：选定主机后单次并发拉取 `pm2 jlist`、`systemctl list-units --type=service --no-pager`、`/etc/nginx/conf.d/*.conf`（及 `/etc/nginx/sites-enabled/*`）与已绑定 Git 仓库。
- **目录与脚本扫描**：
  - 支持选择推荐项目目录（扫描 `/var/www/*`、`/opt/*`、`$HOME/*` 一级子目录）或通过迷你目录选择器浏览任意目录。
  - 选定目录后单次命令提取可执行 `.sh`（检测是否含 `start|stop|restart` 参数分支）、`package.json` 的 `scripts`、`ecosystem.config.*` 及 `*.log` / `logs/*.log`，并**自动生成默认 `statusCmd`**（如 `pgrep -f "<script_or_dir>"`），确保添加后的自定义服务在工作台具备真实运行状态检测闭环。

### 6. AI Agent 纯 Vault 鉴权与 `sp` 命令行（`internal/agentvault` + `cmd/sp`）
彻底堵住“常驻全局 `agent.sock` 导致共用密钥跨主机越权”、“未连接主机无指纹”、“临时文件残留”与“`scp/rsync` 参数不兼容”四个漏洞：

1. **取消常驻全局 `agent.sock`，改为按次签发短命单密钥 Socket**：
   - 外部 `sp` 每次调用统一先请求 `~/.sshpanel/vault.sock`（`0600`）的 `PrepareSession(alias, commandSummary)`：
     - 校验：`Vault 已解锁` && `全局 AI 开关开启` && `该主机 allowAgent == true` && **`HostKeyPub != ""`**（若尚未在面板连接过无指纹，明确报错要求先在面板首次连接确认指纹，绝不裸奔喂密码）；同时写入 `agent:log` 审计记录。
     - **若为证书主机**：主进程在 `~/.sshpanel/run/ag-<random>.sock`（`0600`）启动一个**仅加载该主机单一私钥、最多允许签名 2 次或存活 15 秒后自动销毁**的临时 SSH Agent，返回该临时 socket 路径给 `sp`。即使两台主机共用同一把私钥，AI 也无法拿它去连未授权的另一台主机！
     - **若为密码主机**：签发 **5 秒有效、单次即焚**的 `askpassTicket`。
2. **零临时文件的服务端指纹强校验（利用 macOS OpenSSH 10.3 `KnownHostsCommand`）**：
   - `sp` 调用 `/usr/bin/ssh` 或 `/usr/bin/scp` 时统一注入：
     ```text
     -o StrictHostKeyChecking=yes
     -o UserKnownHostsFile=/dev/null
     -o GlobalKnownHostsFile=/dev/null
     -o KnownHostsCommand="/path/to/sp --known-hosts <sessionTicket>"
     ```
     由 `sp --known-hosts` 直接向 OpenSSH 标准输出打印锁定的 `<host> <HostKeyPub>`，**全程不在磁盘生成任何临时 `known_hosts` 文件**，哪怕进程被 `kill -9` 也零残留。
3. **完整兼容 `ssh`、`scp`、`rsync` 与 `git` 的参数改写规则**：
   - **`sp ssh [ssh-flags...] <[user@]alias> [cmd...]`**：解析标准 OpenSSH 单双参 flag（如 `-L`、`-p`、`-l`、`-o`），定位目标 `<alias>` 替换为真实 `<username>@<host> -p <port>`，因此可直接作为 **`rsync -avz -e "sp ssh" ./dist/ aliyun-main:/var/www/`** 或 `GIT_SSH_COMMAND="sp ssh"` 的底层传输器无缝工作！
   - **`sp scp [scp-flags...] <src...> <dst>`**：识别参数中的 `<alias>:<remote_path>`，改写为 `<username>@<host>:<remote_path>`，并注意 `scp` 端口参数使用大写 **`-P <port>`**（区别于 `ssh` 的小写 `-p`）。
   - **绕过 TUN 继承**：当 `bypassTun == true` 时，自动注入 `-o ProxyCommand="/path/to/sp --dial <sessionTicket>"`，经 `vault.sock` 复用主进程 `netdial` 物理网卡直连管道。

---

## 四、 Wails 前后端接口契约

### 1. Go 绑定同步方法（前端 `await` 调用）
- **Vault 与系统状态**：
  - `GetVaultState()` → `"uninitialized" | "locked" | "unlocked"`
  - `InitVault(masterPwd)`、`UnlockVault(masterPwd)`、`LockVault()`、`ChangeMasterPassword(oldPwd, newPwd)`、`TouchActivity()`
  - `GetLocalNetStatus()` → `{ physIface: "en1", physIP: "...", hasTun: true, tunIfaces: ["utun4"] }`
  - `ListGitCreds()`、`SaveGitCred(meta, secret)`、`DeleteGitCred(id)`
- **主机与工作台**：
  - `TestAndFetchHostKey(meta, secret)`（新增主机时测试连通性并取回服务端公钥指纹）
  - `ListHosts()`、`SaveHost(meta, secret)`、`DeleteHost(id)`、`ToggleHostBypassTun(id)`
  - `ListGroups()`、`SaveGroup(g)`、`DeleteGroup(id)`
  - `ListWorkbench()`、`SaveWorkbenchItem(item)`、`RemoveWorkbenchItem(id)`、`RefreshAllStatus()`
- **SFTP 文件**：
  - `ListDir(hostId, path)`、`ReadTextFile(hostId, path)`（含 2MB 与二进制保护）、`TailFile(hostId, path, lines)`、`WriteTextFile(hostId, path, content)`、`Mkdir(hostId, path)`、`DeletePath(hostId, path)`、`UploadFilesDialog(hostId, remoteDir)`、`DownloadFileDialog(hostId, remotePath)`
- **服务面板与智能向导**：
  - `ListSystemd(hostId)`、`ControlSystemd(hostId, unit, action)`、`GetSystemdUnitBlocks(hostId, unit)`、`TailSystemdLog(hostId, unit, lines)`
  - `ListPm2(hostId)`、`ControlPm2(hostId, name, action)`、`TailPm2Log(hostId, name, lines)`
  - `ListNginxConfs(hostId, dir)`、`ParseNginxConf(hostId, path)`（返回结构化顶层节点与分块，或 `fallbackRaw: true`）、`SaveAndReloadNginx(hostId, path, doc, doReload)`（含 `/tmp` 备份与失败自动回滚）、`TestNginx(hostId)`
  - `ListGitRepos(hostId)`、`BindGitRepo(hostId, repo)`、`InspectGitRepo(hostId, repoId)`、`PullGitRepo(hostId, repoId, opts)`
  - `DiscoverHostServices(hostId)`、`ListCandidateDirs(hostId, baseDir)`、`ScanDirScripts(hostId, dir)`
- **终端与 AI 鉴权**：
  - `OpenTerminal(hostId, cwd, cols, rows)`、`WriteTerminal(sessionId, dataBase64)`、`ResizeTerminal(sessionId, cols, rows)`、`CloseTerminal(sessionId)`
  - `GetAgentSettings()`、`SetAgentGlobal(enabled)`、`SetHostAllowAgent(hostId, allow)`、`GetAgentLogs()`、`InstallSpCliSymlink()`

### 2. Wails 实时事件流（后端 `EventsEmit` → 前端订阅）
- `vault:locked`：闲置超时或手动锁定时触发，前端立即清空敏感视图并弹出毛玻璃解锁层
- `host:metrics`：推送 `{ hostId, online, cpu, memUsed, memTotal, memPct, diskPct, latencyMs, error? }`
- `workbench:status`：推送 `{ itemId, status, detail }` 异步刷新工作台卡片状态
- `terminal:output:<sessionId>` / `terminal:exit:<sessionId>`：PTY 实时字节流与退出通知
- `sftp:progress`：推送 `{ taskId, filename, direction, transferred, total, pct, done, err? }`
- `git:pull:step`：推送 `{ repoId, stepIndex, title, detail, status }` 实时渲染拉取步骤时间线
- `agent:log`：外部 `sp` 触发鉴权时实时推送最新一条放行/拦截记录

---

## 五、 分阶段实施与验收标准

### 阶段 1：安全底座 + 原型 v3 核心壳 + 文件与终端（日常可连可用）
- **交付**：Wails v2 工程 + 还原原型 v3 UI 框架（侧栏、顶栏动态网卡状态、`⌘K` 命令面板、毛玻璃弹窗、三态 Vault 初始化/解锁/15分钟防误锁）+ `state.json` / `vault.enc`（`[]byte` 擦除）+ 内核路由表级 `IP_BOUND_IF` 绕过 TUN 与 SSH/SFTP 连接池（含 `$PATH`/NVM 兜底与 TOFU 指纹确认）+ SFTP 文件面板（含大文件/二进制保护）+ 底部真实 `xterm.js` 上下文终端。
- **验收**：本机开启 Clash/Surge TUN 状态下，软件自动识别真实物理网卡（如 `en1`）直连云服务器；大文件点击不卡死，SFTP 上传下载正常，底部终端支持自动 `cd` 及 `vim`/`htop` 全屏交互，锁定 Vault 后内存清零且连接全部安全断开。

### 阶段 2：工作台聚合探测 + 四大图形化服务面板（全面替代 Xshell）
- **交付**：工作台首页非阻塞秒开与按主机聚合状态探测 + 智能联动添加向导（选主机 → 扫目录与脚本 + 自动生成 `statusCmd`）+ `Systemd`（含 Unit 分块查看）、`PM2`、`Nginx`（词法安全原位分块 ⇄ 源码双视图 + `/tmp` 备份与 `nginx -t` 失败自动回滚）、`Git 代码仓库`（`ScopedAgentRouter` 密钥转发 + `Stdin` 零泄露 Token 拉取 + URL 协议自动对齐）+ `更多服务` 待支持占位页。
- **验收**：包含双 `server {}` / `upstream` / 正则的复杂 Nginx 配置分块开关与重载零损毁，故意写错语法点保存能自动回滚线上文件；服务器上无 GitHub 私钥时能借本地 Vault 完成 `git pull` 且 `ps aux` 与服务器磁盘均无任何密钥痕迹。

### 阶段 3：AI Agent 纯 Vault 直连（`sp` 命令行）
- **交付**：`vault.sock` 与单次短命 `ag-*.sock` 鉴权服务 + `cmd/sp` 命令行工具（支持 `KnownHostsCommand` 零临时文件指纹校验、`SSH_ASKPASS_REQUIRE=force` 单次票据、`ProxyCommand` 绕过 TUN，完整兼容 `sp ssh` / `sp scp` / `rsync -e "sp ssh"`）+ AI 鉴权管理页与一键安装 `sp` 软链。
- **验收**：多台主机共用同一把私钥但仅授权其中一台时，AI 无法越权连另一台；证书机与密码机执行 `sp ssh`、`sp scp`、`rsync -e "sp ssh"` 均免密直连且自动绕过本机 TUN；锁定 Vault 或关掉开关即刻拦截。
