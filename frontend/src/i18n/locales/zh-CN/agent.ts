// Namespace "agent": every key starts with "agent.".
const agent = {
  'agent.title': 'AI 鉴权',
  'agent.vaultOnly': '纯 Vault 模式',
  'agent.summary':
    'AI 用原生 ssh / scp / rsync 直连服务器，却碰不到密码和私钥。首次访问某台主机时弹窗确认，放行后在本次解锁期间自动签发单次短命通道。',
  'agent.apiOn': '接口已开启',
  'agent.apiOff': '接口已关闭',
  'agent.autoDisconnect': 'Vault 锁定时自动断开',

  'agent.hosts.title': '主机授权',
  'agent.hosts.allowedCount': '{allowed} / {total} 已允许',
  'agent.hosts.empty': '暂无远程主机',
  'agent.hosts.approvedTip': '本次 Vault 解锁期间已弹窗放行，锁定后自动失效',
  'agent.hosts.approved': '本次已放行',
  'agent.hosts.fpPendingTip': '首次连接确认指纹后即可放行 AI 调用',
  'agent.hosts.fpPending': '待确认指纹',
  'agent.hosts.authKey': '单次密钥代签',
  'agent.hosts.authBuiltin': '内置安全通道',
  'agent.hosts.bypassTun': '绕过 TUN',
  'agent.hosts.revokeTip': '撤销本次解锁期间的放行状态，下次调用将重新弹窗确认',
  'agent.hosts.revoke': '撤销',
  'agent.hosts.test': '测试',

  'agent.logs.title': '最近调用',
  'agent.logs.empty': '暂无外部调用记录，可点击上方主机行的「测试」验证策略。',
  'agent.logs.allowed': '已放行',
  'agent.logs.blocked': '已拦截',

  'agent.quick.title': '快速开始',
  'agent.quick.installing': '安装中…',
  'agent.quick.install': '安装 sp 到 PATH',
  'agent.quick.installed': '已将 sp 命令行软链到 {dst}',
  'agent.quick.installFailed': '安装失败：{err}',
  'agent.quick.copyBriefTip': '复制一句话，让 AI 自己运行 sp guide 获取说明',
  'agent.quick.copyBrief': '复制引导语',
  'agent.quick.copyFullTip': '复制完整使用说明与当前已授权主机列表',
  'agent.quick.copyFull': '复制完整提示词',
  'agent.copiedFull': '已复制完整 AI 提示词，可直接粘贴给 Agent',
  'agent.copiedBrief': '已复制极简引导语（让 AI 自行执行 sp guide）',

  'agent.prompt.cardTitle': '给 AI Agent 的接入说明',
  'agent.prompt.cardSub': '无需改写对方配置，复制粘贴即可用',
  'agent.prompt.modeFull': '完整提示词',
  'agent.prompt.modeBrief': '极简（自查 sp guide）',
  'agent.prompt.brief':
    '需要连接或操作远程服务器时，请使用本机已安装的 `sp` 命令（由 SSHPanel 加密 Vault 托管鉴权），不要翻找 ~/.ssh 或索要密码/私钥。首次使用请先运行 `sp guide` 获取完整用法和当前已授权的主机别名列表。',
  'agent.prompt.hostAuthKey': '密钥代签',
  'agent.prompt.hostAuthBuiltin': '内置安全通道',
  'agent.prompt.hostBypassTun': '绕过TUN',
  'agent.prompt.hostSysRoute': '系统路由',
  'agent.prompt.hostFpPending': '（待首连确认指纹）',
  'agent.prompt.hostLine': '- `{alias}`（{name} · {auth} · {net}{fp}）',
  'agent.prompt.noHosts': '- 暂未列出，请先运行 `sp list` 查看当前已授权主机别名',
  'agent.prompt.full': `当你需要连接或操作远程服务器时，请使用本机命令行工具 \`sp\`（SSHPanel 加密 Vault 提供免密直连）：

## 使用规则
- 不要读取 \`~/.ssh\`，也不要向我索要服务器 IP、密码或私钥，直接使用主机别名调用 \`sp\`。
- 查看当前已授权主机：\`sp list\`（或 \`sp list --json\`），查看完整说明：\`sp guide\`。
- 执行远程命令：\`sp ssh <alias> "<command>"\`（优先单次非交互命令）。
- 上传 / 下载文件：\`sp scp <local> <alias>:<remote>\` 或 \`sp scp <alias>:<remote> <local>\`。
- 目录同步：\`rsync -avz -e "sp ssh" <local_dir>/ <alias>:<remote_dir>/\`。
- 若遇到「Vault 已锁定 / 开关未开启 / 待确认指纹」等提示，请直接告知我在 SSHPanel 中解锁或确认。

## 当前已授权主机
{hosts}`,

  'agent.sec.title': '安全机制',
  'agent.sec.keyTitle': '单次密钥代签',
  'agent.sec.keyDesc': '每次调用生成 15 秒 / 限签 2 次的即焚通道，不共享跨主机密钥',
  'agent.sec.pwdTitle': '密码不出进程',
  'agent.sec.pwdDesc': '密码主机由 SSHPanel 内置通道直连执行，绝不向外返回明文密码',
  'agent.sec.cfgTitle': '配置密文防篡改',
  'agent.sec.cfgDesc': '主机清单与 AI 权限策略整体加密存入 vault.enc，防直读防偷改',
  'agent.sp.ok': 'sp 已安装：{path}',
  'agent.sp.pathPending': 'sp.exe 已安装到 {path}，并已加入用户 PATH。请重新打开终端（或重启 AI 工具）后使用。',
  'agent.sp.other': 'PATH 中的 sp 不是本应用附带的版本：{path}。点安装可替换为当前版本。',
  'agent.sp.notInstalled': 'sp 尚未安装到命令行 PATH。',
  'agent.sp.noBinary': '没有找到本应用附带的 sp 程序（开发构建请先编译 bin/sp）。',
  'agent.sp.check': '可在终端运行 sp status 自检：会显示 SSHPanel 是否运行、Vault 是否解锁、AI 总开关。',
  'agent.sp.installedWin': '已安装到 {dst} 并加入用户 PATH，新开的终端即可使用 sp',
} satisfies Record<string, string>;

export default agent;
