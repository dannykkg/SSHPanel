package i18n

// Backend UI strings for the root package (tray, native dialogs, notifications,
// guides) and for internal/store, internal/dbclient and internal/localmon display data.
func init() {
	Register(ZH, map[string]string{
		// About panel (macOS)
		"app.about.message": "个人图形化云电脑工作台 & 独立加密 SSH Vault",

		// Tray
		"app.tray.minimized_title":   "SSHPanel 已最小化到系统托盘",
		"app.tray.minimized_body":    "本机 Relay 节点仍在后台保持在线。点击右下角托盘图标可重新打开，右键可彻底退出。",
		"app.tray.open":              "打开 SSHPanel",
		"app.tray.quit":              "彻底退出 SSHPanel",
		"app.menu.hide":              "隐藏 SSHPanel",
		"app.menu.quit":              "退出 SSHPanel",
		"app.tray.tip_connected":     "SSHPanel · 本机 Relay 节点在线",
		"app.tray.tip_connecting":    "SSHPanel · 本机 Relay 节点连接中",
		"app.tray.tip_reconnecting":  "SSHPanel · 本机 Relay 节点重连中",
		"app.tray.tip_external":      "SSHPanel · sp-node 后台接管中",
		"app.tray.tip_revoked":       "SSHPanel · Relay 节点凭证已吊销",
		"app.tray.tip_running":       "SSHPanel · 本机 Relay 节点运行中",
		"app.tray.menu_stopped":      "本机 Relay 节点：未运行",
		"app.tray.menu_connected":    "本机 Relay 节点：在线",
		"app.tray.menu_connecting":   "本机 Relay 节点：连接中...",
		"app.tray.menu_reconnecting": "本机 Relay 节点：重连中...",
		"app.tray.menu_external":     "本机 Relay 节点：sp-node 接管",
		"app.tray.menu_external_pid": "本机 Relay 节点：sp-node 接管 (PID {pid})",
		"app.tray.menu_revoked":      "本机 Relay 节点：凭证已吊销",
		"app.tray.menu_running":      "本机 Relay 节点：运行中",

		// Native dialogs
		"app.dialog.upload_files":        "选择要上传到 {dir} 的文件",
		"app.dialog.upload_folder":       "上传文件夹到 {dir}",
		"app.dialog.save_remote_file":    "保存远程文件到本地",
		"app.dialog.save_items":          "选择保存 {count} 项的目标文件夹",
		"app.dialog.save_item":           "选择保存 {name} 的目标文件夹",
		"app.dialog.items_count":         "{count} 项",
		"app.dialog.export_mysql":        "导出 MySQL 备份 (.sql.gz)",
		"app.dialog.export_vault":        "导出加密 Vault 备份",
		"app.dialog.import_vault":        "选择要恢复的 Vault 备份",
		"app.biometric.reason":           "解锁 SSHPanel Vault",
		"app.dialog.export_postgres":     "导出 PostgreSQL 备份 (.sql.gz)",
		"app.dialog.export_mongo":        "导出 MongoDB 备份 (.archive.gz)",
		"app.dialog.export_query_result": "导出查询结果",

		// AI agent
		"app.agent.service_not_started": "服务未启动",

		// Relay
		"app.relay.imported_name":     "已导入 Relay",
		"app.ssh_guide.darwin_title":  "macOS 远程登录（SSH）",
		"app.ssh_guide.darwin_ready":  "本机 SSH 服务已在 127.0.0.1:{port} 运行就绪，通过 Relay 可直接加密接入（无需对外网开放端口）。",
		"app.ssh_guide.darwin_setup":  "请在「系统设置 → 通用 → 共享」中打开「远程登录」，即可让本机通过 Relay 被安全接入。",
		"app.ssh_guide.windows_ready": "本机 OpenSSH Server 已在 127.0.0.1:{port} 运行就绪。",
		"app.ssh_guide.windows_setup": "请以管理员身份在 PowerShell 中安装并启动 OpenSSH Server 服务。",
		"app.ssh_guide.linux_ready":   "本机 sshd 已在 127.0.0.1:{port} 运行就绪。",
		"app.ssh_guide.linux_setup":   "请确保本机已安装并启动 openssh-server（仅需监听 127.0.0.1 即可，无需对外暴露端口）。",
		"app.ssh_guide.linux_toast":   "请在终端执行 sudo systemctl enable --now sshd",

		// store
		"store.local_host_name": "本机",

		// dbclient
		"dbclient.discover.docker_desktop_mapped": "Docker Desktop · 映射端口 {port}",
		"dbclient.discover.windows_listen":        "Windows 监听 {addr}:{port} ({proc})",
		"dbclient.discover.docker_container":      "Docker 容器 ({image})",
		"dbclient.discover.docker_mapped":         "Docker 容器 · 映射端口 {port}",
		"dbclient.discover.docker_internal_ip":    "Docker 容器 · 内网 IP {ip}:{port}",
		"dbclient.discover.docker_host_listen":    "宿主机监听 {addr}",
		"dbclient.discover.local_listen":          "本机监听 {addr} ({proc})",
		"dbclient.exec_ok_affected":               "执行成功，影响 {count} 行",
		"dbclient.mongo_conn_ok":                  "MongoDB 连接正常",

		// localmon
		"localmon.disk.data_volume":   "Macintosh HD (数据卷)",
		"localmon.disk.system_volume": "系统卷 (/)",
	})

	Register(EN, map[string]string{
		// About panel (macOS)
		"app.about.message": "Personal graphical cloud workspace & standalone encrypted SSH Vault",

		// Tray
		"app.tray.minimized_title":   "SSHPanel is minimized to the tray",
		"app.tray.minimized_body":    "The local Relay node stays online in the background. Click the tray icon to reopen SSHPanel, or right-click it to quit.",
		"app.tray.open":              "Open SSHPanel",
		"app.tray.quit":              "Quit SSHPanel",
		"app.menu.hide":              "Hide SSHPanel",
		"app.menu.quit":              "Quit SSHPanel",
		"app.tray.tip_connected":     "SSHPanel · Local Relay node online",
		"app.tray.tip_connecting":    "SSHPanel · Local Relay node connecting",
		"app.tray.tip_reconnecting":  "SSHPanel · Local Relay node reconnecting",
		"app.tray.tip_external":      "SSHPanel · Taken over by sp-node",
		"app.tray.tip_revoked":       "SSHPanel · Relay node credential revoked",
		"app.tray.tip_running":       "SSHPanel · Local Relay node running",
		"app.tray.menu_stopped":      "Local Relay node: not running",
		"app.tray.menu_connected":    "Local Relay node: online",
		"app.tray.menu_connecting":   "Local Relay node: connecting...",
		"app.tray.menu_reconnecting": "Local Relay node: reconnecting...",
		"app.tray.menu_external":     "Local Relay node: taken over by sp-node",
		"app.tray.menu_external_pid": "Local Relay node: taken over by sp-node (PID {pid})",
		"app.tray.menu_revoked":      "Local Relay node: credential revoked",
		"app.tray.menu_running":      "Local Relay node: running",

		// Native dialogs
		"app.dialog.upload_files":        "Choose files to upload to {dir}",
		"app.dialog.upload_folder":       "Upload a folder to {dir}",
		"app.dialog.save_remote_file":    "Save remote file",
		"app.dialog.save_items":          "Choose a folder to save {count} {count|item|items}",
		"app.dialog.save_item":           "Choose a folder to save {name}",
		"app.dialog.items_count":         "{count} {count|item|items}",
		"app.dialog.export_mysql":        "Export MySQL backup (.sql.gz)",
		"app.dialog.export_vault":        "Export encrypted Vault backup",
		"app.dialog.import_vault":        "Choose a Vault backup to restore",
		"app.biometric.reason":           "unlock the SSHPanel Vault",
		"app.dialog.export_postgres":     "Export PostgreSQL backup (.sql.gz)",
		"app.dialog.export_mongo":        "Export MongoDB backup (.archive.gz)",
		"app.dialog.export_query_result": "Export query results",

		// AI agent
		"app.agent.service_not_started": "Service not started",

		// Relay
		"app.relay.imported_name":     "Imported relay",
		"app.ssh_guide.darwin_title":  "macOS Remote Login (SSH)",
		"app.ssh_guide.darwin_ready":  "The local SSH service is running on 127.0.0.1:{port}. Relay can reach it over an encrypted connection without opening any public port.",
		"app.ssh_guide.darwin_setup":  "Turn on Remote Login in System Settings > General > Sharing so this machine can be reached securely through Relay.",
		"app.ssh_guide.windows_ready": "The local OpenSSH Server is running on 127.0.0.1:{port}.",
		"app.ssh_guide.windows_setup": "In PowerShell as administrator, install and start the OpenSSH Server service.",
		"app.ssh_guide.linux_ready":   "The local sshd is running on 127.0.0.1:{port}.",
		"app.ssh_guide.linux_setup":   "Make sure openssh-server is installed and running on this machine (listening on 127.0.0.1 is enough; no public port is needed).",
		"app.ssh_guide.linux_toast":   "Run sudo systemctl enable --now sshd in a terminal",

		// store
		"store.local_host_name": "Local",

		// dbclient
		"dbclient.discover.docker_desktop_mapped": "Docker Desktop · mapped port {port}",
		"dbclient.discover.windows_listen":        "Windows listening on {addr}:{port} ({proc})",
		"dbclient.discover.docker_container":      "Docker container ({image})",
		"dbclient.discover.docker_mapped":         "Docker container · mapped port {port}",
		"dbclient.discover.docker_internal_ip":    "Docker container · internal IP {ip}:{port}",
		"dbclient.discover.docker_host_listen":    "Host listening on {addr}",
		"dbclient.discover.local_listen":          "Local listening on {addr} ({proc})",
		"dbclient.exec_ok_affected":               "Executed successfully, {count} {count|row|rows} affected",
		"dbclient.mongo_conn_ok":                  "MongoDB connection OK",

		// localmon
		"localmon.disk.data_volume":   "Macintosh HD (Data)",
		"localmon.disk.system_volume": "System volume (/)",
	})
}
