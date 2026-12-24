package i18n

// sshpool / agentvault / relay 在 Go 侧生成并直接展示给界面的文案。
func init() {
	Register(ZH, map[string]string{
		// sshpool: Windows 盘符列表与批量下载进度
		"sshpool.drive_label":    "磁盘",
		"sshpool.drive_size":     "{total} GB (余 {free} GB)",
		"sshpool.download_items": "{count} 项",

		// agentvault: AI 调用日志（AgentLog.Mech）
		"agentvault.log.vault_locked":             "Vault 已锁定",
		"agentvault.log.master_switch_off":        "AI 鉴权总开关已关闭",
		"agentvault.log.unknown_alias":            "未知主机别名",
		"agentvault.log.host_not_allowed":         "该主机未授权 AI 调用",
		"agentvault.log.host_key_pending":         "尚未确认主机指纹",
		"agentvault.log.secret_missing":           "缺少加密凭证",
		"agentvault.log.key_parse_failed":         "私钥解析失败",
		"agentvault.log.approval_denied":          "用户拒绝了本次 AI 授权请求",
		"agentvault.log.approval_revoked":         "已撤销该主机的 AI 授权",
		"agentvault.log.approvals_reset":          "AI 授权已重置",
		"agentvault.log.approval_timeout":         "等待 SSHPanel 弹窗授权超时",
		"agentvault.log.approval_canceled_locked": "Vault 已锁定，授权请求已取消",
		"agentvault.mech.builtin":                 "内置通道直连（密码不出进程）",
		"agentvault.mech.agent_sign":              "单次密钥代签",
		"agentvault.mech.via_relay":               " · Relay 中转",
		"agentvault.mech.via_jump":                " · 跳板机中转",
		"agentvault.mech.bypass_tun":              " · 绕过 TUN",
	})
	Register(EN, map[string]string{
		"sshpool.drive_label":    "Drive",
		"sshpool.drive_size":     "{total} GB ({free} GB free)",
		"sshpool.download_items": "{count} {count|item|items}",

		"agentvault.log.vault_locked":             "Vault is locked",
		"agentvault.log.master_switch_off":        "AI access master switch is off",
		"agentvault.log.unknown_alias":            "Unknown host alias",
		"agentvault.log.host_not_allowed":         "AI access is not allowed for this host",
		"agentvault.log.host_key_pending":         "Host fingerprint not confirmed yet",
		"agentvault.log.secret_missing":           "Encrypted credentials missing",
		"agentvault.log.key_parse_failed":         "Failed to parse private key",
		"agentvault.log.approval_denied":          "User denied this AI access request",
		"agentvault.log.approval_revoked":         "AI access to this host was revoked",
		"agentvault.log.approvals_reset":          "AI approvals were reset",
		"agentvault.log.approval_timeout":         "Timed out waiting for approval in SSHPanel",
		"agentvault.log.approval_canceled_locked": "Vault was locked; the approval request was canceled",
		"agentvault.mech.builtin":                 "Built-in direct channel (password never leaves the process)",
		"agentvault.mech.agent_sign":              "One-time key signing",
		"agentvault.mech.via_relay":               " · via Relay",
		"agentvault.mech.via_jump":                " · via jump host",
		"agentvault.mech.bypass_tun":              " · bypassing TUN",
	})
}
