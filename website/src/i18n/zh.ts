const zh = {
  htmlLang: 'zh-CN',
  langName: '简体中文',
  meta: {
    title: 'SSHPanel — 按业务排列的服务器工作台',
    description:
      '服务器零安装、纯 SSH 的图形化运维工作台。本地加密 Vault 管理密码与私钥，AI Agent 免密安全直连，支持 macOS 与 Windows。',
  },
  nav: {
    features: '功能',
    security: '安全',
    agent: 'AI Agent',
    network: '网络',
    faq: '常见问题',
    download: '下载',
  },
  hero: {
    badge: '新增：端到端加密 Relay 与 Windows 版',
    titleA: '你的服务器，',
    titleB: '按业务排列。',
    subtitle:
      '把散落在各台机器上的 Nginx、PM2、Systemd、Git、数据库和容器挂到同一张工作台。点一下就能重启、改配置、看日志——不用再背命令。',
    dlMac: '下载 macOS 版',
    dlWin: '下载 Windows 版',
    note: '服务器零安装 · 纯 SSH · 凭证只存在你的电脑上',
  },
  trust: ['服务端零安装', 'Argon2id + AES-256-GCM', '无账号 · 无云端同步', 'Go 原生 · 单进程常驻'],
  features: {
    eyebrow: '功能',
    title: '日常运维，全部按钮化',
    subtitle: '高频操作做成控件，低频操作交给随叫随到的上下文终端。',
    workbench: {
      t: '工作台与服务组',
      d: '跨主机的服务卡片看板。按「个人博客」「爬虫」「核心生产」分组，一眼看清哪个服务在哪台机器、哪个目录、状态如何。',
    },
    nginx: {
      t: 'Nginx 分块配置',
      d: '自动把 .conf 拆成监听、SSL、Location 等独立块，单块一键开关。保存前自动 nginx -t，失败即回滚。',
    },
    sftp: { t: 'SFTP 文件管理', d: '拖拽上传下载、目录书签、在线编辑，大文件只读末尾日志。' },
    services: { t: 'Systemd 与 PM2', d: '状态灯、启停重启、实时日志，分块查看 Unit 配置。' },
    git: { t: 'Git 部署', d: 'Vault 私钥临时转发拉取，私钥不落盘到服务器，拉完联动重启。' },
    db: { t: '数据库', d: '内置 MySQL、PostgreSQL、MongoDB、Redis 客户端，走同一条 SSH 隧道。' },
    docker: { t: '容器', d: '容器、镜像与 Compose 编排一览，启停、日志、进入 Shell。' },
    monitor: { t: '性能监控', d: 'CPU、内存、磁盘、网络与 GPU 实时曲线，进程一键结束。' },
    palette: {
      t: '⌘K 命令面板 + 上下文终端',
      d: '任意位置唤起全局搜索；从任何目录或服务卡片打开终端，自动 cd 到对应路径。',
    },
    more: '同样支持',
  },
  security: {
    eyebrow: '安全',
    title: '凭证只属于你的电脑',
    subtitle: '独立于 ~/.ssh 和系统钥匙串的加密 Vault。没有账号，没有云端，没有后门。',
    points: [
      { t: '高强度加密', d: '主密码经 Argon2id 派生密钥，密码、私钥与 Git 凭据整体 AES-256-GCM 加密存于本地 vault.enc。' },
      { t: '自动锁定', d: '15 分钟无操作自动上锁，并擦除内存中的密钥字节。' },
      { t: '私钥不出门', d: 'Git 拉取与跳板连接通过临时 Agent 转发签名，私钥永远不会写入服务器。' },
      { t: '改配置有兜底', d: '编辑前自动备份到 /tmp，校验失败自动回滚，危险操作需二次确认。' },
    ],
    mock: {
      title: 'Vault 已锁定',
      hint: '输入主密码以解锁',
      unlock: '解锁',
      autoLock: '自动锁定',
    },
  },
  agent: {
    eyebrow: 'AI Agent',
    title: '让 AI 上服务器，但不给它钥匙',
    subtitle:
      'Claude Code、Cursor、Codex 等 Agent 通过配套命令行 sp 连接服务器。每次连接都要你点头，私钥和密码从不暴露给 AI。',
    points: [
      { t: '一次性授权', d: '每次连接生成短命 socket：最多签名 2 次，15 秒后自动销毁。' },
      { t: '零明文泄露', d: '一次性 SSH_ASKPASS 票据与零临时文件的指纹校验，AI 看不到任何凭据。' },
      { t: '完整兼容', d: 'sp ssh、sp scp、rsync -e "sp ssh" 开箱即用，Agent 无需额外适配。' },
    ],
    term: {
      prompt: '查一下 prod 上 nginx 最近的报错',
      authorized: '已通过 SSHPanel 授权 · 剩余签名 1/2 · 14 秒后销毁',
    },
    approve: {
      title: 'AI Agent 请求连接',
      desc: 'Claude Code 想通过 sp ssh 连接',
      deny: '拒绝',
      allow: '允许本次',
    },
  },
  network: {
    eyebrow: '网络',
    title: '在哪都连得上，怎么连都安全',
    subtitle: '开着代理也能直连，没有公网 IP 也能远程。',
    tun: {
      t: '绕过本机 TUN',
      d: '自动识别真实物理网卡并绑定出站，配合独立 DNS 解析，不受 Clash、Surge 等 utun 虚拟网卡与 Fake-IP 影响。',
      proxy: '代理 utun',
      direct: '物理网卡直连',
    },
    relay: {
      t: '端到端加密 Relay',
      d: '一键把中继部署到你自己的服务器，家里的 NAS、公司内网的机器无需公网 IP 也能连。中继只转发密文。',
      you: '你的电脑',
      relay: '自建中继',
      home: '内网机器',
    },
  },
  platforms: {
    title: '一个工作台，覆盖你的所有电脑',
    mac: { t: 'macOS', d: 'Apple Silicon 与 Intel 原生' },
    win: { t: 'Windows', d: '系统托盘常驻，x64 与 ARM64' },
    wsl: { t: 'WSL 2', d: '远程开发与 GPU 监控' },
  },
  faq: {
    title: '常见问题',
    items: [
      {
        q: '需要在服务器上安装什么吗？',
        a: '不需要。SSHPanel 只使用标准的 SSH 与 SFTP 协议，服务器上不运行任何常驻程序。只有在你想通过 Relay 访问没有公网 IP 的内网机器时，才需要在那台机器上运行可选的轻量节点 sp-node。',
      },
      {
        q: '我的密码和私钥存在哪里？',
        a: '全部加密保存在你电脑本地的 vault.enc 文件中，不上传任何云端，也不依赖 ~/.ssh 或系统钥匙串。',
      },
      {
        q: '忘记主密码怎么办？',
        a: '无法找回。主密码从不存储，也没有任何后门，这正是 Vault 安全的前提。建议把主密码保存在你信任的密码管理器中。',
      },
      {
        q: '可以和 Clash / Surge 同时使用吗？',
        a: '可以。为单台主机开启「绕过本机 TUN」后，SSH 连接会直接走物理网卡，其余流量依旧走你的代理。',
      },
      {
        q: 'AI Agent 能拿到我的私钥吗？',
        a: '不能。Agent 只能请求一次性签名，私钥始终留在 Vault 内存中。Vault 锁定或关闭 AI 总开关后，所有 sp 调用立即失效。',
      },
      {
        q: '支持哪些系统？',
        a: '桌面端支持 macOS（Apple Silicon / Intel）与 Windows（x64 / ARM64）。被管理的服务器只要能 SSH 登录即可，Linux 发行版均可使用。',
      },
    ],
  },
  cta: {
    title: '今晚，就把服务器整理好。',
    subtitle: '免费下载，几分钟导入你的主机。',
  },
  footer: {
    tagline: '按业务排列的服务器工作台',
    rights: '保留所有权利。',
    language: '语言',
  },
  mock: {
    workbench: '工作台',
    hosts: '主机',
    vault: 'Vault',
    agent: 'AI Agent',
    relay: 'Relay',
    search: '搜索服务、主机、命令…',
    groupBlog: '个人博客',
    groupCrawler: '爬虫服务',
    running: '运行中',
    stopped: '已停止',
    restarting: '重启中',
    restart: '重启',
    logs: '日志',
    pulled: '2 分钟前已拉取',
    reloaded: 'nginx -t 通过 · 已重载',
    locked: 'Vault 已锁定',
    agentOk: 'sp ssh prod 已授权',
    files: '文件',
  },
};

export default zh;
export type Dict = typeof zh;
