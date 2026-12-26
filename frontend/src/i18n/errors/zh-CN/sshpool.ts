// zh-CN text for backend error codes from internal/sshpool (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const sshpool: Record<string, string> = {
  // 连接与认证
  'sshpool.relay_dialer_missing': '未初始化 Relay 中转拨号器',
  'sshpool.relay_host_incomplete': '中转主机缺少 RelayID 或目标节点 ID',
  'sshpool.jump_host_missing': '跳板机模式未指定跳板主机',
  'sshpool.jump_dial_failed': '经跳板机连接 {addr} 失败',
  'sshpool.jump_cycle': '检测到跳板机循环引用，请检查主机跳转配置',
  'sshpool.jump_host_not_found': '未找到跳板主机 {id}',
  'sshpool.jump_too_deep': '跳板机层级过深（超过 8 跳）',
  'sshpool.private_key_empty': '私钥内容为空',
  'sshpool.private_key_parse_failed': '解析 SSH 私钥失败',
  'sshpool.signer_failed': '创建签名器失败',
  'sshpool.password_not_set': '未设置登录密码',
  'sshpool.host_key_changed': '服务器公钥指纹发生变化（可能存在中间人风险），旧值与新值不匹配',
  'sshpool.auth_failed': 'SSH 认证失败',
  'sshpool.host_not_found': '未找到主机 {id}',
  'sshpool.host_key_mismatch': '主机 {name} 公钥指纹校验失败（已记录指纹与当前远端不一致）',
  'sshpool.connect_auth_failed': '连接 {name} 认证失败',
  'sshpool.session_failed': 'SSH 会话创建失败',
  'sshpool.git_key_mount_failed': '挂载临时 Git 私钥失败',
  'sshpool.agent_forward_refused': '服务器拒绝 SSH Agent 转发（请检查 sshd_config 中 AllowAgentForwarding 是否为 yes）',
  'sshpool.git_key_load_failed': '加载临时 Git 私钥失败',
  'sshpool.temp_dir_failed': '创建临时目录失败',
  'sshpool.temp_agent_failed': '启动临时 SSH Agent 失败',

  // 隧道
  'sshpool.local_dial_failed': '本机直连 {addr} 失败',
  'sshpool.tunnel_dial_failed': 'SSH 隧道连接 {addr} 失败',
  'sshpool.tunnel_failed': 'SSH 隧道连接失败',
  'sshpool.listen_failed': '监听本地端口 {addr} 失败',

  // 终端
  'sshpool.terminal_closed': '终端会话已关闭',
  'sshpool.local_pty_unsupported': '当前系统暂不支持本机 PTY 终端',
  'sshpool.pty_open_failed': '打开 /dev/ptmx 失败',
  'sshpool.pty_name_failed': '获取 PTY 设备路径失败',
  'sshpool.pty_slave_open_failed': '打开 PTY 从设备 {path} 失败',
  'sshpool.local_terminal_start_failed': '启动本机终端失败',

  // sudo（保留 SUDO_PASSWORD_REQUIRED 标记，部分界面仍按文本检测）
  'sshpool.sudo_password_required': '当前操作需要 sudo 密码',
  'sshpool.local_sudo_no_saved_password': '本机节点未保存登录密码，请手动输入本机 sudo 密码',
  'sshpool.sudo_password_empty': 'sudo 密码不能为空',
  'sshpool.sudo_verify_failed': 'sudo 密码验证失败: {detail}',
  'sshpool.sudo_no_saved_password': '该主机未保存 SSH 登录密码，请手动输入 sudo 密码',
  'sshpool.sudo_windows_unsupported': 'Windows 主机不使用 sudo 密码',

  // 文件
  'sshpool.sftp_init_failed': '初始化 SFTP 通道失败',
  'sshpool.read_dir_failed': '读取目录 {path} 失败',
  'sshpool.edit_target_is_dir': '目标是目录，无法作为文本编辑',
  'sshpool.file_too_large': '文件大小 {size} 超过 2 MB 编辑上限，建议下载或查看末尾日志',
  'sshpool.local_file_too_large': '文件大小 {size} 超过 2 MB 编辑上限，建议查看末尾日志',
  'sshpool.binary_file': '检测到二进制文件，请直接下载查看',
  'sshpool.local_binary_file': '检测到二进制文件',
  'sshpool.line_range_invalid': '结束行号不能小于起始行号',
  'sshpool.line_range_too_large': '单次最多加载 {max} 行，请缩小行号区间',
  'sshpool.write_file_failed': '写入文件 {path} 失败',
  'sshpool.delete_root_forbidden': '禁止删除根目录或磁盘根路径',
  'sshpool.invalid_target_name': '非法的目标文件名: {name}',
  'sshpool.invalid_target_path': '非法的目标路径: {name}',
  'sshpool.download_no_paths': '未选择要下载的路径',
  'sshpool.download_dest_empty': '目标目录不能为空',
  'sshpool.stat_failed': '无法读取 {path}',
  'sshpool.dir_too_deep': '目录嵌套层级超过 {max} 层: {path}',
  'sshpool.copy_same_path': '源路径与目标路径相同: {path}',
  'sshpool.copy_into_self': '不能将目录 {path} 复制到其自身子目录中',
  'sshpool.keepalive_timeout': 'SSH 连接 {sec} 秒内无响应，已断开',
  'sshpool.path_exists': '{path} 已存在',
  'sshpool.invalid_name': '文件名无效: {name}',
  'sshpool.rename_root_forbidden': '不能重命名根目录或盘符根目录',
  'sshpool.rename_failed': '重命名 {path} 失败',
  'sshpool.invalid_mode': '权限值无效: {mode}',
  'sshpool.chmod_windows': 'Windows 主机不支持 chmod',
  'sshpool.chmod_failed': '修改 {path} 的权限失败',
  'sshpool.copy_failed': '复制 {path} 失败',
  'sshpool.mkdir_failed': '创建目录 {path} 失败',
};

export default sshpool;
